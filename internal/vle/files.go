package vle

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type Download struct {
	URL          string `json:"url"`
	Path         string `json:"path"`
	Bytes        int64  `json:"bytes"`
	SHA256       string `json:"sha256"`
	RequestedURL string `json:"requested_url"`
	OriginalName string `json:"original_name"`
	ContentType  string `json:"content_type,omitempty"`
	DownloadedAt string `json:"downloaded_at"`
	SourceURL    string `json:"source_url,omitempty"`
	SourceTitle  string `json:"source_title,omitempty"`
	Title        string `json:"title"`
	ModuleURL    string `json:"module_url,omitempty"`
	Manifest     string `json:"manifest,omitempty"`
	Skipped      bool   `json:"skipped,omitempty"`
}

func attachmentName(r *http.Response) string {
	name := filepath.Base(r.Request.URL.Path)
	if _, params, e := mime.ParseMediaType(r.Header.Get("Content-Disposition")); e == nil && params["filename"] != "" {
		name = filepath.Base(params["filename"])
	}
	if decoded, e := url.PathUnescape(name); e == nil {
		name = filepath.Base(decoded)
	}
	name = strings.ReplaceAll(name, "\\", "_")
	if name == "" || name == "." || name == "/" || name == ".." {
		name = "download"
	}
	return name
}

func (c *Client) Download(ctx context.Context, path, output string, overwrite bool) (Download, error) {
	r, e := c.request(ctx, "GET", path, nil, "")
	if e != nil {
		return Download{}, e
	}
	defer r.Body.Close()
	if e = responseError(r); e != nil {
		return Download{}, e
	}
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") {
		b, e := readLimited(r.Body)
		if e != nil {
			return Download{}, e
		}
		d, e := goquery.NewDocumentFromReader(bytes.NewReader(b))
		if e != nil {
			return Download{}, e
		}
		if d.Find("form#user-login").Length() > 0 {
			return Download{}, fail("auth", "session missing or expired")
		}
		disposition, _, _ := mime.ParseMediaType(r.Header.Get("Content-Disposition"))
		if disposition != "attachment" && !strings.HasSuffix(strings.ToLower(r.Request.URL.Path), ".html") {
			return Download{}, fail("download", "server returned an HTML page instead of a file")
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
	}
	name := attachmentName(r)
	if output == "" {
		output = name
	}
	if st, e := os.Stat(output); e == nil && st.IsDir() {
		output = filepath.Join(output, name)
	}
	output, e = filepath.Abs(output)
	if e != nil {
		return Download{}, e
	}
	u, _ := c.Resolve(path)
	result := Download{URL: r.Request.URL.String(), RequestedURL: u.String(), Path: output, OriginalName: name, Title: name, ContentType: r.Header.Get("Content-Type"), DownloadedAt: time.Now().UTC().Format(time.RFC3339)}
	if !overwrite {
		if _, e = os.Lstat(output); e == nil {
			return result, fail("exists", "output exists; use --overwrite")
		} else if !os.IsNotExist(e) {
			return result, e
		}
	}
	f, e := os.CreateTemp(filepath.Dir(output), ".vle-download-*")
	if e != nil {
		return Download{}, e
	}
	defer os.Remove(f.Name())
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, hash), r.Body)
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return Download{}, e
	}
	if overwrite {
		e = os.Rename(f.Name(), output)
	} else {
		e = os.Link(f.Name(), output)
	}
	if e != nil {
		return Download{}, e
	}
	result.Bytes, result.SHA256 = n, hex.EncodeToString(hash.Sum(nil))
	return result, nil
}

func SaveDownloadMetadata(v *Download) error {
	v.Manifest = v.Path + ".vle.json"
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(v.Path), ".vle-manifest-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), v.Manifest)
}

func verifiedDownload(candidate Download) (Download, bool) {
	b, e := os.ReadFile(candidate.Path + ".vle.json")
	if e != nil {
		return Download{}, false
	}
	var old Download
	if json.Unmarshal(b, &old) != nil || old.RequestedURL != candidate.RequestedURL || old.Path != candidate.Path || old.SHA256 == "" {
		return Download{}, false
	}
	st, e := os.Lstat(candidate.Path)
	if e != nil || !st.Mode().IsRegular() || st.Size() != old.Bytes {
		return Download{}, false
	}
	f, e := os.Open(candidate.Path)
	if e != nil {
		return Download{}, false
	}
	defer f.Close()
	h := sha256.New()
	if _, e := io.Copy(h, f); e != nil || hex.EncodeToString(h.Sum(nil)) != old.SHA256 {
		return Download{}, false
	}
	old.Skipped = true
	return old, true
}

type DownloadFailure struct {
	URL     string `json:"url"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Path    string `json:"path,omitempty"`
}
type DownloadBatch struct {
	Downloads []Download        `json:"downloads"`
	Failures  []DownloadFailure `json:"failures"`
	HasMore   bool              `json:"has_more"`
	Next      string            `json:"next,omitempty"`
	Truncated bool              `json:"truncated"`
}

type BatchDownloadOptions struct {
	SkipExisting bool
	Search       string
	Extensions   []string
}

func (c *Client) DownloadFiles(ctx context.Context, pages Collection, dir string, opts BatchDownloadOptions) DownloadBatch {
	out := DownloadBatch{Downloads: []Download{}, Failures: []DownloadFailure{}, HasMore: pages.HasMore, Next: pages.Next, Truncated: pages.Truncated}
	for _, link := range FilterFiles(CollectionFiles(pages), opts.Search, opts.Extensions) {
		v, e := c.Download(ctx, link.URL, dir, false)
		if Code(e) == "exists" {
			if old, valid := verifiedDownload(v); valid && opts.SkipExisting {
				v, e = old, nil
			} else {
				h := sha256.Sum256([]byte(link.URL))
				ext := filepath.Ext(v.Path)
				dest := strings.TrimSuffix(v.Path, ext) + "_" + hex.EncodeToString(h[:6]) + ext
				v, e = c.Download(ctx, link.URL, dest, false)
				if Code(e) == "exists" && opts.SkipExisting {
					if old, valid := verifiedDownload(v); valid {
						v, e = old, nil
					}
				}
			}
		}
		if e == nil && !v.Skipped {
			v.SourceURL, v.SourceTitle = link.SourceURL, link.SourceTitle
			v.Title = link.Text
			if len(pages.Pages) > 0 {
				u, e := url.Parse(pages.Pages[0].URL)
				if e == nil && moduleRE.MatchString(u.Path) {
					u.RawQuery = ""
					v.ModuleURL = u.String()
				}
			}
			e = SaveDownloadMetadata(&v)
		}
		if e != nil {
			out.Failures = append(out.Failures, DownloadFailure{URL: link.URL, Code: Code(e), Message: e.Error(), Path: v.Path})
			continue
		}
		out.Downloads = append(out.Downloads, v)
	}
	return out
}
