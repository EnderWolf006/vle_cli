package vle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type storedCookie struct {
	URL    string      `json:"url"`
	Cookie http.Cookie `json:"cookie"`
}
type sessionFile struct {
	BaseURL string         `json:"base_url"`
	Cookies []storedCookie `json:"cookies"`
}
type sessionJar struct {
	*cookiejar.Jar
	mu      sync.Mutex
	entries map[string]storedCookie
}

func (j *sessionJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.Jar.SetCookies(u, cookies)
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, c := range cookies {
		x := *c
		if x.Path == "" {
			i := strings.LastIndex(u.Path, "/")
			x.Path = "/"
			if i > 0 {
				x.Path = u.Path[:i]
			}
		}
		domain := x.Domain
		if domain == "" {
			domain = u.Hostname()
		}
		key := domain + "|" + x.Path + "|" + x.Name
		if x.MaxAge < 0 || (!x.Expires.IsZero() && x.Expires.Before(time.Now())) {
			delete(j.entries, key)
			continue
		}
		if x.MaxAge > 0 {
			x.Expires = time.Now().Add(time.Duration(x.MaxAge) * time.Second)
			x.MaxAge = 0
		}
		j.entries[key] = storedCookie{u.Scheme + "://" + u.Host + x.Path, x}
	}
}
func (c *Client) SaveSession(path string) error {
	c.jar.mu.Lock()
	s := sessionFile{BaseURL: c.BaseURL, Cookies: []storedCookie{}}
	for _, v := range c.jar.entries {
		s.Cookies = append(s.Cookies, v)
	}
	c.jar.mu.Unlock()
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	return writePrivate(path, b)
}
func writePrivate(path string, b []byte) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".vle-session-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (c *Client) LoadSession(path string) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var s sessionFile
	if e = json.Unmarshal(b, &s); e != nil {
		return fail("auth", "invalid session file")
	}
	if s.BaseURL != c.BaseURL {
		return fail("auth", "session belongs to a different base URL")
	}
	for _, x := range s.Cookies {
		u, e := c.Resolve(x.URL)
		if e != nil {
			return e
		}
		if x.Cookie.Expires.IsZero() || x.Cookie.Expires.After(time.Now()) {
			c.jar.SetCookies(u, []*http.Cookie{&x.Cookie})
		}
	}
	return nil
}
func (c *Client) ImportCookies(header string) error {
	header = strings.TrimSpace(header)
	header = strings.TrimPrefix(header, "Cookie:")
	r := http.Request{Header: http.Header{}}
	r.Header.Set("Cookie", header)
	cs := r.Cookies()
	if len(cs) == 0 {
		return fail("usage", "expected Cookie header on stdin or in file")
	}
	u, _ := url.Parse(c.BaseURL)
	for _, x := range cs {
		x.Path = "/"
		x.Secure = u.Scheme == "https"
	}
	c.jar.SetCookies(u, cs)
	return nil
}

const rejectedHint = "Do not retry the same credentials automatically; ask the user to confirm the username and password (repeated failures may lock the account)."

// CurrentUser extracts the logged-in user's display name and numeric ID from the /user page.
func CurrentUser(p Page) map[string]string {
	u := map[string]string{}
	if name, _, _ := strings.Cut(p.Title, " | "); strings.TrimSpace(name) != "" {
		u["name"] = strings.TrimSpace(name)
	}
	for _, l := range append(append([]Link{}, p.Links...), p.Navigation...) {
		if m := userRE.FindStringSubmatch(l.URL); len(m) > 0 {
			u["id"] = m[1]
			break
		}
	}
	return u
}

func (c *Client) Login(ctx context.Context, username, password string) (Page, error) {
	if strings.TrimSpace(username) == "" || password == "" {
		return Page{}, fail("usage", "username and password are required")
	}
	p, e := c.get(ctx, "/user", nil, true)
	if e != nil {
		return Page{}, e
	}
	f, e := p.Form("user-login")
	if e != nil {
		return Page{}, fail("auth", "login form not found")
	}
	p, e = c.submit(ctx, f, url.Values{"name": {username}, "pass": {password}, "op": {"Log in"}}, nil, nil, true)
	if e != nil {
		return Page{}, e
	}
	if _, e = p.Form("user-login"); e == nil {
		return Page{}, &Error{Code: "auth", Message: "login rejected; check username and password", Hint: rejectedHint}
	}
	if e = p.Validate(); e != nil {
		return Page{}, &Error{Code: "auth", Message: "login rejected by server", Hint: rejectedHint}
	}
	return c.Get(ctx, "/user", nil)
}
