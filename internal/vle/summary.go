package vle

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Record struct {
	Values map[string]string `json:"values"`
	Links  map[string][]Link `json:"links,omitempty"`
}
type Records struct {
	Rows      []Record `json:"rows"`
	Count     int      `json:"count"`
	Pages     int      `json:"pages"`
	Next      string   `json:"next,omitempty"`
	Truncated bool     `json:"truncated"`
	HasMore   bool     `json:"has_more"`
	Filters   []Form   `json:"filters,omitempty"`
}

func CompactRows(c Collection) Records {
	out := Records{Rows: []Record{}, Pages: c.Count, Next: c.Next, Truncated: c.Truncated, HasMore: c.HasMore}
	for _, p := range c.Pages {
		if len(out.Filters) == 0 {
			for _, f := range p.Forms {
				if strings.Contains(f.ID, "exposed") || strings.Contains(f.ID, "filter") {
					out.Filters = append(out.Filters, f)
				}
			}
		}
		for _, t := range p.Tables {
			if len(t.Headers) == 0 {
				continue
			}
			for _, row := range t.Rows {
				if len(row) != len(t.Headers) {
					continue
				}
				r := Record{Values: map[string]string{}, Links: map[string][]Link{}}
				used := map[string]bool{}
				for i, h := range t.Headers {
					if h == "" {
						h = "column_" + strconv.Itoa(i+1)
					}
					base := h
					for n := 2; used[h]; n++ {
						h = base + "_" + strconv.Itoa(n)
					}
					used[h] = true
					r.Values[h] = row[i].Text
					if len(row[i].Links) > 0 {
						r.Links[h] = row[i].Links
					}
				}
				out.Rows = append(out.Rows, r)
			}
		}
	}
	out.Count = len(out.Rows)
	return out
}

type ItemSummary struct {
	ID        string `json:"id,omitempty"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Type      string `json:"type,omitempty"`
	Submitted string `json:"submitted,omitempty"`
	Files     []Link `json:"files,omitempty"`
	FileCount int    `json:"file_count"`
	Snippet   string `json:"snippet,omitempty"`
}

func SummarizeItems(items []Item) []ItemSummary {
	out := make([]ItemSummary, 0, len(items))
	for _, x := range items {
		out = append(out, ItemSummary{ID: x.ID, Title: x.Title, URL: x.URL, Type: x.Type, Submitted: x.Submitted, FileCount: len(x.Files), Snippet: clip(clean(x.Text), 280)})
	}
	return out
}
func ResolveOption(f Form, field, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	for _, x := range f.Fields {
		if x.Name != field {
			continue
		}
		if x.Disabled {
			return "", fail("usage", "filter field is disabled: "+field)
		}
		for _, o := range x.Options {
			if !o.Disabled && (o.Value == value || strings.EqualFold(o.Label, value)) {
				return o.Value, nil
			}
		}
		return "", fail("usage", "unknown option for "+field+": "+value)
	}
	return "", fail("form", "filter field not found: "+field)
}

// FilterForms drops site-wide chrome forms such as the header search box.
func FilterForms(forms []Form) []Form {
	out := make([]Form, 0, len(forms))
	for _, f := range forms {
		if f.ID == "search-block-form" {
			continue
		}
		out = append(out, f)
	}
	return out
}

// CompactPage removes repeated site chrome (navigation sidebar and global search form).
func CompactPage(p Page) Page {
	p.Navigation = nil
	p.Forms = FilterForms(p.Forms)
	return p
}

// CompactCollection applies CompactPage to every page in a collection.
func CompactCollection(c Collection) Collection {
	pages := make([]Page, len(c.Pages))
	for i, p := range c.Pages {
		pages[i] = CompactPage(p)
	}
	c.Pages = pages
	return c
}

// TimetableSessions is a normalized, chronologically sorted timetable response.
type TimetableSessions struct {
	Items []any `json:"items"`
	Count int   `json:"count"`
}

// NormalizeTimetable converts the upstream ID-keyed session map into a sorted items slice.
func NormalizeTimetable(raw any) any {
	if b, ok := raw.(json.RawMessage); ok {
		var decoded any
		if json.Unmarshal(b, &decoded) != nil {
			return raw
		}
		raw = decoded
	}
	switch v := raw.(type) {
	case map[string]any:
		items := make([]any, 0, len(v))
		for _, item := range v {
			items = append(items, item)
		}
		sort.Slice(items, func(i, j int) bool {
			mi, _ := items[i].(map[string]any)
			mj, _ := items[j].(map[string]any)
			si, sj := fmt.Sprint(mi["start"]), fmt.Sprint(mj["start"])
			if si != sj {
				return si < sj
			}
			return fmt.Sprint(mi["teachingsessionID"]) < fmt.Sprint(mj["teachingsessionID"])
		})
		return TimetableSessions{Items: items, Count: len(items)}
	case []any:
		return TimetableSessions{Items: v, Count: len(v)}
	default:
		return raw
	}
}

var quizResultPathRe = regexp.MustCompile(`/node/(\d+)/quiz-results/`)

// EnrichQuizResults extracts Quiz ID from result URLs when not already present as a column.
func EnrichQuizResults(r Records) Records {
	for i := range r.Rows {
		if r.Rows[i].Values["Quiz ID"] != "" {
			continue
		}
		for _, list := range r.Rows[i].Links {
			for _, l := range list {
				if m := quizResultPathRe.FindStringSubmatch(l.URL); len(m) == 2 {
					r.Rows[i].Values["Quiz ID"] = m[1]
					break
				}
			}
			if r.Rows[i].Values["Quiz ID"] != "" {
				break
			}
		}
	}
	return r
}
