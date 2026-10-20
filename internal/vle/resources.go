package vle

import (
	"context"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}

type Resources struct {
	URL       string        `json:"url"`
	Title     string        `json:"title"`
	Items     []ItemSummary `json:"items"`
	Count     int           `json:"count"`
	Pages     int           `json:"page_count"`
	HasMore   bool          `json:"has_more"`
	Next      string        `json:"next,omitempty"`
	Truncated bool          `json:"truncated"`
}

func CompactResources(c Collection, search, kind string, includeFiles bool) Resources {
	out := Resources{Items: []ItemSummary{}, Pages: c.Count, HasMore: c.HasMore, Next: c.Next, Truncated: c.Truncated}
	seen := map[string]bool{}
	for _, p := range c.Pages {
		if out.URL == "" {
			out.URL, out.Title = p.URL, p.Title
		}
		for _, it := range p.Items {
			if kind != "" && !strings.EqualFold(kind, it.Type) {
				continue
			}
			text := it.Title + "\n" + it.Text
			for _, f := range it.Files {
				decoded, _ := url.PathUnescape(f.URL)
				text += "\n" + f.Text + "\n" + decoded
			}
			if search != "" && !strings.Contains(strings.ToLower(text), strings.ToLower(search)) {
				continue
			}
			key := it.URL + "\n" + it.ID
			if seen[key] {
				continue
			}
			seen[key] = true
			summary := SummarizeItems([]Item{it})[0]
			if search != "" {
				body := clean(it.Text)
				needle := strings.ToLower(clean(search))
				if index := strings.Index(strings.ToLower(body), needle); index >= 0 {
					start := max(0, len([]rune(strings.ToLower(body)[:index]))-90)
					summary.Snippet = clip(string([]rune(body)[start:]), 280)
					if start > 0 {
						summary.Snippet = "..." + summary.Snippet
					}
				} else {
					for _, f := range it.Files {
						name, _ := url.PathUnescape(f.URL)
						if strings.Contains(strings.ToLower(f.Text+" "+name), needle) {
							summary.Snippet = "Attachment: " + clip(f.Text, 240)
							break
						}
					}
				}
			}
			if includeFiles {
				summary.Files = it.Files
			}
			out.Items = append(out.Items, summary)
		}
	}
	out.Count = len(out.Items)
	return out
}

type LinkedFile struct {
	Link
	SourceURL   string `json:"source_url"`
	SourceTitle string `json:"source_title"`
}

func CollectionFiles(c Collection) []LinkedFile {
	out := []LinkedFile{}
	seen := map[string]bool{}
	for _, p := range c.Pages {
		for _, it := range p.Items {
			for _, f := range it.Files {
				if !seen[f.URL] {
					seen[f.URL] = true
					out = append(out, LinkedFile{f, it.URL, it.Title})
				}
			}
		}
		for _, f := range p.Files {
			if !seen[f.URL] {
				seen[f.URL] = true
				out = append(out, LinkedFile{f, p.URL, p.Title})
			}
		}
	}
	return out
}

func FilterFiles(files []LinkedFile, search string, extensions []string) []LinkedFile {
	out := []LinkedFile{}
	for _, f := range files {
		u, _ := url.Parse(f.URL)
		name, _ := url.PathUnescape(u.Path)
		if search != "" && !strings.Contains(strings.ToLower(f.Text+" "+name+" "+f.SourceTitle), strings.ToLower(search)) {
			continue
		}
		if len(extensions) > 0 {
			matched := false
			for _, ext := range extensions {
				if strings.EqualFold(path.Ext(name), "."+strings.TrimPrefix(ext, ".")) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, f)
	}
	return out
}

type Assignment struct {
	ID          string `json:"id,omitempty"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Deadline    string `json:"deadline,omitempty"`
	Timezone    string `json:"timezone"`
	Module      string `json:"module,omitempty"`
	Association string `json:"association,omitempty"`
	Evidence    string `json:"evidence,omitempty"`
}
type Assignments struct {
	Items    []Assignment `json:"items"`
	Count    int          `json:"count"`
	Scope    string       `json:"scope"`
	Warnings []string     `json:"warnings,omitempty"`
}

var deadlineRE = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}):?\s*`)
var assignmentIDRE = regexp.MustCompile(`/marksheet/(\d+)/esubmit`)
var codeRE = regexp.MustCompile(`(?i)\b[a-z]+\d[a-z0-9]*\b`)
var wordRE = regexp.MustCompile(`[a-z]+`)

// Dashboard deadlines do not carry course IDs. A title match is explicitly an inference.
func assignmentMatches(title, module string) bool {
	module = codeRE.ReplaceAllString(strings.ToLower(module), "")
	words := wordRE.FindAllString(module, -1)
	titleWords := map[string]bool{}
	for _, w := range wordRE.FindAllString(strings.ToLower(title), -1) {
		titleWords[strings.TrimSuffix(w, "s")] = true
	}
	n := 0
	for _, w := range words {
		if len(w) < 3 || w == "the" || w == "and" {
			continue
		}
		n++
		if !titleWords[strings.TrimSuffix(w, "s")] {
			return false
		}
	}
	return n > 0
}

func (c *Client) Assignments(ctx context.Context, module string) (Assignments, error) {
	out := Assignments{Items: []Assignment{}, Scope: "dashboard_upcoming_deadlines"}
	moduleURL, moduleTitle := "", ""
	if module != "" {
		out.Warnings = []string{"Module filtering uses title inference; deadlines without matching course words can be omitted."}
		path, e := c.ResolveModule(ctx, module)
		if e != nil {
			return out, e
		}
		p, e := c.Get(ctx, path, nil)
		if e != nil {
			return out, e
		}
		moduleURL, moduleTitle = p.URL, p.Title
	}
	d, e := c.Dashboard(ctx)
	if e != nil {
		return out, e
	}
	for _, l := range d.Deadlines {
		it := Assignment{Title: l.Text, URL: l.URL, Timezone: "unspecified_by_source"}
		if m := deadlineRE.FindStringSubmatch(l.Text); len(m) > 0 {
			it.Deadline = m[1]
			it.Title = l.Text[len(m[0]):]
		}
		if m := assignmentIDRE.FindStringSubmatch(l.URL); len(m) > 0 {
			it.ID = m[1]
		}
		if module != "" {
			if !assignmentMatches(it.Title, moduleTitle) {
				continue
			}
			it.Module, it.Association, it.Evidence = moduleURL, "inferred_title_match", moduleTitle+" ~ "+it.Title
		}
		out.Items = append(out.Items, it)
	}
	out.Count = len(out.Items)
	return out, nil
}

type Material struct {
	LinkedFile
	Relation string `json:"relation"`
	Evidence string `json:"evidence"`
}
type Materials struct {
	Module      string     `json:"module"`
	Assignment  int        `json:"assignment"`
	Items       []Material `json:"items"`
	Count       int        `json:"count"`
	Association string     `json:"association"`
	HasMore     bool       `json:"has_more"`
	Next        string     `json:"next,omitempty"`
	Truncated   bool       `json:"truncated"`
}

var materialNumberRE = regexp.MustCompile(`(?i)\b(?:assignment|assessment)\s*[-:]?\s*(\d+)\b|\bA(\d+)\b`)
var sharedRE = regexp.MustCompile(`(?i)handbook|cover\s*sheet|submission\s*cover|referenc\w*|\bAPA\b|policy\s*analysis[^/\n]*?\bexample\b|example[^/\n]*?policy\s*analysis`)

func AssignmentMaterials(c Collection, number int) Materials {
	out := Materials{Assignment: number, Items: []Material{}, Association: "inferred_from_attachment_labels", HasMore: c.HasMore, Next: c.Next, Truncated: c.Truncated}
	if len(c.Pages) > 0 {
		out.Module = c.Pages[0].URL
	}
	for _, f := range CollectionFiles(c) {
		name, _ := url.PathUnescape(f.URL)
		label := f.Text + " " + name
		matches := materialNumberRE.FindAllStringSubmatch(label, -1)
		if len(matches) > 0 {
			for _, m := range matches {
				n := m[1]
				if n == "" {
					n = m[2]
				}
				if n == strconv.Itoa(number) {
					out.Items = append(out.Items, Material{f, "assignment_specific", m[0]})
					break
				}
			}
			continue
		}
		if evidence := sharedRE.FindString(label); evidence != "" {
			out.Items = append(out.Items, Material{f, "shared_or_example", evidence})
		}
	}
	out.Count = len(out.Items)
	return out
}
