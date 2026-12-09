package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/zycdu/vle-cli/internal/vle"
)

// Version defaults to the source version and is set from the tag in release builds.
var Version = "0.4.1"

type app struct {
	ctx                   context.Context
	in                    io.Reader
	out, err              io.Writer
	base, session, format string
	formatExplicit        bool
	humanErr              bool
	isTTY                 func(any) bool
	timeout               time.Duration
	client                *vle.Client
	loaded                bool
}

func Run(ctx context.Context, args []string, in io.Reader, out, stderr io.Writer) int {
	return runApp(&app{ctx: ctx, in: in, out: out, err: stderr, isTTY: isTerminal}, args)
}

func runApp(a *app, args []string) int {
	if a.isTTY == nil {
		a.isTTY = isTerminal
	}
	root := a.root()
	root.SetArgs(args)
	e := root.ExecuteContext(a.ctx)
	if e == nil {
		return 0
	}
	code := vle.Code(e)
	var ve *vle.Error
	if !errors.As(e, &ve) {
		msg := e.Error()
		if strings.HasPrefix(msg, "unknown command") || strings.HasPrefix(msg, "unknown flag") || strings.HasPrefix(msg, "unknown shorthand flag") {
			code = "usage"
		}
		ve = &vle.Error{Code: code, Message: msg}
		if code == "usage" {
			ve.Hint = "Run `" + exe() + " --help` or `" + exe() + " schema COMMAND` to list valid commands and flags."
		}
	}
	if code == "auth" && ve.Hint == "" {
		ve.Hint = a.loginHint()
		if ve.Data == nil {
			ve.Data = map[string]any{"session_file": a.session, "base_url": a.base}
		}
	}
	if a.humanErr {
		_, _ = fmt.Fprintln(a.err, "Error: "+ve.Message)
		if ve.Hint != "" {
			_, _ = fmt.Fprintln(a.err, "Hint: "+ve.Hint)
		}
	} else {
		_ = json.NewEncoder(a.err).Encode(map[string]any{"ok": false, "error": ve})
	}
	switch code {
	case "usage":
		return 2
	case "auth":
		return 3
	case "permission":
		return 4
	case "validation":
		return 5
	}
	return 1
}
func defaultSession() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir, _ = os.UserConfigDir()
	}
	return filepath.Join(dir, "vle", "session.json")
}
func (a *app) root() *cobra.Command {
	root := &cobra.Command{Use: "vle", Short: "Agent-friendly CLI for the Stirling College VLE", Long: rootLong, Version: Version, SilenceUsage: true, SilenceErrors: true}
	root.SetIn(a.in)
	root.SetOut(a.out)
	root.SetErr(a.err)
	root.PersistentFlags().StringVar(&a.base, "base-url", vle.DefaultBaseURL, "VLE origin")
	root.PersistentFlags().StringVar(&a.session, "session", defaultSession(), "Session file (contains cookies, never a password)")
	root.PersistentFlags().DurationVar(&a.timeout, "timeout", 45*time.Second, "HTTP request timeout, increase for large uploads")
	root.PersistentFlags().StringVar(&a.format, "format", "json", "Output format: json or text")
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		a.formatExplicit = cmd.Flags().Changed("format")
		if a.format != "json" && a.format != "text" {
			return usage("format must be json or text")
		}
		for name, minimum := range map[string]int{"page": 0, "max-pages": 1, "assignment": 1} {
			if cmd.Flags().Lookup(name) != nil {
				value, _ := cmd.Flags().GetInt(name)
				if value < minimum {
					return usage(fmt.Sprintf("%s must be at least %d", name, minimum))
				}
			}
		}
		if cmd.Flags().Lookup("query") != nil {
			pairs, _ := cmd.Flags().GetStringArray("query")
			if _, e := parsePairs(pairs); e != nil {
				return e
			}
		}
		return nil
	}
	root.SetFlagErrorFunc(func(c *cobra.Command, e error) error { return usage(e.Error()) })
	root.AddCommand(a.login("login"), a.logout("logout"), a.status("whoami"), a.auth(), a.schema(root), a.dashboard(), a.feed(), a.modules(), a.page(), a.forms(), a.files(), a.feedback(), a.timetable(), a.assignments(), a.quiz(), a.blog(), a.discussions(), a.account(), a.search(), a.simple("announcements", "Read announcements", "/announcements"), a.simple("charter", "Read student charter", "/charter"))
	return root
}

const rootLong = `Agent-friendly CLI for the Stirling College VLE. Output is JSON on stdout
({"ok":true,"data":...}); errors are JSON on stderr with a "hint" field.

Getting started:
  vle login -u USERNAME                              Log in (prompts for the password)
  vle login -u USERNAME --password-env VLE_PASSWORD  Log in without a terminal (agents, scripts)
  vle whoami                                         Check the session (exit code 3 = not logged in)
  vle dashboard                                      Current modules, deadlines and feedback
  vle schema [COMMAND...]                            Machine-readable command and flag catalog

Write commands only print a plan unless --execute is given.`

func usage(s string) error { return &vle.Error{Code: "usage", Message: s} }
func (a *app) getClient(auth bool) (*vle.Client, error) {
	if a.client == nil {
		c, e := vle.New(vle.Config{BaseURL: a.base, Timeout: a.timeout})
		if e != nil {
			return nil, e
		}
		a.client = c
	}
	if auth && !a.loaded {
		e := a.client.LoadSession(a.session)
		if e != nil {
			if os.IsNotExist(e) {
				return nil, &vle.Error{Code: "auth", Message: "not logged in (no saved session at " + a.session + ")"}
			}
			return nil, e
		}
		a.loaded = true
	}
	return a.client, nil
}
func (a *app) emit(v any) error {
	if a.format == "text" {
		switch x := v.(type) {
		case authSummary:
			return renderAuthText(a.out, x)
		case vle.Page:
			return renderPageText(a.out, x)
		case vle.Collection:
			for _, p := range x.Pages {
				if e := renderPageText(a.out, p); e != nil {
					return e
				}
				if _, e := fmt.Fprintln(a.out); e != nil {
					return e
				}
			}
			if x.HasMore {
				_, e := fmt.Fprintln(a.out, "More: "+x.Next)
				return e
			}
			return nil
		case vle.Document:
			for _, u := range x.Units {
				tag := fmt.Sprintf("[%s %d offset %d]", u.Kind, u.Number, u.Offset)
				if u.Matched {
					tag = fmt.Sprintf("[%s %d offset %d match]", u.Kind, u.Number, u.Offset)
				}
				if _, e := fmt.Fprintf(a.out, "%s\n%s\n\n", tag, u.Text); e != nil {
					return e
				}
			}
			for _, w := range x.Warnings {
				if _, e := fmt.Fprintln(a.out, "Warning: "+w); e != nil {
					return e
				}
			}
			if x.HasMore {
				_, e := fmt.Fprintf(a.out, "More: --from %d --offset %d\n", x.NextUnit, x.NextOffset)
				return e
			}
			return nil
		case vle.Resources:
			if _, e := fmt.Fprintf(a.out, "%s\n%d resources, %d pages\n\n", x.Title, x.Count, x.Pages); e != nil {
				return e
			}
			for _, it := range x.Items {
				if _, e := fmt.Fprintf(a.out, "%s (%d files)\n%s\n%s\n", it.Title, it.FileCount, it.URL, it.Snippet); e != nil {
					return e
				}
				for _, f := range it.Files {
					if _, e := fmt.Fprintf(a.out, "  %s: %s\n", f.Text, f.URL); e != nil {
						return e
					}
				}
			}
			if x.HasMore {
				_, e := fmt.Fprintln(a.out, "More: "+x.Next)
				return e
			}
			return nil
		}
		b, e := json.Marshal(v)
		if e != nil {
			return e
		}
		var value any
		decoder := json.NewDecoder(strings.NewReader(string(b)))
		decoder.UseNumber()
		if e = decoder.Decode(&value); e != nil {
			return e
		}
		return renderText(a.out, value, "")
	}
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(map[string]any{"ok": true, "data": v})
}
func renderText(w io.Writer, value any, indent string) error {
	switch x := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			switch x[k].(type) {
			case map[string]any, []any:
				if _, e := fmt.Fprintln(w, indent+k+":"); e != nil {
					return e
				}
				if e := renderText(w, x[k], indent+"  "); e != nil {
					return e
				}
			default:
				if _, e := fmt.Fprintf(w, "%s%s: %v\n", indent, k, x[k]); e != nil {
					return e
				}
			}
		}
	case []any:
		for _, v := range x {
			if _, e := fmt.Fprintln(w, indent+"-"); e != nil {
				return e
			}
			if e := renderText(w, v, indent+"  "); e != nil {
				return e
			}
		}
	default:
		_, e := fmt.Fprintln(w, indent+fmt.Sprint(x))
		return e
	}
	return nil
}

func renderPageText(w io.Writer, p vle.Page) error {
	title := strings.TrimSpace(p.Title)
	text := strings.TrimSpace(p.Text)
	firstLine, _, _ := strings.Cut(text, "\n")
	if title != "" && !strings.EqualFold(strings.TrimSpace(firstLine), title) {
		if _, e := fmt.Fprintln(w, title); e != nil {
			return e
		}
	}
	if text != "" {
		if _, e := fmt.Fprintln(w, text); e != nil {
			return e
		}
	}
	if len(p.Files) > 0 {
		if _, e := fmt.Fprintln(w, "\nFiles:"); e != nil {
			return e
		}
		for _, f := range p.Files {
			if _, e := fmt.Fprintf(w, "  %s: %s\n", f.Text, f.URL); e != nil {
				return e
			}
		}
	}
	return nil
}

func (a *app) save() error {
	if a.client != nil {
		return a.client.SaveSession(a.session)
	}
	return nil
}
func (a *app) output(v any, e error) error {
	if e != nil {
		return e
	}
	if e = a.save(); e != nil {
		return &vle.Error{Code: "session_write", Message: e.Error(), Data: v}
	}
	return a.emit(v)
}
func (a *app) outputPage(p vle.Page, e error, full bool) error {
	if e != nil {
		return e
	}
	if !full {
		p = vle.CompactPage(p)
	}
	return a.output(p, nil)
}
func cmd(use, short string, n int, fn func(*cobra.Command, []string) error) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: func(c *cobra.Command, args []string) error {
		if len(args) != n {
			return usage(fmt.Sprintf("expected %d argument(s); see %s --help", n, c.CommandPath()))
		}
		return nil
	}, RunE: fn}
}
func idPath(value, prefix, suffix string) (string, error) {
	if strings.HasPrefix(value, "/") || strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://") {
		return value, nil
	}
	if _, e := strconv.ParseUint(value, 10, 64); e != nil {
		return "", usage("expected a numeric ID or site URL/path")
	}
	return prefix + value + suffix, nil
}
func parsePairs(items []string) (url.Values, error) {
	v := url.Values{}
	for _, s := range items {
		k, x, ok := strings.Cut(s, "=")
		if !ok || k == "" {
			return nil, usage("expected NAME=VALUE: " + s)
		}
		v.Add(k, x)
	}
	return v, nil
}

type pageFlags struct {
	all         bool
	limit, page int
	query       []string
}

func (p *pageFlags) bind(c *cobra.Command) {
	c.Flags().BoolVar(&p.all, "all", p.all, "Follow pagination; --all=false reads one page")
	c.Flags().IntVar(&p.limit, "max-pages", 100, "Maximum pages for --all")
	c.Flags().IntVar(&p.page, "page", 0, "Zero-based page number")
	c.Flags().StringArrayVar(&p.query, "query", nil, "Query NAME=VALUE (repeatable)")
}
func (p pageFlags) values(extra url.Values) (url.Values, error) {
	q, e := parsePairs(p.query)
	if e != nil {
		return nil, e
	}
	if p.page < 0 {
		return nil, usage("page must be non-negative")
	}
	if p.limit < 1 {
		return nil, usage("max-pages must be positive")
	}
	if p.page > 0 {
		q.Set("page", strconv.Itoa(p.page))
	}
	for k, v := range extra {
		q[k] = v
	}
	return q, nil
}
func (a *app) collection(c *vle.Client, path string, p pageFlags, extra url.Values, full bool) error {
	q, e := p.values(extra)
	if e != nil {
		return e
	}
	r, e := c.Pages(a.ctx, path, q, p.all, p.limit)
	if e == nil && !full {
		r = vle.CompactCollection(r)
	}
	return a.output(r, e)
}

func (a *app) collectionView(c *vle.Client, path string, p pageFlags, extra url.Values, full bool, search, kind string, includeFiles bool) error {
	q, e := p.values(extra)
	if e != nil {
		return e
	}
	if full && (search != "" || kind != "") {
		return usage("--full cannot be combined with --search or --type")
	}
	r, e := c.Pages(a.ctx, path, q, p.all, p.limit)
	if e != nil {
		return e
	}
	if full {
		return a.output(r, nil)
	}
	if search == "" && kind == "" {
		hasItems := false
		for _, page := range r.Pages {
			if len(page.Items) > 0 {
				hasItems = true
				break
			}
		}
		if !hasItems {
			return a.output(vle.CompactCollection(r), nil)
		}
	}
	return a.output(vle.CompactResources(r, search, kind, includeFiles), nil)
}

func (a *app) simple(name, description, path string) *cobra.Command {
	p := pageFlags{all: true}
	var full bool
	c := cmd(name, description, 0, func(_ *cobra.Command, _ []string) error {
		client, e := a.getClient(true)
		if e != nil {
			return e
		}
		q, e := p.values(nil)
		if e != nil {
			return e
		}
		r, e := client.Pages(a.ctx, path, q, p.all, p.limit)
		if e != nil {
			return e
		}
		hasItems := false
		for _, page := range r.Pages {
			if len(page.Items) > 0 {
				hasItems = true
				break
			}
		}
		if full {
			return a.output(r, nil)
		}
		if !hasItems {
			return a.output(vle.CompactCollection(r), nil)
		}
		return a.output(vle.CompactResources(r, "", "", false), nil)
	})
	p.bind(c)
	c.Flags().BoolVar(&full, "full", false, "Include complete source pages")
	return c
}
func (a *app) dashboard() *cobra.Command {
	return cmd("dashboard", "Current modules, deadlines, feedback and feed", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		v, e := c.Dashboard(a.ctx)
		return a.output(v, e)
	})
}
func (a *app) feed() *cobra.Command { return a.simple("feed", "Read the latest course content", "/") }
func (a *app) schema(root *cobra.Command) *cobra.Command {
	var brief bool
	c := &cobra.Command{Use: "schema [COMMAND...]", Short: "Machine-readable command and flag catalog; pass a command path to narrow it", Args: cobra.ArbitraryArgs, RunE: func(_ *cobra.Command, args []string) error {
		var walk func(*cobra.Command) map[string]any
		walk = func(c *cobra.Command) map[string]any {
			children := []any{}
			for _, sub := range c.Commands() {
				if sub.Hidden || sub.Name() == "help" || sub.Name() == "completion" {
					continue
				}
				children = append(children, walk(sub))
			}
			if brief {
				m := map[string]any{"command": c.CommandPath(), "description": c.Short}
				if c.Flags().Lookup("execute") != nil {
					m["supports_execution_plan"] = true
				}
				if len(children) > 0 {
					m["children"] = children
				}
				return m
			}
			flags := []map[string]any{}
			c.LocalFlags().VisitAll(func(f *pflag.Flag) {
				flag := map[string]any{"name": f.Name, "type": f.Value.Type(), "default": f.DefValue, "description": f.Usage}
				if f.Shorthand != "" {
					flag["shorthand"] = f.Shorthand
				}
				flags = append(flags, flag)
			})
			m := map[string]any{"command": c.CommandPath(), "use": c.Use, "description": c.Short, "flags": flags, "supports_execution_plan": c.Flags().Lookup("execute") != nil, "children": children}
			if len(c.Aliases) > 0 {
				m["aliases"] = c.Aliases
			}
			if c.Example != "" {
				m["example"] = c.Example
			}
			return m
		}
		target := root
		if len(args) > 0 {
			found, rest, e := root.Find(args)
			if e != nil || len(rest) > 0 || found == root {
				return usage("unknown command path: " + strings.Join(args, " "))
			}
			target = found
		}
		out := map[string]any{"version": Version, "commands": walk(target)}
		if target == root {
			out["output_envelope"] = "{ok:true,data:...} on stdout / {ok:false,error:{code,message,hint?,data?}} on stderr"
			out["global_flags"] = root.PersistentFlags().FlagUsages()
			out["exit_codes"] = map[string]int{"success": 0, "error": 1, "usage": 2, "auth": 3, "permission": 4, "validation": 5}
			out["getting_started"] = []string{
				"vle whoami  # exit 3 means not logged in",
				"vle login -u USERNAME  # interactive password prompt (human terminal)",
				"vle login -u USERNAME --password-env VLE_PASSWORD  # no terminal: agents and scripts",
				"vle auth import --file COOKIE_FILE  # alternative: browser Cookie header",
				"vle dashboard",
			}
		}
		return a.emit(out)
	}}
	c.Flags().BoolVar(&brief, "brief", false, "Only command paths and descriptions (small); drill down with schema COMMAND")
	return c
}
