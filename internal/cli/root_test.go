package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zycdu/vle-cli/internal/vle"
)

func invoke(t *testing.T, args []string, stdin string) (int, map[string]any, string) {
	t.Helper()
	var out, err bytes.Buffer
	code := Run(context.Background(), args, strings.NewReader(stdin), &out, &err)
	var data map[string]any
	if code == 0 {
		if e := json.Unmarshal(out.Bytes(), &data); e != nil {
			t.Fatalf("invalid output: %s / %s", out.String(), err.String())
		}
	} else {
		if e := json.Unmarshal(err.Bytes(), &data); e != nil {
			t.Fatalf("invalid error: %s", err.String())
		}
	}
	return code, data, err.String()
}
func TestOfflineSchemaAndErrors(t *testing.T) {
	code, data, _ := invoke(t, []string{"schema"}, "")
	if code != 0 || data["ok"] != true {
		t.Fatal(data)
	}
	code, _, _ = invoke(t, []string{"--format", "invalid", "schema"}, "")
	if code != 2 {
		t.Fatal("wrong usage exit")
	}
	code, _, _ = invoke(t, []string{"--session", filepath.Join(t.TempDir(), "none.json"), "account", "get"}, "")
	if code != 3 {
		t.Fatal("wrong auth exit")
	}
	code, data, _ = invoke(t, []string{"quiz", "take", "123"}, "")
	if code != 0 || data["data"].(map[string]any)["executed"] != false {
		t.Fatal("quiz plan failed")
	}
}

func TestCLILocalReadAndTextWithoutSession(t *testing.T) {
	file := filepath.Join(t.TempDir(), "read.txt")
	if e := os.WriteFile(file, []byte("第一段\nSecond assignment\nThird"), 0600); e != nil {
		t.Fatal(e)
	}
	base := []string{"--session", filepath.Join(t.TempDir(), "missing.json"), "files", "read", file, "--local", "--search", "assignment"}
	code, data, _ := invoke(t, base, "")
	if code != 0 || len(data["data"].(map[string]any)["units"].([]any)) != 1 {
		t.Fatal(data)
	}
	var out, stderr bytes.Buffer
	code = Run(context.Background(), append([]string{"--format", "text"}, base...), strings.NewReader(""), &out, &stderr)
	if code != 0 || !strings.Contains(out.String(), "[line 2") || !strings.Contains(out.String(), "Second assignment") || stderr.Len() > 0 {
		t.Fatal(out.String(), stderr.String())
	}
	code, _, _ = invoke(t, []string{"files", "read", "unneeded", "--from", "0"}, "")
	if code != 2 {
		t.Fatal("invalid options should fail before auth")
	}
	for _, command := range [][]string{{"modules", "get", "CODE", "--max-pages", "0"}, {"feedback", "list", "--page", "-1"}, {"assignments", "get", "123", "--assignment", "0"}, {"files", "list", "/path", "--query", "invalid"}} {
		code, _, _ = invoke(t, append([]string{"--session", filepath.Join(t.TempDir(), "missing.json")}, command...), "")
		if code != 2 {
			t.Fatalf("usage validation requires auth: %v -> %d", command, code)
		}
	}
}

func TestCLICourseSummaryFullAndMaterials(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<main><h1 id="page-title">Sport Policy - SPSU9PY</h1>`)
		if r.URL.Query().Get("page") == "" {
			fmt.Fprint(w, `<article class="node node-resource" id="node-1"><h2><a href="/resource/one">Week 1</a></h2><div class="content"><p>Assignment guidance</p><a href="/system/files/Assignment%201.pptx">Assignment 1</a></div></article><li class="pager-next"><a href="?page=1">Next</a></li>`)
		} else {
			fmt.Fprint(w, `<article class="node node-resource" id="node-2"><h2><a href="/resource/two">Week 2</a></h2><div class="content"><a href="/system/files/Assignment%202.docx">Assignment 2 rubric</a></div></article>`)
		}
		fmt.Fprint(w, `</main>`)
	}))
	defer s.Close()
	session := filepath.Join(t.TempDir(), "session.json")
	c, _ := vle.New(vle.Config{BaseURL: s.URL})
	c.ImportCookies("SESSdemo=value")
	c.SaveSession(session)
	base := []string{"--base-url", s.URL, "--session", session}
	code, data, _ := invoke(t, append(base, "modules", "get", "/course"), "")
	if code != 0 {
		t.Fatal(data)
	}
	v := data["data"].(map[string]any)
	if v["count"] != float64(2) || v["page_count"] != float64(2) || v["has_more"] != false {
		t.Fatal(v)
	}
	items := v["items"].([]any)
	if items[0].(map[string]any)["files"] != nil || items[0].(map[string]any)["file_count"] != float64(1) {
		t.Fatal(items)
	}
	code, data, _ = invoke(t, append(base, "modules", "get", "/course", "--all=false", "--full"), "")
	v = data["data"].(map[string]any)
	if code != 0 || v["has_more"] != true || len(v["pages"].([]any)) != 1 {
		t.Fatal(data)
	}
	code, data, _ = invoke(t, append(base, "assignments", "materials", "/course", "--assignment", "1"), "")
	v = data["data"].(map[string]any)
	if code != 0 || v["count"] != float64(1) || v["has_more"] != false {
		t.Fatal(data)
	}
}

func TestCLIBatchFailurePreservesCompletedDownloads(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/course":
			fmt.Fprint(w, `<main><a href="/system/files/ok.txt">Good file</a><a href="/system/files/missing.txt">Missing file</a></main>`)
		case "/system/files/ok.txt":
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, "bytes")
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	dir := t.TempDir()
	session := filepath.Join(dir, "session.json")
	c, _ := vle.New(vle.Config{BaseURL: s.URL})
	c.ImportCookies("SESSdemo=value")
	c.SaveSession(session)
	code, data, _ := invoke(t, []string{"--base-url", s.URL, "--session", session, "files", "download-all", "/course", "--dir", dir}, "")
	if code != 1 {
		t.Fatal(data)
	}
	err := data["error"].(map[string]any)
	partial := err["data"].(map[string]any)
	if err["code"] != "partial_download" || len(partial["downloads"].([]any)) != 1 || len(partial["failures"].([]any)) != 1 {
		t.Fatal(data)
	}
	if _, e := os.Stat(filepath.Join(dir, "ok.txt.vle.json")); e != nil {
		t.Fatal(e)
	}
}
func TestCLIFormDryRunAndExecute(t *testing.T) {
	var posts atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			r.ParseForm()
			if r.Form.Get("title") != "Hello" || r.Form.Get("form_token") != "csrf" {
				t.Error("bad form")
			}
			fmt.Fprint(w, `<main><div class="messages status">Saved</div></main>`)
			return
		}
		fmt.Fprint(w, `<main><form id="edit" method="post" action="/edit"><input name="form_token" type="hidden" value="csrf"><input name="title"><input name="op" type="submit" value="Save"></form></main>`)
	}))
	defer s.Close()
	session := filepath.Join(t.TempDir(), "session.json")
	c, _ := vle.New(vle.Config{BaseURL: s.URL})
	c.ImportCookies("SESSdemo=value")
	c.SaveSession(session)
	base := []string{"--base-url", s.URL, "--session", session, "forms", "submit", "/edit", "--form", "edit", "--field", "title=Hello", "--button", "op=Save"}
	code, data, _ := invoke(t, base, "")
	if code != 0 || posts.Load() != 0 || data["data"].(map[string]any)["executed"] != false {
		t.Fatal("dry run sent a post")
	}
	code, _, _ = invoke(t, append(base, "--execute"), "")
	if code != 0 || posts.Load() != 1 {
		t.Fatal("execution failed")
	}
}
func TestAssignmentTwoPhaseAcrossProcesses(t *testing.T) {
	var uploads, finalized atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fid, token := "0", "initial"
		if r.Method == "POST" {
			if e := r.ParseMultipartForm(1 << 20); e != nil {
				t.Error(e)
				return
			}
			defer r.MultipartForm.RemoveAll()
			if r.FormValue("file_upload") == "Upload" {
				if uploads.Load() > 0 && (r.FormValue("fid") != "123" || r.FormValue("form_token") != "rebuilt") {
					t.Error("second upload lost previous state")
				}
				uploads.Add(1)
				fid = "123"
				token = "rebuilt"
				if _, _, e := r.FormFile("files[work]"); e != nil {
					t.Error(e)
				}
			} else {
				if r.FormValue("fid") != "123" || r.FormValue("form_token") != "rebuilt" {
					t.Error("lost rebuilt upload state")
				}
				finalized.Add(1)
				fmt.Fprint(w, `<main><div class="messages status">Submission saved</div></main>`)
				return
			}
		}
		fmt.Fprintf(w, `<main><form id="esubmit-submission-form" method="post" enctype="multipart/form-data" action="/sis/marksheet/7/esubmit"><input type="hidden" name="fid" value="%s"><input type="hidden" name="form_token" value="%s"><input name="files[work]" type="file"><input type="submit" name="file_upload" value="Upload"><input type="submit" name="op" value="Submit"></form></main>`, fid, token)
	}))
	defer s.Close()
	dir := t.TempDir()
	session := filepath.Join(dir, "session.json")
	file := filepath.Join(dir, "work.txt")
	os.WriteFile(file, []byte("my work"), 0600)
	c, _ := vle.New(vle.Config{BaseURL: s.URL})
	c.ImportCookies("SESSdemo=value")
	c.SaveSession(session)
	base := []string{"--base-url", s.URL, "--session", session}
	code, d, _ := invoke(t, append(base, "assignments", "upload", "7", file, "--execute"), "")
	if code != 0 || uploads.Load() != 1 || finalized.Load() != 0 {
		t.Fatal("upload phase failed")
	}
	draftPath := d["data"].(map[string]any)["draft_file"].(string)
	if st, e := os.Stat(draftPath); e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("draft not protected")
	}
	code, _, _ = invoke(t, append(base, "assignments", "upload", "7", file, "--execute"), "")
	if code != 0 || uploads.Load() != 2 || finalized.Load() != 0 {
		t.Fatal("second upload failed")
	}
	code, _, _ = invoke(t, append(base, "assignments", "submit", "7"), "")
	if code != 0 || finalized.Load() != 0 {
		t.Fatal("submit dry run mutated server")
	}
	code, _, _ = invoke(t, append(base, "assignments", "submit", "7", "--execute"), "")
	if code != 0 || finalized.Load() != 1 {
		t.Fatal("finalize failed")
	}
	if _, e := os.Stat(draftPath); !os.IsNotExist(e) {
		t.Fatal("draft not removed")
	}
}

func TestAgentFriendlyAuth(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	// Auth failures carry an actionable hint and the session path.
	code, data, _ := invoke(t, []string{"--session", missing, "dashboard"}, "")
	errv := data["error"].(map[string]any)
	if code != 3 || !strings.Contains(errv["hint"].(string), "login -u USERNAME") || errv["data"].(map[string]any)["session_file"] != missing {
		t.Fatal(data)
	}
	code, data, _ = invoke(t, []string{"--session", missing, "whoami"}, "")
	if code != 3 || data["error"].(map[string]any)["hint"] == nil {
		t.Fatal(data)
	}
	// Top-level login without a terminal explains the non-interactive options.
	code, data, _ = invoke(t, []string{"login", "-u", "someone"}, "")
	if code != 2 || !strings.Contains(data["error"].(map[string]any)["hint"].(string), "--password-env") {
		t.Fatal(data)
	}
	code, data, _ = invoke(t, []string{"login", "-u", "someone", "--password-env", "VLE_TEST_UNSET_PASSWORD"}, "")
	if code != 2 {
		t.Fatal(data)
	}
	// Unknown commands are usage errors, not internal errors.
	code, data, _ = invoke(t, []string{"signin"}, "")
	if code != 2 || data["error"].(map[string]any)["hint"] == nil {
		t.Fatal(data)
	}

	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			r.ParseForm()
			if r.PostForm.Get("pass") != "secret" {
				fmt.Fprint(w, `<form id="user-login" action="/user" method="post"><input name="name"><input name="pass" type="password"><input name="form_id" value="user_login" type="hidden"><input type="submit" name="op" value="Log in"></form>`)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "SESSdemo", Value: "ok", Path: "/"})
			http.Redirect(w, r, "/user", http.StatusFound)
			return
		}
		if c, e := r.Cookie("SESSdemo"); e != nil || c.Value != "ok" {
			fmt.Fprint(w, `<form id="user-login" action="/user" method="post"><input name="name"><input name="pass" type="password"><input name="form_id" value="user_login" type="hidden"><input type="submit" name="op" value="Log in"></form>`)
			return
		}
		fmt.Fprint(w, `<title>Ada Lovelace | College</title><main><h1 id="page-title">Ada Lovelace</h1><a href="/user/42/modules">Modules</a></main>`)
	}))
	defer s.Close()
	session := filepath.Join(t.TempDir(), "session.json")
	base := []string{"--base-url", s.URL, "--session", session}
	t.Setenv("VLE_TEST_PASSWORD", "wrong")
	code, data, _ = invoke(t, append(base, "login", "-u", "ada", "--password-env", "VLE_TEST_PASSWORD"), "")
	if code != 3 || !strings.Contains(data["error"].(map[string]any)["hint"].(string), "Do not retry") {
		t.Fatal(data)
	}
	t.Setenv("VLE_TEST_PASSWORD", "secret")
	code, data, _ = invoke(t, append(base, "login", "-u", "ada", "--password-env", "VLE_TEST_PASSWORD"), "")
	user := data["data"].(map[string]any)["user"].(map[string]any)
	if code != 0 || user["name"] != "Ada Lovelace" || user["id"] != "42" || data["data"].(map[string]any)["profile"] != nil {
		t.Fatal(data)
	}
	code, data, _ = invoke(t, append(base, "auth", "status", "--full"), "")
	if code != 0 || data["data"].(map[string]any)["profile"] == nil {
		t.Fatal(data)
	}
}

func TestSchemaFilter(t *testing.T) {
	code, data, _ := invoke(t, []string{"schema", "auth", "login"}, "")
	cmds := data["data"].(map[string]any)["commands"].(map[string]any)
	if code != 0 || cmds["command"] != "vle auth login" {
		t.Fatal(data)
	}
	code, data, _ = invoke(t, []string{"schema"}, "")
	if code != 0 || data["data"].(map[string]any)["getting_started"] == nil {
		t.Fatal(data)
	}
	code, data, _ = invoke(t, []string{"schema", "--brief"}, "")
	if code != 0 || data["data"].(map[string]any)["commands"].(map[string]any)["flags"] != nil {
		t.Fatal(data)
	}
	code, _, _ = invoke(t, []string{"schema", "nope"}, "")
	if code != 2 {
		t.Fatal("unknown schema path should be a usage error")
	}
}

func TestCompactPagesTimetableAndBlogBody(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sis/api/v1/timetable/cards":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"200":{"teachingsessionID":"200","start":"2026-12-11 14:00:00"},"100":{"teachingsessionID":"100","start":"2026-12-11 08:30:00"}}`)
		case "/node/add/blog-entry":
			fmt.Fprint(w, `<main><form id="blog-entry-node-form" action="/node/add/blog-entry" method="post"><input name="title" value=""><textarea name="body[und][0][value]"></textarea><select name="body[und][0][format]"><option value="plain_text" selected>Plain text</option></select><input type="hidden" name="form_build_id" value="b1"><input type="hidden" name="form_token" value="t1"><input type="hidden" name="form_id" value="blog_entry_node_form"><input type="submit" name="op" value="Save"></form></main>`)
		default:
			fmt.Fprint(w, `<div id="sidebar-first"><a href="/home">Home</a></div><main><h1 id="page-title">Assignment Brief</h1><p>Read carefully.</p><a href="/system/files/resource/brief.pdf">brief.pdf</a><form id="search-block-form" action="/search" method="post"><input name="keys"></form><form id="custom-form" action="/submit" method="post"><input name="x"></form></main>`)
		}
	}))
	defer s.Close()
	session := filepath.Join(t.TempDir(), "session.json")
	c, _ := vle.New(vle.Config{BaseURL: s.URL})
	c.ImportCookies("SESSdemo=value")
	c.SaveSession(session)
	base := []string{"--base-url", s.URL, "--session", session}

	// Default feedback get omits navigation and search-block-form; --full restores them.
	code, data, _ := invoke(t, append(base, "feedback", "get", "1"), "")
	if code != 0 {
		t.Fatal(data)
	}
	pg := data["data"].(map[string]any)
	if pg["navigation"] != nil || len(pg["forms"].([]any)) != 1 {
		t.Fatalf("expected compact page, got %v", pg)
	}
	code, data, _ = invoke(t, append(base, "feedback", "get", "1", "--full"), "")
	pg = data["data"].(map[string]any)
	if code != 0 || len(pg["navigation"].([]any)) == 0 || len(pg["forms"].([]any)) != 2 {
		t.Fatalf("expected full page, got %v", pg)
	}

	// forms inspect filters search-block-form by default.
	code, data, _ = invoke(t, append(base, "forms", "inspect", "/demo"), "")
	if code != 0 || len(data["data"].(map[string]any)["forms"].([]any)) != 1 {
		t.Fatalf("expected filtered forms, got %v", data)
	}

	// page get --format text avoids duplicate title and appends Files.
	var out, stderr bytes.Buffer
	code = Run(context.Background(), append(append([]string{"--format", "text"}, base...), "page", "get", "/demo"), strings.NewReader(""), &out, &stderr)
	if code != 0 || strings.Count(out.String(), "Assignment Brief") != 1 || !strings.Contains(out.String(), "Files:") || !strings.Contains(out.String(), "brief.pdf") {
		t.Fatalf("text output mismatch: code=%d out=%q err=%q", code, out.String(), stderr.String())
	}

	// timetable list returns chronologically sorted items by default; --full returns raw map.
	code, data, _ = invoke(t, append(base, "timetable", "list"), "")
	tt := data["data"].(map[string]any)
	if code != 0 || tt["count"] != float64(2) || tt["items"].([]any)[0].(map[string]any)["teachingsessionID"] != "100" {
		t.Fatalf("normalized timetable mismatch: %v", data)
	}
	code, data, _ = invoke(t, append(base, "timetable", "list", "--full"), "")
	if code != 0 || data["data"].(map[string]any)["100"] == nil {
		t.Fatalf("raw timetable mismatch: %v", data)
	}

	// blog create supports --body and rejects --body + --body-file together.
	code, data, _ = invoke(t, append(base, "blog", "create", "--title", "Hello", "--body", "Short note"), "")
	if code != 0 || data["data"].(map[string]any)["executed"] != false {
		t.Fatalf("blog create --body plan failed: %v", data)
	}
	code, _, _ = invoke(t, append(base, "blog", "create", "--title", "Hello", "--body", "x", "--body-file", "y"), "")
	if code != 2 {
		t.Fatalf("expected usage error when both --body and --body-file are set, got %d", code)
	}
}

func TestAuthTextAndHumanErrorOutput(t *testing.T) {
	var buf bytes.Buffer
	err := renderAuthText(&buf, authSummary{
		Authenticated: true,
		User:          map[string]string{"name": "Ada Lovelace", "id": "42"},
		SessionFile:   "/tmp/session.json",
		interactive:   true,
	})
	if err != nil || !strings.Contains(buf.String(), "Logged in as Ada Lovelace (ID: 42)") || !strings.Contains(buf.String(), "Session saved to: /tmp/session.json") || !strings.Contains(buf.String(), "You can now return to your agent.") {
		t.Fatalf("unexpected renderAuthText: %q %v", buf.String(), err)
	}

	var out, stderr bytes.Buffer
	code := runApp(&app{
		ctx:      context.Background(),
		in:       strings.NewReader(""),
		out:      &out,
		err:      &stderr,
		humanErr: true,
		isTTY:    func(any) bool { return true },
	}, []string{"--session", filepath.Join(t.TempDir(), "missing.json"), "whoami"})
	if code != 3 || !strings.Contains(stderr.String(), "Error: ") || !strings.Contains(stderr.String(), "Hint: ") || strings.HasPrefix(strings.TrimSpace(stderr.String()), "{") {
		t.Fatalf("expected human-readable error, got code=%d stderr=%q", code, stderr.String())
	}
}
