package vle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"sort"
	"strings"
)

type draft struct {
	BaseURL  string     `json:"base_url"`
	Identity string     `json:"session_identity"`
	Form     Form       `json:"form"`
	Values   url.Values `json:"values"`
}

func (c *Client) sessionIdentity() string {
	u, _ := url.Parse(c.BaseURL)
	parts := []string{}
	for _, cookie := range c.HTTP.Jar.Cookies(u) {
		if strings.HasPrefix(cookie.Name, "SESS") || strings.HasPrefix(cookie.Name, "SSESS") {
			parts = append(parts, cookie.Name+"="+cookie.Value)
		}
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, ";")))
	return hex.EncodeToString(sum[:])
}

// SaveDraft preserves Drupal's rebuilt form, including temporary file IDs and CSRF token.
func (c *Client) SaveDraft(path string, f Form) error {
	d := draft{c.BaseURL, c.sessionIdentity(), f, f.defaults}
	b, e := json.Marshal(d)
	if e != nil {
		return e
	}
	return writePrivate(path, b)
}
func (c *Client) LoadDraft(path string) (Form, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return Form{}, e
	}
	var d draft
	if e = json.Unmarshal(b, &d); e != nil {
		return Form{}, fail("draft", "invalid draft file")
	}
	if d.BaseURL != c.BaseURL || d.Identity != c.sessionIdentity() {
		return Form{}, fail("draft", "draft belongs to another origin or login session")
	}
	if _, e = c.Resolve(d.Form.Action); e != nil {
		return Form{}, e
	}
	d.Form.defaults = d.Values
	return d.Form, nil
}
