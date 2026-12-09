# VLE CLI

English | [简体中文](README.zh-CN.md)

> Agent-friendly CLI and bundled Agent Skill for the [Chengdu University Stirling College VLE](https://vle.zycdu.net/).

[![Go](https://github.com/EnderWolf006/vle_cli/actions/workflows/ci.yml/badge.svg)](https://github.com/EnderWolf006/vle_cli/actions/workflows/ci.yml)
[![License: GPL-3.0-only](https://img.shields.io/badge/license-GPL--3.0--only-blue.svg)](LICENSE)

`vle` turns modules, timetables, assignments, feedback, quizzes, and courseware into structured JSON for AI agents (Claude Code, Codex, etc.), scripts, and terminals. Release archives bundle the [Agent Skill](skill/SKILL.md) alongside a single-file binary per platform — no Go installation required.

> Unofficial project; not affiliated with or endorsed by the university or the VLE operators.

## Features

- **Agent-friendly**: stdout returns `{"ok":true,"data":...}`; errors go to stderr with structured `code` and copy-pasteable `hint`, plus consistent exit codes. Use `vle schema --brief` to discover commands.
- **Human-friendly terminal login**: interactive `vle login -u USERNAME` in a TTY prints concise plain-text confirmation instead of raw JSON, while scripts, pipelines, and `--format json` always receive JSON.
- **Flexible authentication**: interactive password prompt, `--password-env`, `--password-stdin`, or browser Cookie import. Passwords are never saved.
- **Courseware reading**: stream and search DOCX, PPTX, PDF, and UTF-8 text/HTML with unit locators, match flags, and offset continuation.
- **Provenance-tracked downloads**: every downloaded file gets a `.vle.json` sidecar (URL, size, SHA-256) for citation and `--skip-existing` verification.
- **Safe writes by default**: assignment uploads/submissions, forms, quiz actions, and blog edits return a dry-run plan unless `--execute` is passed.

## Installation

### As an Agent Skill (Recommended)

1. Download `vle-<version>-<os>-<arch>.zip` from [Releases](https://github.com/EnderWolf006/vle_cli/releases) and verify with `SHA256SUMS`.
2. Place the extracted `vle/` folder into your agent's skills directory (for example, `~/.claude/skills/vle/`).
3. Ask your agent something like *"Check my upcoming VLE assignments"*. It will check session status and guide you through login if needed.

```text
vle/
├── SKILL.md              # Agent entry: locate binary -> login -> task table
├── references/           # Loaded on demand: reading.md, writing.md
├── scripts/vle           # vle.exe on Windows
├── LICENSE  THIRD_PARTY_NOTICES.md  SOURCE.txt
```

| OS | Architectures |
|---|---|
| Linux | `386`, `amd64`, `arm` (ARMv7), `arm64` |
| macOS (`darwin`) | `amd64` (Intel), `arm64` (Apple Silicon) |
| Windows | `386`, `amd64`, `arm64` |

If unzipping stripped the executable bit on Unix, run `chmod +x vle/scripts/vle`.

### Build from Source

Requires Go 1.26.10 or newer:

```sh
git clone https://github.com/EnderWolf006/vle_cli.git && cd vle_cli
make build && ./bin/vle --help     # or `make install` to install into $GOPATH/bin
```

Each release includes `vle-<version>-source.zip` with `vendor/` dependencies for offline builds via `go build -mod=vendor ./cmd/vle`.

## Quick Start

```sh
vle login -u USERNAME          # prompts for password in terminal (no echo)
vle whoami                     # check session status; exit code 3 = not logged in
vle dashboard                  # current modules, deadlines, and latest feedback
vle modules list --current 1
vle modules get MODULE_CODE --files
vle timetable list --start 2026-09-01 --end 2026-09-07
vle assignments list
vle feedback list
vle files read /system/files/resource/PATH.pdf --search "Assignment 1"
```

Always use module codes, IDs, and URLs returned by query commands rather than assembling paths by hand.

## Authentication

| Scenario | Command |
|---|---|
| Human in a terminal | `vle login -u USERNAME` (prompts for password; prints human-readable confirmation) |
| Agent or script (no TTY) | `vle login -u USERNAME --password-env VLE_PASSWORD` |
| Credential manager | `secret-cmd \| vle login -u USERNAME --password-stdin` |
| Browser Cookie export | `vle auth import --file cookie.txt` (`NAME=VALUE; NAME2=VALUE2`) |
| Log out | `vle logout` (add `--remote` to also log out on the server) |

> **In Claude Code**: the agent's shell has no TTY. Run `! /path/to/vle login -u USERNAME` directly in the input box, then let the agent continue.

- Passwords are used only for the login request; the CLI never saves passwords and never auto-reads `.env` or environment variables unless `--password-env VAR` is explicitly passed.
- Sessions store cookies only, defaulting to `<user-config-dir>/vle/session.json` (`XDG_CONFIG_HOME` takes precedence), with `0600` permissions on Unix and strict origin binding.
- Isolate multiple accounts with `--session /path/a.json`.

| Global Flag | Description |
|---|---|
| `--base-url URL` | VLE origin (default `https://vle.zycdu.net`) |
| `--session PATH` | Session file path |
| `--timeout DURATION` | HTTP timeout (default `45s`; increase to e.g. `15m` for large files) |
| `--format json\|text` | Output format (default `json`) |

## Command Reference

| Command | Purpose |
|---|---|
| `login` `whoami` `logout` `auth import/status` | Authentication and session management |
| `dashboard` `feed` `announcements` `search` | Overview, feed, announcements, and search |
| `modules list/get` `page get` | Modules and arbitrary pages |
| `timetable list/periods/staff/rooms/groups` | Chronologically sorted timetable & lookup tables |
| `assignments list/get/materials/upload/submit` | Deadlines, materials, and submissions |
| `feedback list/get` | Assessment feedback and provisional marks |
| `files list/read/download/download-all` | Course attachments |
| `quiz get/results/result/take/answer` | Quizzes and attempt history |
| `blog …` `discussions list/get` | Blogs and group discussions |
| `account get/edit/password` `charter` | Profile/settings and student charter |
| `forms inspect/submit` | Generic Drupal form discovery and submission |
| `schema [--brief] [COMMAND…]` | Machine-readable command and flag catalog |

List commands auto-paginate up to 100 pages by default. Use `--all=false` or `--max-pages N` to limit requests, and check `has_more` / `truncated`. Single-page commands omit site-wide navigation chrome by default (pass `--full` for the complete raw page).

## Output & Exit Codes

```json
{"ok":true,"data":{"authenticated":true,"user":{"name":"…","id":"…"}}}
```

```json
{"ok":false,"error":{"code":"auth","message":"not logged in …","hint":"Not logged in. Human with a terminal: `vle login -u USERNAME` …"}}
```

| Exit Code | Meaning |
|---|---|
| `0` | Success (for write commands without `--execute`, check `executed`) |
| `1` | General error (`network`, `http`, `parse`, etc.) |
| `2` | Invalid arguments or unknown command/flag |
| `3` | Not logged in or session expired |
| `4` | Permission denied |
| `5` | Upstream form validation failed |

## Write Operations

```sh
vle assignments upload ID ./work.zip            # dry-run plan only
vle assignments upload ID ./work.zip --execute  # upload file
vle assignments submit ID --execute             # finalize submission (upload != submit)
vle assignments get ID                          # read back to verify
```

The CLI manages CSRF tokens and upload drafts automatically. After network errors, read back state before retrying. Note that some upstream GET URLs (such as `/take` and `/user/logout`) mutate server state. See [skill/references/writing.md](skill/references/writing.md) for full details.

## Limitations

- Read workflows have been verified on a student account. Write workflows (assignment submission, quiz answering, blog edits, account changes) have not yet been exhaustively production-tested.
- `assignments list` only covers dashboard upcoming deadlines; module associations and `materials` are inferred.
- Document extraction excludes OCR/images, DOCX headers/footers/comments, and PPTX speaker notes/charts. Max file size for `files read` is 32 MiB.
- The CLI does not run JavaScript; CAPTCHAs and complex AJAX widgets are unsupported. External Canvas, email, and library portals are not proxied.

## Development

```sh
make check                                       # go vet + race tests
python3 .github/scripts/generate_notices.py --check
```

- Layout: `cmd/vle` (entrypoint), `internal/cli` (commands), `internal/vle` (HTTP, sessions, forms, HTML/document parsing), `skill/` (bundled Agent Skill).
- Tests use `httptest` and synthetic documents only — no live network calls.
- Keep `skill/` docs in sync whenever CLI behavior changes.
- Never commit `.env`, `.local/`, cookies, sessions, student data, or course files.

### Releasing

Pushing a `v*` tag triggers the **Release Agent Skill** workflow (or trigger it manually via `workflow_dispatch`). It produces 9 platform ZIPs, the vendored source ZIP, and `SHA256SUMS`.

```sh
git tag -a v0.4.1 -m "v0.4.1" && git push origin v0.4.1
python3 .github/scripts/package_skill.py --version v0.4.1 --goos linux --goarch amd64  # local single-platform build
```

## Security

Please report vulnerabilities privately via **Security -> Report a vulnerability** on GitHub. Never post passwords, cookies, sessions, or student data in issues or logs.

## License

[GPL-3.0-only](LICENSE). Third-party dependency notices are in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). The software license does not grant redistribution rights for course materials or upstream VLE content.
