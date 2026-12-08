package vle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/publicsuffix"
)

const DefaultBaseURL = "https://vle.zycdu.net"
const maxPageBytes = 32 << 20

// Error is suitable for structured CLI errors; no response body or credentials are included.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"status,omitempty"`
	// Hint is a short, actionable next step for humans and agents.
	Hint string `json:"hint,omitempty"`
	Data any    `json:"data,omitempty"`
}

func (e *Error) Error() string        { return e.Message }
func fail(code, message string) error { return &Error{Code: code, Message: message} }

type Client struct {
	BaseURL string
	HTTP    *http.Client
	jar     *sessionJar
}
type Config struct {
	BaseURL string        `json:"base_url"`
	Timeout time.Duration `json:"-"`
}

func New(cfg Config) (*Client, error) {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return nil, fail("usage", "base URL must be an HTTP(S) origin without a path or credentials")
	}
	j, _ := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	jar := &sessionJar{Jar: j, entries: map[string]storedCookie{}}
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 45 * time.Second
	}
	if timeout < 0 {
		return nil, fail("usage", "timeout must be positive")
	}
	c := &Client{BaseURL: base, jar: jar}
	c.HTTP = &http.Client{Jar: jar, Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fail("redirect", "too many redirects")
		}
		if !sameOrigin(u, req.URL) {
			return fail("origin", "refusing redirect outside configured origin")
		}
		return nil
	}}
	return c, nil
}
func sameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}
func (c *Client) Resolve(path string) (*url.URL, error) {
	base, _ := url.Parse(c.BaseURL + "/")
	u, err := base.Parse(path)
	if err != nil || u.User != nil || !sameOrigin(base, u) {
		return nil, fail("origin", "URL must belong to the configured origin")
	}
	u.Fragment = ""
	return u, nil
}
func (c *Client) request(ctx context.Context, method, path string, body io.Reader, contentType string) (*http.Response, error) {
	u, err := c.Resolve(path)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "vle-cli/0.3.0")
	req.Header.Set("Accept", "text/html,application/json,*/*")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method != "GET" {
		req.Header.Set("Origin", c.BaseURL)
		req.Header.Set("Referer", c.BaseURL+"/")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var ve *Error
		if errors.As(err, &ve) {
			return nil, ve
		}
		return nil, &Error{Code: "network", Message: "request failed: " + err.Error(), Hint: "Check network access to the VLE (VPN/proxy/sandbox restrictions), then retry; for a write command, read the state back before retrying."}
	}
	return resp, nil
}
func readLimited(r io.Reader) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, maxPageBytes+1))
	if e != nil {
		return nil, e
	}
	if len(b) > maxPageBytes {
		return nil, fail("response_size", "page exceeds 32 MiB; use files download for binary resources")
	}
	return b, nil
}
func responseError(r *http.Response) error {
	if r.StatusCode >= 200 && r.StatusCode < 300 {
		return nil
	}
	code := "http"
	if r.StatusCode == 401 {
		code = "auth"
	}
	if r.StatusCode == 403 {
		code = "permission"
	}
	if r.StatusCode == 404 {
		code = "not_found"
	}
	return &Error{Code: code, Status: r.StatusCode, Message: fmt.Sprintf("server returned HTTP %d", r.StatusCode)}
}
func (c *Client) pageResponse(r *http.Response, allowLogin bool) (Page, error) {
	defer r.Body.Close()
	if err := responseError(r); err != nil {
		return Page{}, err
	}
	b, err := readLimited(r.Body)
	if err != nil {
		return Page{}, err
	}
	d, err := goquery.NewDocumentFromReader(bytes.NewReader(b))
	if err != nil {
		return Page{}, err
	}
	if !allowLogin && d.Find("form#user-login").Length() > 0 {
		return Page{}, fail("auth", "session missing or expired")
	}
	p := parsePage(d, r.Request.URL.String(), r.StatusCode)
	return p, nil
}
func (c *Client) get(ctx context.Context, path string, q url.Values, allowLogin bool) (Page, error) {
	u, err := c.Resolve(path)
	if err != nil {
		return Page{}, err
	}
	v := u.Query()
	for k, x := range q {
		v[k] = x
	}
	u.RawQuery = v.Encode()
	r, err := c.request(ctx, "GET", u.String(), nil, "")
	if err != nil {
		return Page{}, err
	}
	return c.pageResponse(r, allowLogin)
}
func (c *Client) Get(ctx context.Context, path string, q url.Values) (Page, error) {
	return c.get(ctx, path, q, false)
}
func (c *Client) API(ctx context.Context, method, path string, params url.Values) (json.RawMessage, error) {
	var body io.Reader
	if method == "POST" {
		body = strings.NewReader(params.Encode())
	} else if len(params) > 0 {
		u, e := c.Resolve(path)
		if e != nil {
			return nil, e
		}
		u.RawQuery = params.Encode()
		path = u.String()
	}
	r, err := c.request(ctx, method, path, body, "application/x-www-form-urlencoded")
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if err = responseError(r); err != nil {
		return nil, err
	}
	b, err := readLimited(r.Body)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(b, []byte(`id="user-login"`)) {
		return nil, fail("auth", "session missing or expired")
	}
	if !json.Valid(b) {
		return nil, fail("response", "server did not return JSON")
	}
	if strings.TrimSpace(string(b)) == "3" {
		return nil, fail("permission", "timetable API denied access")
	}
	return json.RawMessage(b), nil
}
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return "internal"
}
