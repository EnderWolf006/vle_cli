package vle

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

var userRE = regexp.MustCompile(`/user/(\d+)/(?:modules|feedback|edit|quiz-results)`)
var moduleRE = regexp.MustCompile(`^/\d{4}-\d{2}/`)

func (c *Client) UserPath(ctx context.Context, suffix string) (string, error) {
	p, e := c.Get(ctx, "/user", nil)
	if e != nil {
		return "", e
	}
	for _, l := range append(p.Links, p.Navigation...) {
		if m := userRE.FindStringSubmatch(l.URL); len(m) > 0 {
			return "/user/" + m[1] + "/" + suffix, nil
		}
	}
	return "", fail("parse", "cannot discover current user ID from profile links")
}

type Collection struct {
	Pages     []Page `json:"pages"`
	Count     int    `json:"page_count"`
	Truncated bool   `json:"truncated"`
	Next      string `json:"next,omitempty"`
	HasMore   bool   `json:"has_more"`
}

func (c *Client) Pages(ctx context.Context, path string, q url.Values, all bool, limit int) (Collection, error) {
	if limit < 1 {
		return Collection{}, fail("usage", "max-pages must be positive")
	}
	result := Collection{Pages: []Page{}}
	seen := map[string]bool{}
	for {
		p, e := c.Get(ctx, path, q)
		if e != nil {
			return result, e
		}
		if seen[p.URL] {
			return result, fail("pagination", "server returned a repeated page")
		}
		seen[p.URL] = true
		if p.Next != "" {
			// Some pagers omit active filters. Keep them in both continuation output and requests.
			next, e := c.Resolve(p.Next)
			if e != nil {
				return result, e
			}
			current, _ := url.Parse(p.URL)
			values := next.Query()
			for k, v := range current.Query() {
				if k != "page" && !values.Has(k) {
					values[k] = v
				}
			}
			next.RawQuery = values.Encode()
			p.Next = next.String()
		}
		result.Pages = append(result.Pages, p)
		result.Count++
		result.Next = p.Next
		result.HasMore = p.Next != ""
		if !all || p.Next == "" {
			break
		}
		if result.Count >= limit {
			result.Truncated = true
			break
		}
		path = p.Next
		q = nil
	}
	return result, nil
}

type Dashboard struct {
	Modules   []Link        `json:"modules"`
	Deadlines []Link        `json:"deadlines"`
	Feedback  []Link        `json:"feedback"`
	Links     []Link        `json:"links"`
	Feed      []ItemSummary `json:"feed"`
	Next      string        `json:"next,omitempty"`
	HasMore   bool          `json:"has_more"`
}

func (c *Client) Dashboard(ctx context.Context) (Dashboard, error) {
	p, e := c.Get(ctx, "/", nil)
	if e != nil {
		return Dashboard{}, e
	}
	d := Dashboard{Modules: []Link{}, Deadlines: []Link{}, Feedback: []Link{}, Links: p.Navigation, Feed: SummarizeItems(p.Items), Next: p.Next, HasMore: p.HasMore}
	seen := map[string]bool{}
	for _, l := range p.Navigation {
		if seen[l.URL] {
			continue
		}
		seen[l.URL] = true
		u, _ := url.Parse(l.URL)
		switch {
		case strings.Contains(u.Path, "/esubmit"):
			d.Deadlines = append(d.Deadlines, l)
		case strings.HasPrefix(u.Path, "/emark/mark/"):
			d.Feedback = append(d.Feedback, l)
		case moduleRE.MatchString(u.Path):
			d.Modules = append(d.Modules, l)
		}
	}
	return d, nil
}
func (c *Client) ResolveModule(ctx context.Context, query string) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", fail("usage", "module query must not be empty")
	}
	if strings.HasPrefix(query, "/") || strings.HasPrefix(query, "https://") || strings.HasPrefix(query, "http://") {
		u, e := c.Resolve(query)
		if e != nil {
			return "", e
		}
		return u.String(), nil
	}
	path, e := c.UserPath(ctx, "modules")
	if e != nil {
		return "", e
	}
	pages, e := c.Pages(ctx, path, url.Values{"current": {"All"}}, true, 100)
	if e != nil {
		return "", e
	}
	found := map[string]bool{}
	if pages.HasMore {
		return "", fail("pagination", "module catalog exceeds 100 pages; use an exact module URL")
	}
	for _, p := range pages.Pages {
		for _, t := range p.Tables {
			for _, row := range t.Rows {
				for _, cell := range row {
					for _, l := range cell.Links {
						u, _ := url.Parse(l.URL)
						if moduleRE.MatchString(u.Path) && strings.Contains(strings.ToLower(l.Text), strings.ToLower(query)) {
							found[l.URL] = true
						}
					}
				}
			}
		}
	}
	if len(found) == 0 {
		return "", fail("not_found", "module not found; use modules list or an exact path")
	}
	if len(found) > 1 {
		return "", fail("ambiguous", "multiple modules match; use an exact module URL from modules list")
	}
	for u := range found {
		return u, nil
	}
	panic("unreachable")
}
