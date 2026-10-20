package vle

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

type Link struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}
type Cell struct {
	Text  string `json:"text"`
	Links []Link `json:"links,omitempty"`
}
type Table struct {
	Headers []string `json:"headers"`
	Rows    [][]Cell `json:"rows"`
}
type Option struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Selected bool   `json:"selected,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}
type Field struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Label    string   `json:"label,omitempty"`
	Value    string   `json:"value,omitempty"`
	Required bool     `json:"required,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
	Checked  bool     `json:"checked,omitempty"`
	Multiple bool     `json:"multiple,omitempty"`
	Options  []Option `json:"options,omitempty"`
}
type Form struct {
	ID       string  `json:"id"`
	Action   string  `json:"action"`
	Method   string  `json:"method"`
	Encoding string  `json:"encoding,omitempty"`
	Fields   []Field `json:"fields"`
	defaults url.Values
}
type Item struct {
	ID        string `json:"id,omitempty"`
	Type      string `json:"type,omitempty"`
	Title     string `json:"title"`
	URL       string `json:"url,omitempty"`
	Submitted string `json:"submitted,omitempty"`
	Text      string `json:"text"`
	Links     []Link `json:"links,omitempty"`
	Files     []Link `json:"files,omitempty"`
}
type Message struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
type Page struct {
	URL        string    `json:"url"`
	Status     int       `json:"status"`
	Title      string    `json:"title"`
	Text       string    `json:"text"`
	Items      []Item    `json:"items"`
	Links      []Link    `json:"links"`
	Files      []Link    `json:"files"`
	Tables     []Table   `json:"tables"`
	Forms      []Form    `json:"forms"`
	Messages   []Message `json:"messages,omitempty"`
	Next       string    `json:"next,omitempty"`
	HasMore    bool      `json:"has_more"`
	Navigation []Link    `json:"navigation,omitempty"`
}

func attr(s *goquery.Selection, k string) string { v, _ := s.Attr(k); return v }
func clean(s string) string                      { return strings.Join(strings.Fields(s), " ") }
func readable(s *goquery.Selection) string {
	var out strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			out.WriteString(n.Data)
		}
		block := n.Type == html.ElementNode && strings.Contains("|p|div|li|tr|td|th|option|h1|h2|h3|h4|br|section|article|", "|"+n.Data+"|")
		if block {
			out.WriteString("\n")
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
		if block {
			out.WriteString("\n")
		}
	}
	for _, n := range s.Nodes {
		walk(n)
	}
	lines := []string{}
	for _, x := range strings.Split(out.String(), "\n") {
		if x = clean(x); x != "" {
			lines = append(lines, x)
		}
	}
	return strings.Join(lines, "\n")
}
func links(s *goquery.Selection, base *url.URL) []Link {
	out := []Link{}
	seen := map[string]bool{}
	s.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		h := attr(a, "href")
		if h == "" || strings.HasPrefix(h, "#") {
			return
		}
		u, e := base.Parse(h)
		if e != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return
		}
		t := clean(a.Text())
		if t == "" {
			t = clean(attr(a, "title"))
			if t == "" {
				t = clean(attr(a.Find("img").First(), "alt"))
			}
			if t == "" {
				return
			}
		}
		key := u.String() + "\n" + t
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, Link{t, u.String()})
	})
	return out
}
func fileLinks(ls []Link) []Link {
	out := []Link{}
	for _, l := range ls {
		u, _ := url.Parse(l.URL)
		if strings.HasPrefix(u.Path, "/system/files/") || strings.HasPrefix(u.Path, "/emark/submittedwork/") || strings.HasPrefix(u.Path, "/sites/default/files/") {
			out = append(out, l)
		}
	}
	return out
}
func parsePage(doc *goquery.Document, raw string, status int) Page {
	base, _ := url.Parse(raw)
	p := Page{URL: raw, Status: status, Items: []Item{}, Tables: []Table{}, Forms: []Form{}}
	p.Title = clean(doc.Find("#page-title").First().Text())
	if p.Title == "" {
		p.Title = clean(doc.Find("title").First().Text())
	}
	p.Navigation = links(doc.Find("#sidebar-first,#sidebar-second,#secondary-menu,.tabs"), base)
	doc.Find(".messages").Each(func(_ int, s *goquery.Selection) {
		typ := "status"
		if s.HasClass("error") {
			typ = "error"
		} else if s.HasClass("warning") {
			typ = "warning"
		}
		p.Messages = append(p.Messages, Message{typ, clean(s.Text())})
	})
	doc.Find("script,style,noscript").Remove()
	main := doc.Find("#content").First()
	if main.Length() == 0 {
		main = doc.Find("main").First()
	}
	if main.Length() == 0 {
		main = doc.Find("body").First()
	}
	if main.Length() == 0 {
		main = doc.Selection
	}
	p.Text = readable(main)
	p.Links = links(main, base)
	p.Files = fileLinks(p.Links)
	next := main.Find(".pager-next a").First()
	if h := attr(next, "href"); h != "" {
		if u, e := base.Parse(h); e == nil {
			p.Next = u.String()
		}
	}
	p.HasMore = p.Next != ""
	main.Find(".node,li.search-result").Each(func(_ int, s *goquery.Selection) {
		if s.ParentsFiltered(".node,li.search-result").Length() > 0 {
			return
		}
		it := Item{ID: strings.TrimPrefix(attr(s, "id"), "node-"), Title: clean(s.Find("h2,h3").First().Text()), Submitted: clean(s.Find(".submitted").Text()), Text: readable(s.Find(".content,.search-snippet")), Links: links(s, base)}
		for _, cl := range strings.Fields(attr(s, "class")) {
			if strings.HasPrefix(cl, "node-") && cl != "node-teaser" && cl != "node-promoted" {
				it.Type = strings.TrimPrefix(cl, "node-")
				break
			}
		}
		if it.Title == "" {
			it.Title = p.Title
		}
		if h := attr(s.Find("h2 a,h3 a").First(), "href"); h != "" {
			u, _ := base.Parse(h)
			if u != nil {
				it.URL = u.String()
			}
		} else {
			it.URL = raw
		}
		it.Files = fileLinks(it.Links)
		p.Items = append(p.Items, it)
	})
	main.Find("table").Each(func(_ int, s *goquery.Selection) {
		t := Table{Headers: []string{}, Rows: [][]Cell{}}
		s.Find("tr").Each(func(_ int, row *goquery.Selection) {
			if row.ParentsFiltered("table").First().Nodes[0] != s.Nodes[0] {
				return
			}
			cells := row.ChildrenFiltered("th,td")
			if cells.Length() == 0 {
				return
			}
			if row.ParentsFiltered("thead").Length() > 0 || (len(t.Headers) == 0 && len(t.Rows) == 0 && row.ChildrenFiltered("th").Length() == cells.Length()) {
				cells.Each(func(_ int, x *goquery.Selection) { t.Headers = append(t.Headers, clean(x.Text())) })
				return
			}
			r := []Cell{}
			cells.Each(func(_ int, x *goquery.Selection) { r = append(r, Cell{Text: clean(x.Text()), Links: links(x, base)}) })
			t.Rows = append(t.Rows, r)
		})
		p.Tables = append(p.Tables, t)
	})
	// Search forms may live outside main; expose every form, with CSRF values kept private.
	doc.Find("form").Each(func(_ int, s *goquery.Selection) { p.Forms = append(p.Forms, parseForm(s, base)) })
	return p
}
func parseForm(s *goquery.Selection, base *url.URL) Form {
	f := Form{ID: attr(s, "id"), Method: strings.ToUpper(attr(s, "method")), Encoding: attr(s, "enctype"), Fields: []Field{}, defaults: url.Values{}}
	if f.Method == "" {
		f.Method = "GET"
	}
	a, _ := base.Parse(attr(s, "action"))
	if a != nil {
		f.Action = a.String()
	}
	s.Find("input[name],select[name],textarea[name],button[name]").Each(func(_ int, e *goquery.Selection) {
		typ := strings.ToLower(attr(e, "type"))
		if e.Is("select") {
			typ = "select"
		} else if e.Is("textarea") {
			typ = "textarea"
		} else if typ == "" {
			typ = "text"
			if e.Is("button") {
				typ = "submit"
			}
		}
		x := Field{Name: attr(e, "name"), Type: typ, Value: attr(e, "value"), Required: e.Is("[required]") || e.HasClass("required"), Disabled: e.Is("[disabled]") || e.ParentsFiltered("fieldset[disabled]").Length() > 0, Checked: e.Is("[checked]"), Multiple: e.Is("[multiple]")}
		id := attr(e, "id")
		s.Find("label").Each(func(_ int, l *goquery.Selection) {
			if id != "" && attr(l, "for") == id {
				x.Label = clean(l.Text())
			}
		})
		if typ == "textarea" {
			x.Value = e.Text()
		}
		if (typ == "checkbox" || typ == "radio") && x.Value == "" {
			x.Value = "on"
		}
		if typ == "select" {
			e.Find("option").Each(func(_ int, o *goquery.Selection) {
				v, ok := o.Attr("value")
				if !ok {
					v = o.Text()
				}
				x.Options = append(x.Options, Option{v, clean(o.Text()), o.Is("[selected]"), o.Is("[disabled]") || o.ParentsFiltered("optgroup[disabled]").Length() > 0})
			})
		}
		if !x.Disabled {
			switch typ {
			case "submit", "button", "reset", "file", "image":
			case "checkbox", "radio":
				if x.Checked {
					f.defaults.Add(x.Name, x.Value)
				}
			case "select":
				selected := false
				for _, o := range x.Options {
					if o.Selected && !o.Disabled {
						f.defaults.Add(x.Name, o.Value)
						selected = true
					}
				}
				if !selected && !x.Multiple {
					for _, o := range x.Options {
						if !o.Disabled {
							f.defaults.Add(x.Name, o.Value)
							break
						}
					}
				}
			default:
				f.defaults.Add(x.Name, x.Value)
			}
		}
		if typ == "hidden" || typ == "password" {
			x.Value = ""
		}
		f.Fields = append(f.Fields, x)
	})
	return f
}
func (p Page) Form(id string) (Form, error) {
	if id != "" {
		for _, f := range p.Forms {
			if f.ID == id {
				return f, nil
			}
		}
		return Form{}, fail("form", "form not found: "+id)
	}
	candidates := []Form{}
	for _, f := range p.Forms {
		if f.ID != "search-block-form" {
			candidates = append(candidates, f)
		}
	}
	if len(candidates) != 1 {
		return Form{}, fail("form", "specify --form; expected exactly one non-search form")
	}
	return candidates[0], nil
}
func (p Page) Validate() error {
	for _, m := range p.Messages {
		if m.Type == "error" {
			return fail("validation", m.Text)
		}
	}
	return nil
}
