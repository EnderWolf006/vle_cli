package vle

import (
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
