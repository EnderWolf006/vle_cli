package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/zycdu/vle-cli/internal/vle"
)

func (a *app) assignments() *cobra.Command {
	g := &cobra.Command{Use: "assignments", Short: "Upcoming deadlines and electronic submissions"}
	var module string
	list := cmd("list", "List upcoming submission links from the dashboard", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		d, e := c.Assignments(a.ctx, module)
		return a.output(d, e)
	})
	list.Flags().StringVar(&module, "module", "", "Filter by course code or URL (association inferred from titles)")
	var getModule string
	var number int
	var getFull bool
	get := cmd("get ID", "Read deadline, uploaded files and submission form", 1, func(_ *cobra.Command, args []string) error {
		if number < 1 {
			return usage("assignment must be positive")
		}
		path, e := idPath(args[0], "/sis/marksheet/", "/esubmit")
		if e != nil {
			return e
		}
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, path, nil)
		if e == nil && !getFull {
			p = vle.CompactPage(p)
		}
		if e == nil && getModule != "" {
			modulePath, e := c.ResolveModule(a.ctx, getModule)
			if e != nil {
				return e
			}
			pages, e := c.Pages(a.ctx, modulePath, nil, true, 100)
			if e != nil {
				return e
			}
			return a.output(map[string]any{"page": p, "materials": vle.AssignmentMaterials(pages, number)}, nil)
		}
		return a.output(p, e)
	})
	get.Flags().StringVar(&getModule, "module", "", "Include candidate course materials; association is inferred")
	get.Flags().IntVar(&number, "assignment", 1, "Assignment/assessment number for material selection")
	get.Flags().BoolVar(&getFull, "full", false, "Include site-wide navigation and search form")
	var execute bool
	var uploadDraft string
	upload := cmd("upload ID FILE", "Upload a file to the submission form; does not finalize submission", 2, func(_ *cobra.Command, args []string) error {
		path, e := idPath(args[0], "/sis/marksheet/", "/esubmit")
		if e != nil {
			return e
		}
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		draftPath := uploadDraft
		if draftPath == "" {
			draftPath = a.assignmentDraft(path)
		}
		var f vle.Form
		if _, err := os.Stat(draftPath); err == nil {
			f, e = c.LoadDraft(draftPath)
		} else if os.IsNotExist(err) {
			var p vle.Page
			p, e = c.Get(a.ctx, path, nil)
			if e == nil {
				f, e = p.Form("esubmit-submission-form")
			}
		} else {
			return err
		}
		if e != nil {
			return e
		}
		target, e := c.Resolve(path)
		if e != nil {
			return e
		}
		action, e := c.Resolve(f.Action)
		if e != nil {
			return e
		}
		if target.Path != action.Path {
			return usage("draft is for a different assignment")
		}
		fileField, button := "", ""
		for _, x := range f.Fields {
			if x.Type == "file" && fileField == "" {
				fileField = x.Name
			}
		}
		for _, x := range f.Fields {
			if x.Type == "submit" && strings.EqualFold(x.Value, "Upload") {
				button = x.Name
				break
			}
		}
		if fileField == "" || button == "" {
			return usage("no upload control available; inspect assignment form")
		}
		fields := url.Values{button: {"Upload"}}
		files := []vle.Upload{{Field: fileField, Path: args[1]}}
		plan, e := c.PlanForm(path, f, fields, nil, files)
		if e != nil {
			return e
		}
		if !execute {
			return a.output(map[string]any{"plan": plan, "draft_file": draftPath}, nil)
		}
		result, e := c.Submit(a.ctx, f, fields, nil, files)
		if e != nil {
			return e
		}
		rebuilt, e := result.Form("esubmit-submission-form")
		if e != nil {
			return e
		}
		if e = c.SaveDraft(draftPath, rebuilt); e != nil {
			return e
		}
		return a.output(map[string]any{"uploaded": true, "finalized": false, "draft_file": draftPath, "page": result}, nil)
	})
	upload.Flags().BoolVar(&execute, "execute", false, "Actually upload the file")
	upload.Flags().StringVar(&uploadDraft, "draft", "", "Private draft file for final submission (default: beside session)")
	var submitDraft string
	w := writeFlags{}
	submit := cmd("submit ID", "Finalize uploaded work using the current form", 1, func(_ *cobra.Command, args []string) error {
		path, e := idPath(args[0], "/sis/marksheet/", "/esubmit")
		if e != nil {
			return e
		}
		draftPath := submitDraft
		if draftPath == "" {
			draftPath = a.assignmentDraft(path)
		}
		if _, e := os.Stat(draftPath); os.IsNotExist(e) {
			return a.write(path, "esubmit-submission-form", w, url.Values{"op": {"Submit"}})
		}
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		f, e := c.LoadDraft(draftPath)
		if e != nil {
			return e
		}
		target, e := c.Resolve(path)
		if e != nil {
			return e
		}
		action, e := c.Resolve(f.Action)
		if e != nil {
			return e
		}
		if action.Path != target.Path {
			return usage("draft is for a different assignment")
		}
		fields, files, e := a.inputs(w)
		if e != nil {
			return e
		}
		if _, ok := fields["op"]; !ok {
			fields.Set("op", "Submit")
		}
		plan, e := c.PlanForm(path, f, fields, w.unset, files)
		if e != nil {
			return e
		}
		if !w.execute {
			return a.output(map[string]any{"plan": plan, "draft_file": draftPath}, nil)
		}
		result, e := c.Submit(a.ctx, f, fields, w.unset, files)
		if e != nil {
			return e
		}
		if e = os.Remove(draftPath); e != nil {
			return e
		}
		return a.output(result, nil)
	})
	w.bind(submit)
	submit.Flags().StringVar(&submitDraft, "draft", "", "Draft file created by assignments upload")
	g.AddCommand(list, get, upload, submit, a.assignmentMaterials())
	return g
}
func (a *app) quiz() *cobra.Command {
	g := &cobra.Command{Use: "quiz", Short: "Quiz details, attempt history, explicit start/resume and answer submission"}
	var getFull bool
	get := cmd("get ID", "Read quiz description and availability without starting it", 1, func(_ *cobra.Command, args []string) error {
		path, e := idPath(args[0], "/node/", "")
		if e != nil {
			return e
		}
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, path, nil)
		return a.outputPage(p, e, getFull)
	})
	get.Flags().BoolVar(&getFull, "full", false, "Include site-wide navigation and search form")
	p := pageFlags{all: true}
	var quizID string
	results := cmd("results", "Read personal attempt history or a specific quiz", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		var path string
		if quizID != "" {
			path, e = idPath(quizID, "/node/", "/quiz-results")
		} else {
			path, e = c.UserPath(a.ctx, "quiz-results")
		}
		if e != nil {
			return e
		}
		q, e := p.values(nil)
		if e != nil {
			return e
		}
		r, e := c.Pages(a.ctx, path, q, p.all, p.limit)
		return a.output(vle.EnrichQuizResults(vle.CompactRows(r)), e)
	})
	p.bind(results)
	results.Flags().StringVar(&quizID, "quiz", "", "Quiz ID")
	var attemptFull bool
	attempt := cmd("result PATH", "Read an attempt result URL from quiz results", 1, func(_ *cobra.Command, args []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, args[0], nil)
		return a.outputPage(p, e, attemptFull)
	})
	attempt.Flags().BoolVar(&attemptFull, "full", false, "Include site-wide navigation and search form")
	var execute bool
	take := cmd("take ID", "Start or resume an attempt (GET may change server state)", 1, func(_ *cobra.Command, args []string) error {
		path, e := idPath(args[0], "/node/", "/take")
		if e != nil {
			return e
		}
		if !execute {
			return a.emit(map[string]any{"action": "start_or_resume_quiz", "path": path, "executed": false})
		}
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		p, e := c.Get(a.ctx, path, nil)
		return a.output(p, e)
	})
	take.Flags().BoolVar(&execute, "execute", false, "Open the quiz attempt and return current question")
	w := writeFlags{}
	answer := cmd("answer PATH", "Submit fields to the current question URL, choosing an explicit button", 1, func(_ *cobra.Command, args []string) error {
		if w.button == "" {
			return usage("--button is required, e.g. --button 'op=Next'; inspect the current question form")
		}
		return a.write(args[0], "quiz-question-answering-form", w, nil)
	})
	w.bind(answer)
	g.AddCommand(get, results, attempt, take, answer)
	return g
}
func (a *app) blog() *cobra.Command {
	g := &cobra.Command{Use: "blog", Short: "Class and personal blogs; create, edit and delete entries"}
	g.AddCommand(a.simple("class", "Read the class blog directory", "/blog"))
	p := pageFlags{all: true}
	var full bool
	list := cmd("list", "Read your blog", 0, func(_ *cobra.Command, _ []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		path, e := c.UserPath(a.ctx, "blog")
		if e != nil {
			return e
		}
		return a.collectionView(c, path, p, nil, full, "", "", false)
	})
	p.bind(list)
	list.Flags().BoolVar(&full, "full", false, "Include complete source pages")
	g.AddCommand(list)
	for _, action := range []string{"create", "edit"} {
		action := action
		var title, body, bodyFile, format string
		w := writeFlags{}
		use := action
		n := 0
		if action == "edit" {
			use += " ID"
			n = 1
		}
		c := cmd(use, "Prepare or save a blog entry", n, func(c *cobra.Command, args []string) error {
			path := "/node/add/blog-entry"
			var e error
			if action == "edit" {
				path, e = idPath(args[0], "/node/", "/edit")
				if e != nil {
					return e
				}
			}
			bodySet := c.Flags().Changed("body")
			if bodySet && bodyFile != "" {
				return usage("use only one of --body and --body-file")
			}
			v := url.Values{"op": {"Save"}}
			if title != "" {
				v.Set("title", title)
			}
			if bodyFile != "" {
				b, e := os.ReadFile(bodyFile)
				if e != nil {
					return e
				}
				v.Set("body[und][0][value]", string(b))
				v.Set("body[und][0][format]", format)
			} else if bodySet {
				v.Set("body[und][0][value]", body)
				v.Set("body[und][0][format]", format)
			}
			if action == "create" && (title == "" || (!bodySet && bodyFile == "")) {
				return usage("create requires --title and either --body or --body-file")
			}
			return a.write(path, "blog-entry-node-form", w, v)
		})
		w.bind(c)
		c.Flags().StringVar(&title, "title", "", "Entry title")
		c.Flags().StringVar(&body, "body", "", "Inline UTF-8 body text (mutually exclusive with --body-file)")
		c.Flags().StringVar(&bodyFile, "body-file", "", "UTF-8 body file")
		c.Flags().StringVar(&format, "text-format", "plain_text", "plain_text or formatted_text")
		g.AddCommand(c)
	}
	w := writeFlags{}
	del := cmd("delete ID", "Inspect or execute the blog deletion confirmation form", 1, func(_ *cobra.Command, args []string) error {
		path, e := idPath(args[0], "/node/", "/delete")
		if e != nil {
			return e
		}
		return a.write(path, "", w, url.Values{"op": {"Delete"}})
	})
	w.bind(del)
	g.AddCommand(del)
	return g
}

func (a *app) assignmentDraft(path string) string {
	u, _ := url.Parse(path)
	key := a.base + u.Path
	sum := sha256.Sum256([]byte(key))
	return a.session + ".assignment-" + hex.EncodeToString(sum[:8]) + ".json"
}
