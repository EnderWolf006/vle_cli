package vle

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func newTestClient(t *testing.T, h http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	c, e := New(Config{BaseURL: s.URL})
	if e != nil {
		t.Fatal(e)
	}
	return c, s
}

const formFixture = `<html><body><div id="content"><h1 id="page-title">Example</h1><form id="edit-form" method="post" action="/save"><input type="hidden" name="form_build_id" value="fresh-build"><input type="hidden" name="form_token" value="secret-token"><input type="hidden" name="form_id" value="edit_form"><input name="title" value="Old title"><input name="ignored" disabled value="no"><input type="checkbox" name="checked" value="1" checked><input type="checkbox" name="unchecked" value="1"><select name="single"><option value="a">A</option><option value="b">B</option></select><select name="multiple[]" multiple><option selected value="one">One</option><option selected value="two">Two</option></select><textarea name="body">Old &amp; body</textarea><input name="password" type="password"><input name="files[work]" type="file"><input type="submit" name="op" value="Save"><input type="submit" name="op" value="Delete"></form></div></body></html>`

func TestFormDefaultsTokensAndSubmission(t *testing.T) {
	var received url.Values
	var posts atomic.Int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			_ = r.ParseForm()
			received = r.PostForm
			fmt.Fprint(w, `<div id="content"><div class="messages status">Saved</div></div>`)
			return
		}
		fmt.Fprint(w, formFixture)
	})
	plan, f, e := c.Prepare(context.Background(), "/edit", "edit-form", url.Values{"title": {"New title"}, "op": {"Save"}, "password": {"private"}}, []string{"checked"}, nil)
	if e != nil {
		t.Fatal(e)
	}
	if posts.Load() != 0 {
		t.Fatal("prepare mutated server")
	}
	b, _ := json.Marshal(plan)
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "secret-token") {
		t.Fatal("plan leaked a secret")
	}
	page, e := c.Get(context.Background(), "/edit", nil)
	if e != nil {
		t.Fatal(e)
	}
	b, _ = json.Marshal(page)
	if strings.Contains(string(b), "secret-token") || strings.Contains(string(b), "fresh-build") {
		t.Fatal("page leaked CSRF token")
	}
	_, e = c.Submit(context.Background(), f, url.Values{"title": {"New title"}, "op": {"Save"}}, []string{"checked"}, nil)
	if e != nil {
		t.Fatal(e)
	}
	for key, want := range map[string]string{"title": "New title", "form_token": "secret-token", "form_build_id": "fresh-build", "body": "Old & body", "single": "a", "op": "Save"} {
		if received.Get(key) != want {
			t.Errorf("%s = %q, want %q", key, received.Get(key), want)
		}
	}
	for _, key := range []string{"checked", "unchecked", "ignored"} {
		if _, ok := received[key]; ok {
			t.Errorf("unexpected %s", key)
		}
	}
	if got := strings.Join(received["multiple[]"], ","); got != "one,two" {
		t.Errorf("multiple = %s", got)
	}
	if _, _, e = c.Prepare(context.Background(), "/edit", "edit-form", url.Values{"form_token": {"fake"}}, nil, nil); e == nil {
		t.Fatal("accepted token override")
	}
}

func TestMultipartUploadPreservesForm(t *testing.T) {
	payload := strings.Repeat("upload-content", 10000)
	var uploads atomic.Int32
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			fmt.Fprint(w, formFixture)
			return
		}
		if e := r.ParseMultipartForm(1 << 20); e != nil {
			t.Error(e)
			w.WriteHeader(400)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("form_token") != "secret-token" {
			t.Error("missing token")
		}
		f, h, e := r.FormFile("files[work]")
		if e != nil {
			t.Error(e)
			return
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		if string(b) != payload || h.Filename != "work.txt" {
			t.Error("incorrect upload")
		}
		uploads.Add(1)
		fmt.Fprint(w, "<div id='content'>Uploaded</div>")
	})
	path := filepath.Join(t.TempDir(), "work.txt")
	_ = os.WriteFile(path, []byte(payload), 0600)
	files := []Upload{{"files[work]", path}}
	_, f, e := c.Prepare(context.Background(), "/edit", "edit-form", url.Values{"op": {"Save"}}, nil, files)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.Submit(context.Background(), f, url.Values{"op": {"Save"}}, nil, files); e != nil {
		t.Fatal(e)
	}
	if uploads.Load() != 1 {
		t.Fatal("upload not sent")
	}
}

func TestLoginPersistenceAndExpiry(t *testing.T) {
	c, s := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			_ = r.ParseForm()
			if r.Form.Get("pass") != "test-secret" || r.Form.Get("form_token") != "token" {
				w.WriteHeader(400)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "SESSdemo", Value: "session-value", Path: "/", HttpOnly: true})
			http.Redirect(w, r, "/user", 303)
			return
		}
		cookie, e := r.Cookie("SESSdemo")
		if e != nil || cookie.Value != "session-value" {
			fmt.Fprint(w, `<div id="content"><form id="user-login" method="post" action="/user"><input name="name"><input name="pass" type="password"><input name="form_token" type="hidden" value="token"><input type="submit" name="op" value="Log in"></form></div>`)
			return
		}
		fmt.Fprint(w, `<div id="content"><h1 id="page-title">Profile</h1><a href="/user/42/modules">Modules</a></div>`)
	})
	if _, e := c.Get(context.Background(), "/user", nil); Code(e) != "auth" {
		t.Fatalf("wanted auth error, got %v", e)
	}
	if _, e := c.Login(context.Background(), "demo", "test-secret"); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "session.json")
	if e := c.SaveSession(file); e != nil {
		t.Fatal(e)
	}
	info, _ := os.Stat(file)
	if info.Mode().Perm() != 0600 {
		t.Fatal("session permissions")
	}
	b, _ := os.ReadFile(file)
	if strings.Contains(string(b), "test-secret") {
		t.Fatal("password saved")
	}
	other, _ := New(Config{BaseURL: s.URL})
	if e := other.LoadSession(file); e != nil {
		t.Fatal(e)
	}
	if p, e := other.Get(context.Background(), "/user", nil); e != nil || p.Title != "Profile" {
		t.Fatalf("persistent login: %v", e)
	}
	wrong, _ := New(Config{BaseURL: "https://example.org"})
	if e := wrong.LoadSession(file); Code(e) != "auth" {
		t.Fatal("accepted foreign session")
	}
	u, _ := url.Parse(s.URL)
	other.jar.SetCookies(u, []*http.Cookie{{Name: "SESSdemo", Value: "gone", Path: "/", MaxAge: -1}})
	if e := other.SaveSession(file); e != nil {
		t.Fatal(e)
	}
	fresh, _ := New(Config{BaseURL: s.URL})
	if e := fresh.LoadSession(file); e != nil {
		t.Fatal(e)
	}
	if _, e := fresh.Get(context.Background(), "/user", nil); Code(e) != "auth" {
		t.Fatal("deleted cookie resurrected")
	}
}

func TestOriginAndRedirectProtection(t *testing.T) {
	var hits atomic.Int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer evil.Close()
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, evil.URL, 302) })
	for _, path := range []string{evil.URL, "//example.com/", "https://user:pass@example.com/"} {
		if _, e := c.Get(context.Background(), path, nil); e == nil {
			t.Error("accepted foreign origin")
		}
	}
	if _, e := c.Get(context.Background(), "/redirect", nil); e == nil {
		t.Fatal("followed foreign redirect")
	}
	if hits.Load() != 0 {
		t.Fatal("foreign host contacted")
	}
}

func TestPaginationAndRelativeLinks(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div id="content"><h1 id="page-title">List</h1><table><thead><tr><th>Name</th></tr></thead><tbody><tr><td><a href="/item">One</a></td></tr></tbody></table>`)
		if r.URL.Query().Get("page") == "" {
			fmt.Fprint(w, `<ul><li class="pager-next"><a href="?page=1">Next</a></li></ul>`)
		}
		fmt.Fprint(w, "</div>")
	})
	x, e := c.Pages(context.Background(), "/list", nil, true, 5)
	if e != nil || x.Count != 2 || x.Next != "" {
		t.Fatalf("pagination %+v %v", x, e)
	}
	rows := CompactRows(x)
	if rows.Count != 2 || rows.Rows[0].Values["Name"] != "One" {
		t.Fatalf("rows %+v", rows)
	}
	if !strings.HasPrefix(rows.Rows[0].Links["Name"][0].URL, c.BaseURL) {
		t.Fatal("unresolved link")
	}
	x, e = c.Pages(context.Background(), "/list", nil, true, 1)
	if e != nil || !x.Truncated || x.Next == "" {
		t.Fatal("limit not reported")
	}
}

func TestDownloadAtomicAndHTMLLogin(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/expired" {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, `<form id="user-login"></form>`)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="../../work.txt"`)
		fmt.Fprint(w, "file bytes")
	})
	dir := t.TempDir()
	v, e := c.Download(context.Background(), "/file", dir, false)
	if e != nil {
		t.Fatal(e)
	}
	if v.Path != filepath.Join(dir, "work.txt") || v.Bytes != 10 || len(v.SHA256) != 64 {
		t.Fatalf("download %+v", v)
	}
	if _, e = c.Download(context.Background(), "/file", dir, false); Code(e) != "exists" {
		t.Fatal("overwrote existing download")
	}
	dest := filepath.Join(dir, "expired.pdf")
	if _, e = c.Download(context.Background(), "/expired", dest, false); Code(e) != "auth" {
		t.Fatalf("wanted auth error: %v", e)
	}
	if _, e = os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("wrote login page as file")
	}
}

func TestValidationAndAPIError(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" {
			fmt.Fprint(w, "3")
			return
		}
		if r.Method == "POST" {
			fmt.Fprint(w, `<div class="messages error">Upload failed</div><div id="content">Form</div>`)
			return
		}
		fmt.Fprint(w, formFixture)
	})
	_, f, e := c.Prepare(context.Background(), "/edit", "edit-form", nil, nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.Submit(context.Background(), f, nil, nil, nil); Code(e) != "validation" {
		t.Fatalf("missing validation error: %v", e)
	}
	if _, e = c.API(context.Background(), "GET", "/api", nil); Code(e) != "permission" {
		t.Fatalf("missing API permission error: %v", e)
	}
}

func TestParseQuizOptions(t *testing.T) {
	d, e := goquery.NewDocumentFromReader(strings.NewReader(`<div id="content"><form id="quiz-question-answering-form" action="/node/1/take/3" method="post"><label for="a">Answer A</label><input id="a" name="question[1][answer]" type="radio" value="17"><input type="submit" name="op" value="Next"><input type="submit" name="op" value="Back"></form></div>`))
	if e != nil {
		t.Fatal(e)
	}
	p := parsePage(d, "https://example.test/node/1/take", 200)
	f, e := p.Form("")
	if e != nil {
		t.Fatal(e)
	}
	if f.Action != "https://example.test/node/1/take/3" || len(f.Fields) != 3 || f.Fields[0].Label != "Answer A" || f.Fields[1].Value != "Next" {
		t.Fatalf("quiz form %+v", f)
	}
}

func TestExpiredCookieDoesNotExtendMaxAge(t *testing.T) {
	c, _ := New(Config{})
	u, _ := url.Parse(c.BaseURL)
	c.jar.SetCookies(u, []*http.Cookie{{Name: "SESS", Value: "v", Path: "/", MaxAge: 1}})
	for _, x := range c.jar.entries {
		if x.Cookie.MaxAge != 0 || x.Cookie.Expires.Before(time.Now()) {
			t.Fatal("max-age not converted to absolute expiry")
		}
	}
}
