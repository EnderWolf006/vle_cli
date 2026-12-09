# 读取、分页、文件与引用

适用于只读任务。所有命令需已登录（`vle whoami` 退出码 0），`files read --local` 除外。

## 查找目标

```sh
vle dashboard
vle modules list --current 1                  # rows 带源站列名
vle modules get MODULE_CODE --search assignment --files
vle assignments list --module MODULE_CODE
vle assignments get ASSIGNMENT_ID
vle assignments materials MODULE_CODE --assignment 1
vle feedback list
vle feedback get FEEDBACK_ID
vle quiz get QUIZ_ID
vle quiz results --quiz QUIZ_ID
vle timetable list --start YYYY-MM-DD --end YYYY-MM-DD
vle timetable periods|staff|rooms|groups      # 课表筛选选项
vle announcements | vle feed | vle search QUERY
vle blog class | vle blog list | vle discussions list | vle discussions get ID
vle account get                               # 完整个人资料
vle page get /resource/PATH                   # 任意页面
```

- 课程代码匹配多个学年时，改用结果中的确切课程 URL。
- 不猜其他账号或资源的 ID；筛选后为空不代表课程没有其他资料。
- 返回结构速查：`modules list` / `feedback list` / `quiz results` 返回 `rows`（`quiz results` 自动附带 `Quiz ID` 可直接接 `quiz get`）；`modules get` / `timetable list` / `assignments list` / `search` / `feed` 返回 `items`；`files list` 返回 `files`；`blog` / `discussions` 无摘要项时返回 `pages`。
- 单页命令（`page get`、`feedback get`、`quiz get`、`assignments get`、`discussions get`、`account get`）默认省略全站侧边栏 `navigation` 和 `search-block-form`；需要完整源站结构时加 `--full`（`timetable list --full` 返回源站原始 map）。
- 纯阅读单页正文或文档时优先 `--format text`（去重复标题、附带附件列表，token 开销最低）。
- 作业列表仅覆盖首页 upcoming deadlines；为空时转用 `modules get MODULE_CODE --search assignment --files` 和 `assignments materials MODULE_CODE`。课程关联、`materials` 为按文件名推断的候选，检查 `association`、`evidence` 并阅读原文。
- `announcements` 仅读 `/announcements`；学院近期通知通常在 `Stirling College Announcements` 课程模块下。
- 共享 handbook 可能包含多份作业，核对章节和作业编号。
- 源站未声明的时区保持未知；成绩保留 provisional 标记。

## 分页

多数列表默认遍历分页，最多 100 页；`page get` 默认只读当前页。

| 参数 | 作用 |
|---|---|
| `--max-pages N` | 限制请求页数 |
| `--all=false` | 只读一页 |
| `--page N` | 指定零起始页 |

检查 `has_more`、`next`、`truncated`，有限结果不能描述为完整目录。

## 读文件

`files read` 支持 DOCX（段落）、PPTX（幻灯片）、PDF（页）和 UTF-8 文本（行）。

```sh
vle files list MODULE_CODE --ext docx,pptx,pdf --search assignment
vle files read /system/files/resource/PATH.docx --search 'Assignment 1' --context 3
vle files read /system/files/resource/PATH.pdf --from 1 --to 2 --max-chars 8000
vle files read ./handbook.docx --local --from 1 --to 10 --format text
```

- `--from`/`--to` 从 1 起算，含端点；搜索不区分大小写，`--context N` 返回相邻单元。搜索时真正命中的单元带 `matched: true`（`--format text` 标为 `match`），可与上下文单元区分。
- 默认最多输出 16000 字符。`has_more` 为 true 时，把 `next_unit`、`next_offset` 作为下次的 `--from`、`--offset`，**保留**原 `--search`、`--context`、`--to`。
- `total_units` 是整份文件单元数，`matched_units` 是命中数，都不是"已读数量"。
- 上限：文件 32 MiB，Office XML 解压 96 MiB；超限时下载后用其他工具处理。
- 不提取：OCR/图片、DOCX 页眉页脚与评论、PPTX 备注与图表；PDF 排版可能失真。未提取到 ≠ 不存在。

## 下载

```sh
vle files download /system/files/resource/PATH.pdf -o ./materials/lecture.pdf
vle files download-all MODULE_CODE --dir ./materials --ext docx,pptx,pdf --skip-existing
```

- 每个下载旁生成 `.vle.json` 来源记录（URL、大小、SHA-256、时间），保留它用于引用和 `--skip-existing`。
- 默认不覆盖，单文件覆盖用 `--overwrite`。`--skip-existing` 仅在 URL、大小、哈希都匹配时跳过。
- 大文件可加全局 `--timeout 15m`。
- 批量下载非零退出时仍可能有成功项：读 `error.data.downloads` 和 `error.data.failures`，只重试失败项。
- 保持源站返回的附件 URL 原样使用，不解码后重新拼接（已提交文件链接可能多层编码）。

## 引用

引用结论时给出源 URL，以及页码/幻灯片/段落定位；区分源站记录、你的推断和提取范围限制。
