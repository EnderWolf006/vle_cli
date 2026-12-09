package cli

import (
	"net/url"
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"github.com/zycdu/vle-cli/internal/vle"
)

func (a *app) page() *cobra.Command {
	g := &cobra.Command{Use: "page", Aliases: []string{"resources"}, Short: "Read any accessible page as structured text, links, tables and forms"}
	p := pageFlags{}
	var full bool
	get := cmd("get PATH", "Read a page (action URLs such as /take can change server state)", 1, func(_ *cobra.Command, args []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		path := args[0]
		if _, e := strconv.ParseUint(path, 10, 64); e == nil {
			path = "/node/" + path
		}
		return a.collection(c, path, p, nil, full)
	})
	p.bind(get)
	get.Flags().BoolVar(&full, "full", false, "Include site-wide navigation and search form")
	g.AddCommand(get)
	return g
}
func (a *app) modules() *cobra.Command {
	g := &cobra.Command{Use: "modules", Aliases: []string{"courses"}, Short: "Registered modules, archived modules and course resources"}
	p := pageFlags{all: true}
	var current, academic, study string
	list := cmd("list", "List registered modules with filters", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		path, e := c.UserPath(a.ctx, "modules")
		if e != nil {
			return e
		}
		q, e := p.values(url.Values{"current": {current}})
		if e != nil {
			return e
		}
		if academic != "" || study != "" || (current != "All" && current != "0" && current != "1") {
			page, e := c.Get(a.ctx, path, nil)
			if e != nil {
				return e
			}
			f, e := page.Form("views-exposed-form-user-registered-modules-page-1")
			if e != nil {
				return e
			}
			for key, value := range map[string]string{"academic_year": academic, "study_year": study, "current": current} {
				if value == "" {
					continue
				}
				resolved, e := vle.ResolveOption(f, key, value)
				if e != nil {
					return e
				}
				q.Set(key, resolved)
			}
		}
		r, e := c.Pages(a.ctx, path, q, p.all, p.limit)
		return a.output(vle.CompactRows(r), e)
	})
	p.bind(list)
	list.Flags().StringVar(&current, "current", "All", "All, 1 (current) or 0 (archived)")
	list.Flags().StringVar(&academic, "academic-year", "", "Academic year label (2026-27) or option ID")
	list.Flags().StringVar(&study, "study-year", "", "Study year label (Year 3) or option ID")
	p2 := pageFlags{all: true}
	var full, includeFiles bool
	var search, kind string
	get := cmd("get MODULE", "Read module by URL, course code or unique title fragment", 1, func(_ *cobra.Command, args []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		path, e := c.ResolveModule(a.ctx, args[0])
		if e != nil {
			return e
		}
		return a.collectionView(c, path, p2, nil, full, search, kind, includeFiles)
	})
	get.Aliases = []string{"resources"}
	p2.bind(get)
	get.Flags().BoolVar(&full, "full", false, "Include complete page text, forms, tables and links")
	get.Flags().StringVar(&search, "search", "", "Filter resource titles, body text and attachment names")
	get.Flags().StringVar(&kind, "type", "", "Filter by resource type returned in items")
	get.Flags().BoolVar(&includeFiles, "files", false, "Include attachment URLs; default shows file counts")
	g.AddCommand(list, get)
	return g
}
func (a *app) feedback() *cobra.Command {
	g := &cobra.Command{Use: "feedback", Short: "Assessment feedback, provisional marks and submitted work"}
	pf := pageFlags{all: true}
	list := cmd("list", "List feedback as compact records", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		q, e := pf.values(nil)
		if e != nil {
			return e
		}
		r, e := c.Pages(a.ctx, "/feedback", q, pf.all, pf.limit)
		return a.output(vle.CompactRows(r), e)
	})
	pf.bind(list)
	g.AddCommand(list)
	var full bool
	get := cmd("get ID", "Read criteria, comments, scores and file links", 1, func(_ *cobra.Command, args []string) error {
		path, e := idPath(args[0], "/emark/mark/", "")
		if e != nil {
			return e
		}
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, path, nil)
		return a.outputPage(p, e, full)
	})
	get.Flags().BoolVar(&full, "full", false, "Include site-wide navigation and search form")
	g.AddCommand(get)
	return g
}
func (a *app) search() *cobra.Command {
	p := pageFlags{all: true}
	var full bool
	c := cmd("search QUERY", "Search indexed site content", 1, func(_ *cobra.Command, args []string) error {
		client, e := a.getClient(true)
		if e != nil {
			return e
		}
		return a.collectionView(client, "/search/node", p, url.Values{"keys": {args[0]}}, full, "", "", false)
	})
	p.bind(c)
	c.Flags().BoolVar(&full, "full", false, "Include complete source pages")
	return c
}
func (a *app) discussions() *cobra.Command {
	g := &cobra.Command{Use: "discussions", Short: "Group discussion forums and topics"}
	p := pageFlags{all: true}
	var full bool
	list := cmd("list", "List discussions for the signed-in user", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		path, e := c.UserPath(a.ctx, "group-discussion-topics")
		if e != nil {
			return e
		}
		return a.collectionView(c, path, p, nil, full, "", "", false)
	})
	p.bind(list)
	list.Flags().BoolVar(&full, "full", false, "Include complete source pages")
	var getFull bool
	get := cmd("get PATH", "Read a discussion and discover reply/create forms", 1, func(_ *cobra.Command, args []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, args[0], nil)
		return a.outputPage(p, e, getFull)
	})
	get.Flags().BoolVar(&getFull, "full", false, "Include site-wide navigation and search form")
	g.AddCommand(list, get)
	return g
}
func (a *app) timetable() *cobra.Command {
	g := &cobra.Command{Use: "timetable", Short: "Timetable JSON API: sessions, periods, teachers, rooms and groups"}
	var start, end, staff, room, group string
	var full bool
	list := cmd("list", "Read scheduled sessions with date and audience filters", 0, func(_ *cobra.Command, _ []string) error {
		q := url.Values{}
		for _, d := range []string{start, end} {
			if d != "" {
				if _, e := time.Parse("2006-01-02", d); e != nil {
					return usage("dates must use YYYY-MM-DD")
				}
			}
		}
		if start != "" && end != "" && start > end {
			return usage("start must not be later than end")
		}
		for k, v := range map[string]string{"start": start, "end": end, "staffID": staff, "roomID": room, "groupID": group} {
			if v != "" {
				if k == "end" && len(v) == 10 {
					v += " 23:59:59"
				}
				q.Set(k, v)
			}
		}
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		v, e := c.API(a.ctx, "POST", "/sis/api/v1/timetable/cards", q)
		var out any = v
		if e == nil && !full {
			out = vle.NormalizeTimetable(v)
		}
		return a.output(out, e)
	})
	list.Flags().StringVar(&start, "start", "", "Start date YYYY-MM-DD")
	list.Flags().StringVar(&end, "end", "", "Inclusive end date YYYY-MM-DD")
	list.Flags().StringVar(&staff, "staff", "", "Teacher ID")
	list.Flags().StringVar(&room, "room", "", "Room ID")
	list.Flags().StringVar(&group, "group", "", "Group ID")
	list.Flags().BoolVar(&full, "full", false, "Return raw upstream JSON map instead of sorted items")
	g.AddCommand(list)
	for _, endpoint := range []string{"periods", "staff", "rooms", "groups"} {
		endpoint := endpoint
		g.AddCommand(cmd(endpoint, "Read timetable "+endpoint, 0, func(_ *cobra.Command, _ []string) error {
			c, e := a.getClient(true)
			if e != nil {
				return e
			}
			v, e := c.API(a.ctx, "GET", "/sis/api/v1/timetable/"+endpoint, nil)
			return a.output(v, e)
		}))
	}
	return g
}
func (a *app) account() *cobra.Command {
	g := &cobra.Command{Use: "account", Short: "Profile and account settings; submit changes via forms submit"}
	var getFull bool
	get := cmd("get", "Read current profile", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, "/user", nil)
		return a.outputPage(p, e, getFull)
	})
	get.Flags().BoolVar(&getFull, "full", false, "Include site-wide navigation and search form")
	g.AddCommand(get)
	for _, name := range []string{"edit", "password"} {
		name := name
		var full bool
		sub := cmd(name, "Inspect "+name+" form and fields", 0, func(_ *cobra.Command, _ []string) error {
			c, e := a.getClient(true)
			if e != nil {
				return e
			}
			path, e := c.UserPath(a.ctx, name)
			if e != nil {
				return e
			}
			p, e := c.Get(a.ctx, path, nil)
			return a.outputPage(p, e, full)
		})
		sub.Flags().BoolVar(&full, "full", false, "Include site-wide navigation and search form")
		g.AddCommand(sub)
	}
	return g
}
