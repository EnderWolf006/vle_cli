package vle

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestModuleResolutionAcrossFilteredPages(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user" {
			fmt.Fprint(w, `<main><a href="/user/7/modules">Modules</a></main>`)
			return
		}
		if r.URL.Query().Get("current") != "All" {
			t.Error("lost filter")
		}
		if r.URL.Query().Get("page") == "" {
			fmt.Fprint(w, `<main><li class="pager-next"><a href="?page=1">Next</a></li></main>`)
		} else {
			fmt.Fprint(w, `<main><table><tr><td><a href="/2026-27/course/sport-policy">Sport Policy - SPSU9PY</a></td></tr></table></main>`)
		}
	})
	path, e := c.ResolveModule(context.Background(), "spsu9py")
	if e != nil || !strings.HasSuffix(path, "/2026-27/course/sport-policy") {
		t.Fatal(path, e)
	}
	if _, e := c.ResolveModule(context.Background(), "  "); Code(e) != "usage" {
		t.Fatal(e)
	}
	pages, e := c.Pages(context.Background(), "/user/7/modules", url.Values{"current": {"All"}}, false, 10)
	if e != nil || !pages.HasMore || pages.Truncated || !strings.Contains(pages.Next, "current=All") {
		t.Fatalf("%+v %v", pages, e)
	}
}

func TestResourceFilteringAndMaterialEvidence(t *testing.T) {
	files := []Link{
		{Text: "Guide", URL: "https://example.test/system/files/Assignment%201%20Guide.pptx"},
		{Text: "Assessment 1 Rubric", URL: "https://example.test/system/files/rubric.docx"},
		{Text: "Assessment 2 Rubric", URL: "https://example.test/system/files/rubric2.docx"},
		{Text: "Handbook", URL: "https://example.test/system/files/book.docx"},
		{Text: "Referencing", URL: "https://example.test/system/files/apa.pdf"},
		{Text: "Slides", URL: "https://example.test/system/files/week3.pptx"},
	}
	c := Collection{Count: 2, Pages: []Page{{URL: "course", Items: []Item{{ID: "1", Title: "Week 1", URL: "resource1", Text: "Policy analysis", Type: "resource", Files: files[:2]}}}, {Items: []Item{{ID: "2", Title: "Week 2", URL: "resource2", Type: "resource", Files: files[2:]}}}}}
	r := CompactResources(c, "assignment 1", "resource", false)
	// Search sees both the attachment label and decoded URL.
	if r.Count != 1 || r.Pages != 2 {
		t.Fatalf("%+v", r)
	}
	if r.Items[0].FileCount != 2 || len(r.Items[0].Files) != 0 {
		t.Fatalf("overlarge summary: %+v", r)
	}
	if r.Items[0].Snippet != "Attachment: Guide" {
		t.Fatalf("search excerpt misses attachment: %+v", r)
	}
	r = CompactResources(c, "", "", true)
	if len(r.Items[0].Files) != 2 {
		t.Fatalf("attachment expansion: %+v", r)
	}
	if ls := FilterFiles(CollectionFiles(c), "assignment 1", []string{"pptx"}); len(ls) != 1 || ls[0].SourceTitle != "Week 1" {
		t.Fatalf("filter: %+v", ls)
	}
	m := AssignmentMaterials(c, 1)
	if m.Count != 4 || m.Items[0].SourceTitle != "Week 1" || m.Items[0].Relation != "assignment_specific" {
		t.Fatalf("%+v", m)
	}
	for _, f := range m.Items {
		if strings.Contains(f.URL, "rubric2") || f.Evidence == "" {
			t.Fatalf("wrong assignment: %+v", f)
		}
	}
	if !assignmentMatches("Sports Policy Policy Analysis", "Sport Policy - SPSU9PY") || assignmentMatches("Sports Science Essay", "Sport Policy - SPSU9PY") {
		t.Fatal("incorrect title inference")
	}
}

func TestAssignmentsHaveSourceScopeAndDeadline(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div id="sidebar-first"><a href="/sis/marksheet/123/esubmit">2026-10-23 23:59:00: Sports Policy Policy Analysis</a></div><main></main>`)
	})
	r, e := c.Assignments(context.Background(), "")
	if e != nil || r.Count != 1 || r.Scope != "dashboard_upcoming_deadlines" || r.Items[0].Deadline != "2026-10-23 23:59:00" || r.Items[0].ID != "123" || r.Items[0].Timezone != "unspecified_by_source" {
		t.Fatalf("%+v %v", r, e)
	}
}

func TestTablesWithoutTheadAndDuplicateHeaders(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<main><table><tr><th>Name</th><th>Name</th></tr><tr><td>First</td><td><a href="/second">Second</a></td></tr></table></main>`)
	})
	p, e := c.Get(context.Background(), "/table", nil)
	if e != nil {
		t.Fatal(e)
	}
	r := CompactRows(Collection{Pages: []Page{p}, Count: 1})
	if r.Count != 1 || r.Rows[0].Values["Name"] != "First" || r.Rows[0].Values["Name_2"] != "Second" || len(r.Rows[0].Links["Name_2"]) != 1 {
		t.Fatalf("lost table column: %+v", r)
	}
}
