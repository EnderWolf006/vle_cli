package cli

import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/zycdu/vle-cli/internal/vle"
)

type writeFlags struct {
	execute              bool
	fields, files, unset []string
	fieldsFile, button   string
}

func (w *writeFlags) bind(c *cobra.Command) {
	c.Flags().BoolVar(&w.execute, "execute", false, "Send the operation; otherwise return a plan")
	c.Flags().StringArrayVar(&w.fields, "field", nil, "Form NAME=VALUE (repeatable)")
	c.Flags().StringArrayVar(&w.files, "file", nil, "Upload FIELD=LOCAL_PATH (repeatable)")
	c.Flags().StringArrayVar(&w.unset, "unset", nil, "Omit a default field, e.g. uncheck a checkbox")
	c.Flags().StringVar(&w.fieldsFile, "fields-json", "", "JSON object of field values; file path or - for stdin")
	c.Flags().StringVar(&w.button, "button", "", "Submit button NAME=VALUE from form inspection")
}
func (a *app) inputs(w writeFlags) (url.Values, []vle.Upload, error) {
	v, e := parsePairs(w.fields)
	if e != nil {
		return nil, nil, e
	}
	if w.fieldsFile != "" {
		var b []byte
		if w.fieldsFile == "-" {
			b, e = io.ReadAll(io.LimitReader(a.in, 4<<20))
		} else {
			b, e = os.ReadFile(w.fieldsFile)
		}
		if e != nil {
			return nil, nil, e
		}
		var m map[string]json.RawMessage
		if e = json.Unmarshal(b, &m); e != nil {
			return nil, nil, usage("invalid fields JSON")
		}
		for k, r := range m {
			var s string
			if json.Unmarshal(r, &s) == nil {
				v[k] = []string{s}
				continue
			}
			var ss []string
			if json.Unmarshal(r, &ss) != nil {
				return nil, nil, usage("JSON field values must be strings or arrays of strings")
			}
			v[k] = ss
		}
	}
	if w.button != "" {
		b, e := parsePairs([]string{w.button})
		if e != nil {
			return nil, nil, e
		}
		for k, x := range b {
			v[k] = x
		}
	}
	uploads := []vle.Upload{}
	for _, s := range w.files {
		k, x, ok := strings.Cut(s, "=")
		if !ok || k == "" || x == "" {
			return nil, nil, usage("file must be FIELD=LOCAL_PATH")
		}
		uploads = append(uploads, vle.Upload{Field: k, Path: x})
	}
	return v, uploads, nil
}
func (a *app) write(path, id string, w writeFlags, defaults url.Values) error {
	c, e := a.getClient(true)
	if e != nil {
		return e
	}
	fields, files, e := a.inputs(w)
	if e != nil {
		return e
	}
	for k, v := range defaults {
		if _, ok := fields[k]; !ok {
			fields[k] = v
		}
	}
	plan, f, e := c.Prepare(a.ctx, path, id, fields, w.unset, files)
	if e != nil {
		return e
	}
	if !w.execute {
		return a.output(plan, nil)
	}
	p, e := c.Submit(a.ctx, f, fields, w.unset, files)
	return a.output(p, e)
}
func (a *app) forms() *cobra.Command {
	g := &cobra.Command{Use: "forms", Short: "Discover and submit Drupal forms, including filters, replies and settings"}
	var full bool
	inspect := cmd("inspect PATH", "Inspect fields, options and submit buttons; tokens are redacted", 1, func(_ *cobra.Command, args []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, args[0], nil)
		forms := p.Forms
		if !full {
			forms = vle.FilterForms(forms)
		}
		return a.output(map[string]any{"url": p.URL, "forms": forms}, e)
	})
	inspect.Flags().BoolVar(&full, "full", false, "Include site-wide forms such as search-block-form")
	var id string
	w := writeFlags{}
	submit := cmd("submit PATH", "Prepare or execute a form with fresh CSRF tokens", 1, func(_ *cobra.Command, args []string) error { return a.write(args[0], id, w, nil) })
	submit.Flags().StringVar(&id, "form", "", "Form DOM ID; auto-selects when unambiguous")
	w.bind(submit)
	g.AddCommand(inspect, submit)
	return g
}
