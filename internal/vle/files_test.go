package vle

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestBatchDownloadCollisionProvenanceResumeAndFailure(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="same.txt"`)
		fmt.Fprint(w, r.URL.Path)
	})
	files := []Link{{Text: "First", URL: c.BaseURL + "/one"}, {Text: "Missing", URL: c.BaseURL + "/broken"}, {Text: "Second", URL: c.BaseURL + "/two"}}
	pages := Collection{Count: 1, Pages: []Page{{URL: c.BaseURL + "/course", Items: []Item{{Title: "Week 1", URL: c.BaseURL + "/resource", Files: files}}}}}
	dir := t.TempDir()
	r := c.DownloadFiles(context.Background(), pages, dir, BatchDownloadOptions{})
	if len(r.Downloads) != 2 || len(r.Failures) != 1 || r.Failures[0].Code != "not_found" || r.Downloads[0].Path == r.Downloads[1].Path {
		t.Fatalf("%+v", r)
	}
	for _, v := range r.Downloads {
		var metadata Download
		b, e := os.ReadFile(v.Manifest)
		if e != nil || json.Unmarshal(b, &metadata) != nil || metadata.RequestedURL != v.URL || metadata.SourceTitle != "Week 1" || metadata.SourceURL != c.BaseURL+"/resource" || metadata.OriginalName != "same.txt" || metadata.DownloadedAt == "" {
			t.Fatalf("manifest: %+v %v", metadata, e)
		}
	}
	again := c.DownloadFiles(context.Background(), pages, dir, BatchDownloadOptions{SkipExisting: true})
	if len(again.Downloads) != 2 || !again.Downloads[0].Skipped || !again.Downloads[1].Skipped {
		t.Fatalf("resume: %+v", again)
	}
	if e := os.WriteFile(r.Downloads[0].Path, []byte("fake"), 0600); e != nil {
		t.Fatal(e)
	}
	again = c.DownloadFiles(context.Background(), pages, dir, BatchDownloadOptions{SkipExisting: true})
	if len(again.Downloads) != 2 || again.Downloads[0].Skipped || again.Downloads[0].Path == r.Downloads[0].Path {
		t.Fatalf("corrupt file skipped: %+v", again)
	}
}

func TestBatchDoesNotTrustUnrelatedFileOrSymlink(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="same.txt"`)
		fmt.Fprint(w, "data")
	})
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "same.txt"), []byte("mine"), 0600); e != nil {
		t.Fatal(e)
	}
	pages := Collection{Pages: []Page{{Files: []Link{{Text: "File", URL: c.BaseURL + "/one"}}}}}
	r := c.DownloadFiles(context.Background(), pages, dir, BatchDownloadOptions{SkipExisting: true})
	if len(r.Failures) != 0 || len(r.Downloads) != 1 || r.Downloads[0].Skipped || r.Downloads[0].Path == filepath.Join(dir, "same.txt") {
		t.Fatalf("%+v", r)
	}
	v := r.Downloads[0]
	if e := os.Remove(v.Path); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(filepath.Join(dir, "same.txt"), v.Path); e != nil {
		t.Fatal(e)
	}
	if _, ok := verifiedDownload(v); ok {
		t.Fatal("trusted a symlink")
	}
}
