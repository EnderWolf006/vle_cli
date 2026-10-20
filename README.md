# VLE CLI

[Cheng Du University Stirling College VLE](https://vle.zycdu.net/) 的命令行客户端，用 Go 编写。支持查询课程、课表、作业、反馈和测验，读取与下载附件，以及通过源站表单执行写操作。

默认输出结构化 JSON，可用于终端、脚本和 AI Agent。发行包同时提供 [Agent Skill](SKILL.md)，无需安装 Go 即可使用。

这是非官方客户端，与学校及源站运营方无隶属或背书关系。当前面向 Drupal 7 学生侧、登录账号实际有权限访问的功能。

## 功能

- 查询当前及历史课程、公告、站内搜索、课表、作业截止时间和反馈。
- 读取 DOCX、PPTX、PDF 与 UTF-8 文本，支持搜索、定位和分段续读。
- 下载课程附件，保存 SHA-256 和来源记录，支持批量筛选与校验复用。
- 发现动态表单和 CSRF 字段，支持上传、作业提交、测验及博客操作。
- 写命令默认返回执行计划，使用 `--execute` 才提交。

## 安装

### 下载发行包

在项目的 GitHub Releases 中选择与系统及 CPU 匹配的 ZIP，并对照同一版本的 `SHA256SUMS` 校验文件。

| 系统 | 架构 | CPU |
|---|---|---|
| Linux | `386`、`amd64`、`arm`、`arm64` | x86 32 位、x86 64 位、ARMv7 32 位、ARM 64 位 |
| macOS（`darwin`） | `amd64`、`arm64` | Intel、Apple Silicon |
| Windows | `386`、`amd64`、`arm64` | x86 32 位、x86 64 位、ARM 64 位 |

共 9 个目标，均以 `CGO_ENABLED=0` 构建。当前 Go 工具链不支持 macOS 32 位或 Windows ARM32。

例如，`vle-v0.2.0-linux-amd64.zip` 解压后的目录如下：

```text
vle/
├── SKILL.md
├── LICENSE
├── THIRD_PARTY_NOTICES.md
├── SOURCE.txt
└── scripts/
    └── vle                 # Windows 为 vle.exe
```

直接运行 `./vle/scripts/vle --help`；Windows PowerShell 使用 `.\vle\scripts\vle.exe --help`。也可将二进制所在目录加入 `PATH`，下文示例均使用 `vle` 调用。如果解压工具丢失 Unix 可执行权限，运行 `chmod +x ./vle/scripts/vle`。

使用 Agent Skill 时，将整个 `vle/` 文件夹放入所用 Agent 的技能目录。技能说明会引导 Agent 使用随包二进制，完整操作约定见 [SKILL.md](SKILL.md)。

### 从源码构建

需要 Go **1.26.10 或更新版本**。在源码根目录执行：

```sh
go build -trimpath -o bin/vle ./cmd/vle
./bin/vle --help

# 安装到 Go 的 bin 目录
go install ./cmd/vle
```

Windows 构建时将输出路径改为 `bin/vle.exe`。项目提供的 Makefile 也支持 `make build` 和 `make install`。

Release 中的 `vle-版本号-source.zip` 包含对应源码、构建脚本和 `vendor/` 依赖源码。安装所需 Go 工具链后，可以离线构建：

```sh
go build -mod=vendor -trimpath -o bin/vle ./cmd/vle
```

## 快速开始

```sh
# 登录：在终端交互式输入密码，不回显
vle auth login --username YOUR_USERNAME

# 检查会话并查看课程
vle auth status
vle dashboard
vle modules list --current 1

# MODULE_CODE 使用课程列表中返回的代码
vle modules get MODULE_CODE --files
vle assignments list --module MODULE_CODE
vle feedback list

# 查看命令和参数
vle --help
vle files read --help
vle schema
```

`schema` 返回机器可读的命令与参数目录。课程、作业和资源的 ID、URL 应从查询结果中取得；同名课程跨学年出现多个匹配时，使用确切课程 URL。

## 认证与配置

也可通过 stdin 登录，或导入浏览器 Cookie header：

```sh
secret-provider-command | vle auth login --username YOUR_USERNAME --password-stdin
vle auth import --file /path/to/cookie-header.txt
vle auth logout
vle auth logout --remote
```

`secret-provider-command` 代表调用方已有的凭据提供工具；Cookie 文件格式为 `NAME=VALUE; NAME2=VALUE2`。`logout` 删除本地会话，`--remote` 同时请求源站登出。

CLI 不读取 `.env` 或 `VLE_USERNAME`、`VLE_PASSWORD`、`VLE_SESSION`，也不保存密码。会话仅保存 Cookie，默认位于系统配置目录下的 `vle/session.json`；设置 `XDG_CONFIG_HOME` 时优先使用该目录。Unix 会话文件权限为 `0600`，会话绑定站点 origin，过期后需要重新认证。

| 全局参数 | 用途 |
|---|---|
| `--base-url URL` | 指定 VLE origin，默认 `https://vle.zycdu.net` |
| `--session PATH` | 指定会话文件，可用于隔离账号 |
| `--timeout DURATION` | 请求超时，默认 `45s`，大文件可设为 `15m` |
| `--format json\|text` | 输出格式，默认 `json` |

认证请求与重定向限制在配置的同一 origin。对同一个会话的写操作应串行执行。

## 使用

### 命令概览

| 命令 | 用途 |
|---|---|
| `dashboard`、`feed`、`announcements`、`search` | 首页摘要、动态、公告与搜索 |
| `modules list/get`、`page get` | 课程与资源详情 |
| `timetable list/periods/staff/rooms/groups` | 课表与筛选选项 |
| `assignments list/get/materials/upload/submit` | 截止时间、候选资料、上传与最终提交 |
| `feedback list/get` | 反馈、评语与暂定成绩 |
| `files list/read/download/download-all` | 附件检索、阅读与下载 |
| `quiz get/results/result/take/answer` | 测验详情、尝试记录与答题表单 |
| `blog class/list/create/edit/delete`、`discussions list/get` | 博客与讨论 |
| `account get/edit/password`、`charter` | 用户资料、设置表单与学生宪章 |
| `forms inspect/submit` | 通用表单发现与提交 |

多数列表默认遍历分页，最多 100 页；`page get` 默认只读当前页。使用 `--all=false` 限定一页，`--page N` 指定零起始页，`--max-pages N` 限制请求数。检查返回的 `has_more`、`next` 和 `truncated` 判断结果是否完整。

课程、动态和搜索等默认提供摘要；支持该参数的命令可用 `--full` 获取完整页面结构。`modules get --files` 展开附件链接，`page get` 也可通过别名 `resources get` 调用。

### 附件阅读与下载

```sh
vle files list MODULE_CODE --ext docx,pptx,pdf --search assignment
vle files read /system/files/resource/PATH.docx --search 'Assignment 1' --context 3
vle files read /system/files/resource/PATH.pdf --from 1 --to 2 --max-chars 8000
vle files read ./handbook.docx --local --format text
vle files download /system/files/resource/PATH.pdf -o ./lecture.pdf
vle files download-all MODULE_CODE --dir ./materials --ext docx,pptx,pdf --skip-existing
```

远程附件使用当前会话；`--local` 无需认证。DOCX 按段落、PPTX 按幻灯片、PDF 按页、文本按行定位，`--from` / `--to` 是从 1 起算的闭区间。默认最多输出 16000 个字符；截断后，将 `next_unit`、`next_offset` 传给下一次的 `--from`、`--offset`，并保留原搜索、上下文和范围参数。

下载会在文件旁保存 `.vle.json` 来源记录，包含 URL、文件名、时间、大小和 SHA-256。默认不覆盖已有文件；批量下载处理同名冲突，`--skip-existing` 仅在 URL、大小和哈希均匹配时复用。部分失败会返回非零退出码，已完成结果及失败原因保留在 stderr 的 `error.data` 中。

### 写操作

写命令默认生成计划。核对目标、字段、按钮和文件后，为同一命令添加 `--execute` 才会提交。表单参数应来自当前源站响应，CLI 自动管理 CSRF token；使用 `--fields-json -` 可通过 stdin 传入敏感字段。

作业上传和最终提交分为两步：

```sh
vle assignments get ASSIGNMENT_ID
vle assignments upload ASSIGNMENT_ID ./work.zip
vle assignments upload ASSIGNMENT_ID ./work.zip --execute
vle assignments submit ASSIGNMENT_ID
vle assignments submit ASSIGNMENT_ID --execute
vle assignments get ASSIGNMENT_ID
```

CLI 保存与会话、作业绑定的私有上传草稿，支持 `--draft PATH`。上传成功不代表最终提交完成，应在提交后重新读取源站记录。草稿或 CSRF 过期时重新检查页面；网络失败后先核对状态，避免重复提交。

源站部分 GET 入口（例如 `/take`、`/user/logout`）本身会改变状态。`page get` 和 `forms inspect` 会实际访问 URL，不能把任意链接都当作只读入口。Agent 的表单、测验与发布操作约定见 [SKILL.md](SKILL.md)。

## 输出与退出码

默认成功结果写入 stdout，错误及交互提示写入 stderr：

```json
{"ok":true,"data":{}}
```

```json
{"ok":false,"error":{"code":"auth","message":"session missing or expired"}}
```

| 退出码 | 含义 |
|---|---|
| `0` | 成功；写操作可能只是计划，需检查执行状态 |
| `1` | 网络、解析、HTTP 等其他错误 |
| `2` | 参数错误 |
| `3` | 未登录或会话失效 |
| `4` | 权限不足 |
| `5` | 源站表单校验失败 |

`modules list`、`feedback list`、`quiz results` 返回带源站列名的 `rows`。资源摘要使用 `items`；完整页面可包含正文、链接、附件、表格和表单。字段与日期保留源站语义，成绩保留 provisional 标记。`--format text` 提供便于终端阅读的文本输出。

自 0.2 起，课程摘要使用 `data.items`，`--full` 保留页面结构；`assignments list` 也使用 `data.items`。旧调用方如需限制单页，应显式传入 `--all=false`。

## 支持范围与限制

课程、资源、课表、作业资料、反馈及测验历史等读取功能已在学生账号上验证。认证、CSRF、分页、上传、草稿、下载和文档提取有本地模拟测试。作业提交、测验答题、博客修改和账号设置等写操作尚未完整经过生产验证；讨论创建和回复还依赖账号组权限。

- 作业列表只覆盖首页 upcoming deadlines。课程关联和 `materials` 是基于标题或附件名的推断，需核对返回的 `association`、`evidence` 及原文要求。源站未声明的时区保持未知。
- 文档提取不包含 OCR、图片、DOCX 页眉页脚与评论、PPTX 备注与图表；PDF 的阅读顺序与表格排版可能失真。文件读取上限为 32 MiB，Office XML 解压上限为 96 MiB。
- 客户端解析 HTML 和动态表单，课表使用源站 JSON API，不执行 JavaScript；验证码、复杂 AJAX 控件及源站页面变更可能需要适配。
- 教师、管理员专用工作流不在已验证范围。Canvas、外部邮件和图书馆仅返回链接，不代理这些系统。
- 9 个目标均有交叉编译验证，尚未在每个目标系统上完成原生运行测试；Windows 会话文件 ACL 和恶意文档资源压力测试尚未验证。

## 开发与贡献

```sh
make check
make build
go mod verify
python3 .github/scripts/generate_notices.py --check
```

`make check` 运行 `go vet` 和竞态测试。测试使用 `httptest` 与合成文档，无需真实账号，也不访问生产站点。Python 3 仅用于打包和生成许可声明。

源码入口为 `cmd/vle`，命令层为 `internal/cli`，HTTP、会话、表单、资源和文档处理位于 `internal/vle`；页面解析集中在 `page.go`。源站字段、按钮、筛选选项和当前用户 ID 动态发现，不应改为固定账号数据。

修改 Go 文件后运行 `gofmt`。更新依赖后运行 `go mod tidy`，再运行 `python3 .github/scripts/generate_notices.py` 更新第三方许可声明。提交变更时说明问题、行为变化和验证结果；贡献按项目的 GPL-3.0-only 许可证提供。

不要提交 `.env`、`.local/`、Cookie、会话、上传草稿、私有页面、学生资料或课程附件。提交前检查暂存文件及内容；忽略规则不能清除已经提交的历史数据。

## 发布

GitHub Actions 在推送 `v*` 标签时发布，也支持在 **Release Agent Skill** 工作流中手动输入已有标签：

```sh
git tag v0.2.0
git push origin v0.2.0
```

CI 与发布流程检查静态分析、竞态测试、已知漏洞、秘密和第三方许可声明。发布检查通过且全部目标构建成功后，上传 9 个技能 ZIP、1 个包含依赖源码的源码 ZIP 和 `SHA256SUMS`。二进制版本由标签注入；重新运行会替换同名资产。

本地打包单个目标：

```sh
python3 .github/scripts/package_skill.py --version v0.2.0 --goos linux --goarch amd64
```

产物输出到 `dist/`。更换仓库 module 路径时，需要同时更新 `go.mod`、源码 imports 和打包脚本中的 linker 路径。

## 问题与安全报告

功能问题可通过 GitHub Issues 报告，附上版本、操作系统、复现步骤及脱敏后的错误信息。安全修复面向最新稳定版本。

安全漏洞请优先使用仓库 **Security → Report a vulnerability** 私密报告。如果该入口不可用，先通过 issue 请求私密联系方式，不公开漏洞细节。不要在 issue、日志或截图中提供密码、Cookie、CSRF token、会话、学生资料或课程文件。凭据泄露后应撤销相关会话或轮换凭据，并检查 Git 历史中的副本。

## 许可证

本项目采用 [GNU GPL v3.0](LICENSE)（SPDX: `GPL-3.0-only`）。第三方依赖保留各自许可证，见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。软件许可证不授予课程材料、学生资料或其他源站内容的再分发权。
