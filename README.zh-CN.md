# VLE CLI

[English](README.md) | 简体中文

> 为 AI Agent 设计的 [Chengdu University Stirling College VLE](https://vle.zycdu.net/) 命令行客户端以及配套 Agent Skill。

[![Go](https://github.com/EnderWolf006/vle_cli/actions/workflows/ci.yml/badge.svg)](https://github.com/EnderWolf006/vle_cli/actions/workflows/ci.yml)
[![License: GPL-3.0-only](https://img.shields.io/badge/license-GPL--3.0--only-blue.svg)](LICENSE)

`vle` 把课程、课表、作业、反馈、测验和课件变成结构化 JSON，可以直接给 Claude Code、Codex 等 Agent 使用，也适合脚本和终端。发行包自带 [Agent Skill](skill/SKILL.md) 和各平台的单文件二进制，不需要安装 Go。

> 非官方项目，与学校及源站运营方没有隶属或背书关系。

## 特性

- **Agent 友好**：stdout 统一输出 `{"ok":true,"data":...}`；错误写到 stderr，带 `code` 和可直接执行的 `hint`，退出码有固定含义。用 `vle schema --brief` 可以快速了解全部命令。
- **终端登录友好**：在交互式终端中运行 `vle login -u 用户名` 时，默认输出简洁易读的纯文本确认信息；脚本、管道以及显式 `--format json` 始终保持 JSON 输出。
- **登录方式多**：可以在终端输入密码，也可以用 `--password-env` / `--password-stdin` 非交互登录，或导入浏览器 Cookie。CLI 不保存密码。
- **读课件**：直接读取 DOCX、PPTX、PDF 和文本，支持搜索、命中标记、定位和分段续读。
- **可追溯的下载**：每个文件旁附带 `.vle.json` 来源记录（URL、SHA-256），批量下载可以跳过已校验的文件。
- **写操作默认安全**：作业提交、表单、测验、博客默认只输出计划，加 `--execute` 才真正提交。

## 安装

### 作为 Agent Skill（推荐）

1. 从 [Releases](https://github.com/EnderWolf006/vle_cli/releases) 下载对应平台的 `vle-<版本>-<os>-<arch>.zip`，并用 `SHA256SUMS` 校验。
2. 把解压出的 `vle/` 整个文件夹放进 Agent 的技能目录，例如 `~/.claude/skills/vle/`。
3. 对 Agent 说“看看我 VLE 上这周的作业”即可。Agent 会先检查登录状态，需要登录时会给出具体步骤。

```text
vle/
├── SKILL.md              # Agent 入口：定位二进制 → 登录 → 任务速查
├── references/           # 按需加载：reading.md、writing.md
├── scripts/vle           # Windows 为 vle.exe
├── LICENSE  THIRD_PARTY_NOTICES.md  SOURCE.txt
```

| 系统 | 架构 |
|---|---|
| Linux | `386` `amd64` `arm`（ARMv7） `arm64` |
| macOS（`darwin`） | `amd64`（Intel） `arm64`（Apple Silicon） |
| Windows | `386` `amd64` `arm64` |

如果解压后丢失了可执行权限，运行 `chmod +x vle/scripts/vle`。

### 从源码构建

需要 Go 1.26.10 或更新版本：

```sh
git clone https://github.com/EnderWolf006/vle_cli.git && cd vle_cli
make build && ./bin/vle --help     # 或 make install 安装到 $GOPATH/bin
```

Release 中的 `vle-<版本>-source.zip` 自带 `vendor/` 依赖，可以用 `go build -mod=vendor ./cmd/vle` 离线构建。

## 快速开始

```sh
vle login -u 用户名        # 在终端输入密码（不回显）
vle whoami                 # 检查登录状态；退出码 3 表示未登录
vle dashboard              # 当前课程、截止日期、最新反馈
vle modules list --current 1
vle modules get MODULE_CODE --files
vle timetable list --start 2026-09-01 --end 2026-09-07
vle assignments list
vle feedback list
vle files read /system/files/resource/PATH.pdf --search "Assignment 1"
```

课程代码、ID 和 URL 都从查询结果中取，不需要手动拼接。

## 登录

| 场景 | 命令 |
|---|---|
| 人在终端操作 | `vle login -u 用户名`（提示输入密码，终端下输出易读文本确认） |
| Agent 或脚本，没有终端 | `vle login -u 用户名 --password-env VLE_PASSWORD` |
| 已有凭据管理工具 | `secret-cmd \| vle login -u 用户名 --password-stdin` |
| 从浏览器导出 Cookie | `vle auth import --file cookie.txt`（格式 `NAME=VALUE; NAME2=VALUE2`） |
| 退出 | `vle logout`，加 `--remote` 同时退出源站 |

> **在 Claude Code 中**：Agent 的 shell 没有终端。最简单的做法是你自己在输入框运行 `! /path/to/vle login -u 用户名`，然后让 Agent 继续。

- 密码只用于本次登录，CLI 不会保存，也不会自动读取 `.env` 或环境变量；只有显式传入 `--password-env 变量名` 时才会读取。
- 会话只保存 Cookie，默认路径是 `<系统配置目录>/vle/session.json`（设置了 `XDG_CONFIG_HOME` 时优先使用该目录），Unix 下文件权限为 `0600`，并且绑定站点 origin。
- 多账号可以用 `--session /path/a.json` 隔离。

| 全局参数 | 说明 |
|---|---|
| `--base-url URL` | VLE origin，默认 `https://vle.zycdu.net` |
| `--session PATH` | 会话文件 |
| `--timeout DURATION` | 请求超时，默认 `45s`，下载大文件时可设为 `15m` |
| `--format json\|text` | 输出格式，默认 `json` |

## 命令一览

| 命令 | 用途 |
|---|---|
| `login` `whoami` `logout` `auth import/status` | 登录与会话 |
| `dashboard` `feed` `announcements` `search` | 总览、动态、公告、搜索 |
| `modules list/get` `page get` | 课程与任意页面 |
| `timetable list/periods/staff/rooms/groups` | 按时间排序的课表与字典 |
| `assignments list/get/materials/upload/submit` | 作业与提交 |
| `feedback list/get` | 反馈与暂定成绩 |
| `files list/read/download/download-all` | 附件 |
| `quiz get/results/result/take/answer` | 测验 |
| `blog …` `discussions list/get` | 博客与讨论 |
| `account get/edit/password` `charter` | 账号与学生宪章 |
| `forms inspect/submit` | 通用表单 |
| `schema [--brief] [COMMAND…]` | 机器可读的命令目录 |

列表默认自动翻页，最多 100 页。可以用 `--all=false` 或 `--max-pages N` 限制，并检查返回中的 `has_more`、`truncated`。单页命令默认省略全站侧边栏导航和搜索表单（需要时加 `--full`）。

## 输出与错误

```json
{"ok":true,"data":{"authenticated":true,"user":{"name":"…","id":"…"}}}
```

```json
{"ok":false,"error":{"code":"auth","message":"not logged in …","hint":"Not logged in. Human with a terminal: `vle login -u USERNAME` …"}}
```

| 退出码 | 含义 |
|---|---|
| `0` | 成功；写命令可能只输出了计划，需检查 `executed` |
| `1` | 其他错误（`network`、`http`、`parse` 等） |
| `2` | 参数错误或未知命令 |
| `3` | 未登录或会话过期 |
| `4` | 无权限 |
| `5` | 源站表单校验失败 |

## 写操作

```sh
vle assignments upload ID ./work.zip            # 只输出计划
vle assignments upload ID ./work.zip --execute  # 上传
vle assignments submit ID --execute             # 最终提交（上传不等于提交）
vle assignments get ID                          # 读回确认
```

CLI 自动处理 CSRF token 和上传草稿。网络失败后先读回状态，避免重复提交。注意：源站的部分 GET 链接（如 `/take`、`/user/logout`）本身就会改变状态。完整约定见 [skill/references/writing.md](skill/references/writing.md)。

## 限制

- 读取功能已在学生账号上验证。作业提交、测验答题、博客和账号设置等写流程尚未完整经过生产验证。
- `assignments list` 只覆盖首页的 upcoming deadlines；课程关联和 `materials` 是推断结果。
- 文档提取不含 OCR、图片、页眉页脚、批注、PPTX 备注和图表。文件上限 32 MiB。
- CLI 不执行 JavaScript，验证码和复杂 AJAX 控件不受支持。不代理 Canvas、邮件和图书馆系统。

## 开发

```sh
make check                                       # go vet + 竞态测试
python3 .github/scripts/generate_notices.py --check
```

- 目录结构：`cmd/vle` 是入口，`internal/cli` 是命令层，`internal/vle` 负责 HTTP、会话、表单、页面解析和文档；`skill/` 是随发行包分发的 Agent Skill。
- 测试只用 `httptest` 和合成文档，不访问真实站点。
- 修改 CLI 行为时，同步更新 `skill/` 下的文档。
- 不要提交 `.env`、`.local/`、Cookie、会话、学生资料或课程文件。

### 发布

推送 `v*` 标签即可触发 Release 工作流，也可以手动运行 **Release Agent Skill**：在 *Use workflow from* 中选择标签时 `tag` 留空；选择分支时，在 `tag` 中填写已有标签。流程会生成 9 个平台 ZIP、源码 ZIP 和 `SHA256SUMS`。

```sh
git tag -a v0.4.1 -m "v0.4.1" && git push origin v0.4.1
python3 .github/scripts/package_skill.py --version v0.4.1 --goos linux --goarch amd64  # 本地打包单个平台
```

## 安全

请通过仓库的 **Security → Report a vulnerability** 私密报告漏洞。不要在 issue 或日志中贴出密码、Cookie、会话或学生资料。

## 许可证

[GPL-3.0-only](LICENSE)。第三方依赖见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。软件许可证不授予课程材料或源站内容的再分发权。
