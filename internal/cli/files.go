package cli

import (
	"os"

	"github.com/spf13/cobra"
	"github.com/zycdu/vle-cli/internal/vle"
)

func (a *app) files() *cobra.Command {
	g := &cobra.Command{Use: "files", Short: "List and download authenticated resources and submitted files"}
	p := pageFlags{all: true}
	var search string
	var extensions []string
	list := cmd("list MODULE_OR_PATH", "List files with source resources across all pages", 1, func(_ *cobra.Command, args []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		q, e := p.values(nil)
		if e != nil {
			return e
		}
		path, e := c.ResolveModule(a.ctx, args[0])
		if e != nil {
			return e
		}
		pages, e := c.Pages(a.ctx, path, q, p.all, p.limit)
		if e != nil {
			return e
		}
		ls := vle.FilterFiles(vle.CollectionFiles(pages), search, extensions)
		return a.output(map[string]any{"files": ls, "count": len(ls), "page_count": pages.Count, "has_more": pages.HasMore, "next": pages.Next, "truncated": pages.Truncated}, nil)
	})
	p.bind(list)
	list.Flags().StringVar(&search, "search", "", "Filter attachment names, URLs and source titles")
	list.Flags().StringSliceVar(&extensions, "ext", nil, "Filter extensions, e.g. docx,pptx,pdf")
	var output string
	var overwrite bool
	download := cmd("download URL", "Download a file atomically with SHA-256 checksum", 1, func(_ *cobra.Command, args []string) error {
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		v, e := c.Download(a.ctx, args[0], output, overwrite)
		if e == nil {
			e = vle.SaveDownloadMetadata(&v)
		}
		if e != nil && v.SHA256 != "" {
			return &vle.Error{Code: "download", Message: e.Error(), Data: v}
		}
		return a.output(v, e)
	})
	download.Flags().StringVarP(&output, "output", "o", "", "Destination file or existing directory")
	download.Flags().BoolVar(&overwrite, "overwrite", false, "Replace an existing destination file")
	var dir string
	batchOpts := vle.BatchDownloadOptions{}
	bp := pageFlags{all: true}
	batch := cmd("download-all MODULE_OR_PATH", "Download attachments with provenance and collision-safe names", 1, func(_ *cobra.Command, args []string) error {
		q, e := bp.values(nil)
		if e != nil {
			return e
		}
		c, e := a.getClient(true)
		if e != nil {
			return e
		}
		if e = os.MkdirAll(dir, 0700); e != nil {
			return e
		}
		path, e := c.ResolveModule(a.ctx, args[0])
		if e != nil {
			return e
		}
		pages, e := c.Pages(a.ctx, path, q, bp.all, bp.limit)
		if e != nil {
			return e
		}
		result := c.DownloadFiles(a.ctx, pages, dir, batchOpts)
		if e := a.save(); e != nil {
			return &vle.Error{Code: "session", Message: e.Error(), Data: result}
		}
		if len(result.Failures) > 0 {
			return &vle.Error{Code: "partial_download", Message: "some downloads failed; completed downloads and failures are in error.data", Data: result}
		}
		return a.emit(result)
	})
	batch.Flags().StringVarP(&dir, "dir", "d", "downloads", "Destination directory")
	bp.bind(batch)
	batch.Flags().BoolVar(&batchOpts.SkipExisting, "skip-existing", false, "Reuse files only when URL, size and SHA-256 match their provenance sidecars")
	batch.Flags().StringVar(&batchOpts.Search, "search", "", "Filter attachment names, URLs and source titles")
	batch.Flags().StringSliceVar(&batchOpts.Extensions, "ext", nil, "Filter extensions, e.g. docx,pptx,pdf")
	g.AddCommand(list, download, batch, a.fileRead())
	return g
}

func (a *app) fileRead() *cobra.Command {
	var local bool
	o := vle.ReadOptions{}
	c := cmd("read URL_OR_FILE", "Extract attachment text with paragraph/slide/page locators", 1, func(_ *cobra.Command, args []string) error {
		if e := o.Validate(); e != nil {
			return e
		}
		if local {
			v, e := vle.ReadLocalDocument(args[0], o)
			if e != nil {
				return e
			}
			return a.emit(v)
		}
		client, e := a.getClient(true)
		if e != nil {
			return e
		}
		v, e := client.ReadFile(a.ctx, args[0], o)
		return a.output(v, e)
	})
	c.Flags().BoolVar(&local, "local", false, "Read a local file without authentication")
	c.Flags().StringVar(&o.Search, "search", "", "Case-insensitive text search")
	c.Flags().IntVar(&o.Context, "context", 0, "Surrounding units for search matches (0..100)")
	c.Flags().IntVar(&o.From, "from", 1, "Starting paragraph, slide, page or line (one-based)")
	c.Flags().IntVar(&o.To, "to", 0, "Inclusive final unit (0 means end)")
	c.Flags().IntVar(&o.Offset, "offset", 0, "Starting character offset in --from unit; use next_offset to continue")
	c.Flags().IntVar(&o.MaxChars, "max-chars", 16000, "Maximum extracted characters in output; continuation is explicit")
	return c
}
