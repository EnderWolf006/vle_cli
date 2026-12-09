# Reading, Pagination, Files & Citations

Applies to read-only tasks. All commands require an active session (`vle whoami` exits 0), except `files read --local`.

## Discovering Targets

```sh
vle dashboard
vle modules list --current 1                  # rows with upstream column names
vle modules get MODULE_CODE --search assignment --files
vle assignments list --module MODULE_CODE
vle assignments get ASSIGNMENT_ID
vle assignments materials MODULE_CODE --assignment 1
vle feedback list
vle feedback get FEEDBACK_ID
vle quiz get QUIZ_ID
vle quiz results --quiz QUIZ_ID
vle timetable list --start YYYY-MM-DD --end YYYY-MM-DD
vle timetable periods|staff|rooms|groups      # timetable filter dictionaries
vle announcements | vle feed | vle search QUERY
vle blog class | vle blog list | vle discussions list | vle discussions get ID
vle account get                               # full profile
vle page get /resource/PATH                   # any accessible page
```

- If a module code matches multiple academic years, use the exact module URL from `modules list`.
- Never guess another user's ID or resource ID; an empty filtered result does not mean the module has no other materials.
- Response shape quick reference:
  - `rows`: `modules list`, `feedback list`, `quiz results` (`quiz results` also populates `Quiz ID` so you can call `vle quiz get <ID>` directly).
  - `items`: `modules get`, `timetable list` (sorted chronologically by `start`), `assignments list`, `search`, `feed`.
  - `files`: `files list`.
  - `pages`: `blog` / `discussions` when no summarized items exist, or any list command with `--full`.
- Single-page commands (`page get`, `feedback get`, `quiz get`, `quiz result`, `assignments get`, `discussions get`, `account get/edit/password`) omit the site-wide `navigation` sidebar and `search-block-form` by default; pass `--full` when you need the complete raw page (`timetable list --full` returns the upstream ID-keyed map).
- Prefer `--format text` when reading single-page content or documents: it avoids duplicate titles, appends a `Files:` list, and uses far fewer tokens.
- `assignments list` only covers dashboard upcoming deadlines; when empty, use `modules get MODULE_CODE --search assignment --files` and `assignments materials MODULE_CODE`. Check `association` and `evidence`, and confirm against the actual document text.
- `announcements` reads `/announcements`; recent college-wide notices are often posted in the `Stirling College Announcements` module.
- Shared handbooks may describe multiple assessments; verify the exact section and assignment number.
- Keep unstated timezones as unknown; preserve `provisional` qualifiers on marks.

## Pagination

Most list commands follow pagination automatically up to 100 pages; `page get` reads only one page by default.

| Flag | Purpose |
|---|---|
| `--max-pages N` | Cap the number of pages fetched |
| `--all=false` | Read only a single page |
| `--page N` | Zero-based starting page |

Always inspect `has_more`, `next`, and `truncated`; never describe a truncated listing as complete.

## Reading Files

`files read` supports DOCX (paragraphs), PPTX (slides), PDF (pages), and UTF-8 text/HTML (lines).

```sh
vle files list MODULE_CODE --ext docx,pptx,pdf --search assignment
vle files read /system/files/resource/PATH.docx --search 'Assignment 1' --context 3
vle files read /system/files/resource/PATH.pdf --from 1 --to 2 --max-chars 8000
vle files read ./handbook.docx --local --from 1 --to 10 --format text
```

- `--from` and `--to` are 1-based and inclusive. Search is case-insensitive; `--context N` includes neighboring units. Matched units are flagged `matched: true` (shown as `match` in `--format text`) to distinguish them from context-only units.
- Default output cap is 16,000 characters. When `has_more` is true, pass `next_unit` and `next_offset` as `--from` and `--offset` on the next call while **keeping** the original `--search`, `--context`, and `--to`.
- `total_units` is the document's total unit count and `matched_units` is the search match count; neither is the number of units already read.
- Limits: 32 MiB file size, 96 MiB decompressed Office XML. For larger files, download and inspect with external tools.
- Not extracted: OCR/images, DOCX headers/footers/comments, PPTX speaker notes/charts; PDF reading order and tables may shift. Missing text does not prove the information is absent.

## Downloading

```sh
vle files download /system/files/resource/PATH.pdf -o ./materials/lecture.pdf
vle files download-all MODULE_CODE --dir ./materials --ext docx,pptx,pdf --skip-existing
```

- Each download writes a sidecar `.vle.json` provenance record (URL, size, SHA-256, timestamp). Keep it for citations and `--skip-existing`.
- Existing files are not overwritten by default; pass `--overwrite` for single-file replacement. `--skip-existing` skips only when URL, size, and SHA-256 all match.
- For large downloads, increase the global timeout, e.g. `--timeout 15m`.
- Batch downloads may partially succeed on non-zero exit: check `error.data.downloads` and `error.data.failures` and retry only the failed items.
- Keep attachment URLs verbatim as returned by the server; do not decode and re-encode them (submitted-work URLs can be double-encoded).

## Citations

When citing findings, include the source URL and page/slide/paragraph locators, and clearly distinguish source records, inferences, and extraction limits.
