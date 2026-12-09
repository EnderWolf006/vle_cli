package vle

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/ledongthuc/pdf"
)

type TextUnit struct {
	Number  int    `json:"number"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Offset  int    `json:"offset,omitempty"`
	Matched bool   `json:"matched,omitempty"`
}
type Document struct {
	Source       string     `json:"source"`
	URL          string     `json:"url,omitempty"`
	Name         string     `json:"name"`
	Format       string     `json:"format"`
	Bytes        int        `json:"bytes"`
	SHA256       string     `json:"sha256"`
	TotalUnits   int        `json:"total_units"`
	MatchedUnits int        `json:"matched_units"`
	Units        []TextUnit `json:"units"`
	HasMore      bool       `json:"has_more"`
	Truncated    bool       `json:"truncated"`
	NextUnit     int        `json:"next_unit,omitempty"`
	NextOffset   int        `json:"next_offset,omitempty"`
	Warnings     []string   `json:"warnings,omitempty"`
}
type ReadOptions struct {
	From, To, Offset, MaxChars, Context int
	Search                              string
}

func (o ReadOptions) Validate() error {
	if o.From < 1 || o.To < 0 || (o.To != 0 && o.To < o.From) || o.Offset < 0 || o.MaxChars < 1 || o.Context < 0 || o.Context > 100 {
		return fail("usage", "require from >= 1, to >= from (or 0), offset >= 0, max-chars > 0, context in 0..100")
	}
	return nil
}

func ReadLocalDocument(file string, opts ReadOptions) (Document, error) {
	if e := opts.Validate(); e != nil {
		return Document{}, e
	}
	file, e := filepath.Abs(file)
	if e != nil {
		return Document{}, e
	}
	f, e := os.Open(file)
	if e != nil {
		return Document{}, e
	}
	defer f.Close()
	b, e := readLimited(f)
	if e != nil {
		return Document{}, e
	}
	return ReadDocument(b, filepath.Base(file), file, "", opts)
}

func (c *Client) ReadFile(ctx context.Context, file string, opts ReadOptions) (Document, error) {
	if e := opts.Validate(); e != nil {
		return Document{}, e
	}
	r, e := c.request(ctx, "GET", file, nil, "")
	if e != nil {
		return Document{}, e
	}
	defer r.Body.Close()
	if e := responseError(r); e != nil {
		return Document{}, e
	}
	b, e := readLimited(r.Body)
	if e != nil {
		return Document{}, e
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "text/html") {
		d, e := goquery.NewDocumentFromReader(bytes.NewReader(b))
		if e != nil {
			return Document{}, e
		}
		if d.Find("form#user-login").Length() > 0 {
			return Document{}, fail("auth", "session missing or expired")
		}
		disposition, _, _ := mime.ParseMediaType(r.Header.Get("Content-Disposition"))
		if disposition != "attachment" && !strings.HasSuffix(strings.ToLower(r.Request.URL.Path), ".html") {
			return Document{}, fail("download", "server returned an HTML page; use page get for resources")
		}
	}
	return ReadDocument(b, attachmentName(r), file, r.Request.URL.String(), opts)
}

// ReadDocument extracts text only. It never executes macros or follows embedded relationships externally.
func ReadDocument(b []byte, name, source, finalURL string, opts ReadOptions) (out Document, err error) {
	if e := opts.Validate(); e != nil {
		return out, e
	}
	if len(b) > maxPageBytes {
		return out, fail("response_size", "file read supports at most 32 MiB; use files download")
	}
	defer func() {
		if recover() != nil {
			out = Document{}
			err = fail("parse", "malformed document")
		}
	}()
	h := sha256.Sum256(b)
	out = Document{Source: source, URL: finalURL, Name: name, Bytes: len(b), SHA256: hex.EncodeToString(h[:]), Units: []TextUnit{}}
	ext := strings.ToLower(path.Ext(name))
	var units []TextUnit
	switch ext {
	case ".docx", ".pptx":
		out.Format = strings.TrimPrefix(ext, ".")
		units, err = officeText(b, ext)
		if ext == ".docx" {
			out.Warnings = []string{"Main document paragraphs and table cells only; headers, footers, comments and images are excluded."}
		} else {
			out.Warnings = []string{"Slide text in presentation order; speaker notes, charts and images are excluded."}
		}
	case ".pdf":
		out.Format = "pdf"
		units, err = pdfText(b)
		out.Warnings = []string{"PDF text order and table layout may differ from the page; images require OCR, which is not performed."}
	case ".txt", ".csv", ".tsv", ".md", ".json", ".xml", ".yaml", ".yml", ".log":
		out.Format = "text"
		if !utf8.Valid(b) || bytes.Contains(b, []byte{0}) {
			return out, fail("encoding", "text file must be UTF-8")
		}
		for i, s := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
			units = append(units, TextUnit{Number: i + 1, Kind: "line", Text: s})
		}
	case ".html", ".htm":
		out.Format = "html"
		d, e := goquery.NewDocumentFromReader(bytes.NewReader(b))
		if e != nil {
			return out, e
		}
		d.Find("script,style,noscript").Remove()
		for i, s := range strings.Split(readable(d.Selection), "\n") {
			units = append(units, TextUnit{Number: i + 1, Kind: "line", Text: s})
		}
	default:
		return out, fail("unsupported_format", "supported: DOCX, PPTX, PDF, UTF-8 text/CSV/JSON/XML/Markdown and HTML; download other formats")
	}
	if err != nil {
		if Code(err) == "internal" {
			return Document{}, fail("parse", "extract document: "+err.Error())
		}
		return Document{}, fmt.Errorf("extract document: %w", err)
	}
	out.TotalUnits = len(units)
	if len(units) > 0 && opts.From > len(units) {
		return Document{}, fail("usage", "from exceeds the document's unit count")
	}
	hasText := false
	for _, u := range units {
		if strings.TrimSpace(u.Text) != "" {
			hasText = true
			break
		}
	}
	if !hasText {
		out.Warnings = append(out.Warnings, "No extractable text found; the document may be image-only or require OCR.")
	}
	selected := map[int]bool{}
	matched := map[int]bool{}
	for i, u := range units {
		if strings.TrimSpace(u.Text) == "" {
			continue
		}
		if opts.Search == "" || strings.Contains(strings.ToLower(clean(u.Text)), strings.ToLower(clean(opts.Search))) {
			out.MatchedUnits++
			if opts.Search != "" {
				matched[i] = true
			}
			for j := max(0, i-opts.Context); j <= min(len(units)-1, i+opts.Context); j++ {
				selected[j] = true
			}
		}
	}
	budget := opts.MaxChars
	for i, u := range units {
		if !selected[i] || u.Number < opts.From || (opts.To > 0 && u.Number > opts.To) {
			continue
		}
		r := []rune(u.Text)
		offset := 0
		if u.Number == opts.From {
			offset = opts.Offset
		}
		if offset > len(r) {
			return Document{}, fail("usage", "offset exceeds the starting unit's character count")
		}
		if budget == 0 {
			out.HasMore, out.Truncated, out.NextUnit = true, true, u.Number
			break
		}
		u.Offset = offset
		u.Matched = matched[i]
		end := min(len(r), offset+budget)
		u.Text = string(r[offset:end])
		budget -= end - offset
		out.Units = append(out.Units, u)
		if end < len(r) {
			out.HasMore, out.Truncated, out.NextUnit, out.NextOffset = true, true, u.Number, end
			break
		}
	}
	return out, nil
}

type officeArchive struct {
	files     map[string]*zip.File
	remaining int64
}

func (a *officeArchive) read(name string) ([]byte, error) {
	f := a.files[name]
	if f == nil {
		return nil, fail("parse", "missing Office part: "+name)
	}
	if f.UncompressedSize64 > uint64(a.remaining) {
		return nil, fail("response_size", "Office document exceeds 96 MiB extraction limit")
	}
	r, e := f.Open()
	if e != nil {
		return nil, e
	}
	defer r.Close()
	b, e := io.ReadAll(io.LimitReader(r, a.remaining+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) > a.remaining {
		return nil, fail("response_size", "Office document exceeds extraction limit")
	}
	a.remaining -= int64(len(b))
	return b, nil
}
func officeText(b []byte, ext string) ([]TextUnit, error) {
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return nil, fail("parse", "invalid Office ZIP archive")
	}
	a := officeArchive{files: map[string]*zip.File{}, remaining: 96 << 20}
	if len(z.File) > 10000 {
		return nil, fail("response_size", "too many Office archive parts")
	}
	for _, f := range z.File {
		if a.files[f.Name] != nil {
			return nil, fail("parse", "duplicate Office archive part")
		}
		a.files[f.Name] = f
	}
	if ext == ".docx" {
		x, e := a.read("word/document.xml")
		if e != nil {
			return nil, e
		}
		paragraphs, e := xmlParagraphs(x)
		if e != nil {
			return nil, e
		}
		out := []TextUnit{}
		for i, p := range paragraphs {
			out = append(out, TextUnit{Number: i + 1, Kind: "paragraph", Text: p})
		}
		return out, nil
	}
	x, e := a.read("ppt/presentation.xml")
	if e != nil {
		return nil, e
	}
	var presentation struct {
		Slides []struct {
			ID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sldIdLst>sldId"`
	}
	if e = xml.Unmarshal(x, &presentation); e != nil {
		return nil, e
	}
	x, e = a.read("ppt/_rels/presentation.xml.rels")
	if e != nil {
		return nil, e
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
			Type   string `xml:"Type,attr"`
		} `xml:"Relationship"`
	}
	if e = xml.Unmarshal(x, &rels); e != nil {
		return nil, e
	}
	targets := map[string]string{}
	for _, r := range rels.Items {
		if r.Mode != "External" && strings.HasSuffix(r.Type, "/slide") {
			targets[r.ID] = r.Target
		}
	}
	out := []TextUnit{}
	for i, s := range presentation.Slides {
		target := targets[s.ID]
		if target == "" {
			return nil, fail("parse", "missing slide relationship")
		}
		part := path.Join("ppt", target)
		if strings.HasPrefix(target, "/") {
			part = strings.TrimPrefix(path.Clean(target), "/")
		}
		if !strings.HasPrefix(part, "ppt/slides/") {
			return nil, fail("parse", "invalid slide relationship target")
		}
		x, e := a.read(part)
		if e != nil {
			return nil, e
		}
		paragraphs, e := xmlParagraphs(x)
		if e != nil {
			return nil, e
		}
		out = append(out, TextUnit{Number: i + 1, Kind: "slide", Text: strings.TrimSpace(strings.Join(paragraphs, "\n"))})
	}
	return out, nil
}

func xmlParagraphs(b []byte) ([]string, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	out := []string{}
	var text strings.Builder
	depth, paragraphDepth, deleted := 0, 0, 0
	for {
		t, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		switch t := t.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "del" {
				deleted++
			}
			if t.Name.Local == "p" && paragraphDepth == 0 {
				paragraphDepth = depth
				text.Reset()
			}
			if paragraphDepth == 0 || deleted > 0 {
				continue
			}
			switch t.Name.Local {
			case "t":
				var value string
				if e := d.DecodeElement(&value, &t); e != nil {
					return nil, e
				}
				depth--
				text.WriteString(value)
			case "tab":
				text.WriteString("\t")
			case "br", "cr":
				text.WriteString("\n")
			}
		case xml.EndElement:
			if t.Name.Local == "del" {
				deleted--
			}
			if depth == paragraphDepth && t.Name.Local == "p" {
				if len(out) >= 100000 {
					return nil, fail("response_size", "document exceeds 100000 paragraphs")
				}
				out = append(out, strings.TrimSpace(text.String()))
				paragraphDepth = 0
			}
			depth--
		}
	}
	return out, nil
}

func pdfText(b []byte) ([]TextUnit, error) {
	r, e := pdf.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return nil, e
	}
	if r.NumPage() > 2000 {
		return nil, fail("response_size", "PDF exceeds 2000 pages")
	}
	out := []TextUnit{}
	total := 0
	for n := 1; n <= r.NumPage(); n++ {
		t, e := r.Page(n).GetPlainText(nil)
		if e != nil {
			return nil, e
		}
		total += len(t)
		if total > 8<<20 {
			return nil, fail("response_size", "PDF extracted text exceeds 8 MiB")
		}
		out = append(out, TextUnit{Number: n, Kind: "page", Text: normalizePDFText(t)})
	}
	return out, nil
}

// normalizePDFText collapses single-run fragment newlines produced by the PDF
// extractor while preserving paragraph breaks (two or more blank lines).
func normalizePDFText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	var paragraphs []string
	var cur []string
	blankRun := 0
	flush := func() {
		if len(cur) > 0 {
			paragraphs = append(paragraphs, clean(strings.Join(cur, " ")))
			cur = cur[:0]
		}
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			blankRun++
			if blankRun >= 2 {
				flush()
			}
			continue
		}
		blankRun = 0
		cur = append(cur, trimmed)
	}
	flush()
	return strings.Join(paragraphs, "\n\n")
}
