package vle

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Upload struct {
	Field string `json:"field"`
	Path  string `json:"path"`
}
type FormPlan struct {
	URL      string     `json:"url"`
	Form     string     `json:"form"`
	Method   string     `json:"method"`
	Action   string     `json:"action"`
	Fields   url.Values `json:"fields"`
	Unset    []string   `json:"unset,omitempty"`
	Files    []Upload   `json:"files,omitempty"`
	Executed bool       `json:"executed"`
}

func valuesFor(f Form, fields url.Values, unset []string) (url.Values, error) {
	v := url.Values{}
	for k, x := range f.defaults {
		v[k] = append([]string(nil), x...)
	}
	known := map[string]bool{}
	for _, x := range f.Fields {
		if !x.Disabled {
			known[x.Name] = true
		}
	}
	for k, x := range fields {
		if !known[k] {
			return nil, fail("form", "unknown or disabled field: "+k)
		}
		if k == "form_token" || k == "form_build_id" || k == "form_id" {
			return nil, fail("form", "form identity and CSRF fields are managed automatically")
		}
		v[k] = append([]string(nil), x...)
	}
	for _, k := range unset {
		if !known[k] {
			return nil, fail("form", "unknown field to unset: "+k)
		}
		if k == "form_token" || k == "form_build_id" || k == "form_id" {
			return nil, fail("form", "cannot unset CSRF/form identity fields")
		}
		v.Del(k)
	}
	return v, nil
}
func (c *Client) Prepare(ctx context.Context, path, id string, fields url.Values, unset []string, files []Upload) (FormPlan, Form, error) {
	p, e := c.Get(ctx, path, nil)
	if e != nil {
		return FormPlan{}, Form{}, e
	}
	f, e := p.Form(id)
	if e != nil {
		return FormPlan{}, Form{}, e
	}
	plan, e := c.PlanForm(path, f, fields, unset, files)
	return plan, f, e
}

// PlanForm validates a previously rebuilt form without discarding upload state.
func (c *Client) PlanForm(path string, f Form, fields url.Values, unset []string, files []Upload) (FormPlan, error) {
	if _, e := c.Resolve(f.Action); e != nil {
		return FormPlan{}, e
	}
	if _, e := valuesFor(f, fields, unset); e != nil {
		return FormPlan{}, e
	}
	for _, u := range files {
		found := false
		for _, x := range f.Fields {
			if x.Name == u.Field && x.Type == "file" && !x.Disabled {
				found = true
			}
		}
		if !found {
			return FormPlan{}, fail("form", "file field not found: "+u.Field)
		}
		st, e := os.Stat(u.Path)
		if e != nil {
			return FormPlan{}, e
		}
		if !st.Mode().IsRegular() {
			return FormPlan{}, fail("usage", "upload must be a regular file")
		}
	}
	safe := url.Values{}
	for k, v := range fields {
		safe[k] = v
		for _, x := range f.Fields {
			if x.Name == k && x.Type == "password" {
				safe[k] = []string{"[redacted]"}
			}
		}
	}
	return FormPlan{URL: path, Form: f.ID, Method: f.Method, Action: f.Action, Fields: safe, Unset: unset, Files: files}, nil
}
func (c *Client) Submit(ctx context.Context, f Form, fields url.Values, unset []string, files []Upload) (Page, error) {
	return c.submit(ctx, f, fields, unset, files, false)
}
func (c *Client) submit(ctx context.Context, f Form, fields url.Values, unset []string, files []Upload, allowLogin bool) (Page, error) {
	v, e := valuesFor(f, fields, unset)
	if e != nil {
		return Page{}, e
	}
	if f.Method == "GET" {
		if len(files) > 0 {
			return Page{}, fail("form", "GET forms cannot upload files")
		}
		return c.Get(ctx, f.Action, v)
	}
	if f.Method != "POST" {
		return Page{}, fail("form", "unsupported form method")
	}
	var body io.Reader = strings.NewReader(v.Encode())
	ct := "application/x-www-form-urlencoded"
	var pr *io.PipeReader
	var done chan error
	if len(files) > 0 || f.Encoding == "multipart/form-data" {
		var pw *io.PipeWriter
		pr, pw = io.Pipe()
		w := multipart.NewWriter(pw)
		ct = w.FormDataContentType()
		body = pr
		done = make(chan error, 1)
		go func() {
			err := func() error {
				for k, vs := range v {
					for _, x := range vs {
						if e := w.WriteField(k, x); e != nil {
							return e
						}
					}
				}
				for _, u := range files {
					f, e := os.Open(u.Path)
					if e != nil {
						return e
					}
					part, e := w.CreateFormFile(u.Field, filepath.Base(u.Path))
					if e != nil {
						f.Close()
						return e
					}
					_, e = io.Copy(part, f)
					f.Close()
					if e != nil {
						return e
					}
				}
				return w.Close()
			}()
			_ = pw.CloseWithError(err)
			done <- err
		}()
	}
	r, e := c.request(ctx, "POST", f.Action, body, ct)
	if pr != nil {
		_ = pr.Close()
		writeErr := <-done
		if e == nil && writeErr != nil {
			if r != nil {
				r.Body.Close()
			}
			return Page{}, fmt.Errorf("upload: %w", writeErr)
		}
	}
	if e != nil {
		return Page{}, e
	}
	p, e := c.pageResponse(r, allowLogin)
	if e != nil {
		return Page{}, e
	}
	return p, p.Validate()
}
