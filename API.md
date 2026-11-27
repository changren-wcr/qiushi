# 《求是》下载工具接口

命令行工具（CLI）是通过终端调用的程序。用户和 AI Agent 都可以用 `qiushi` 查找《求是》期次并获取 PDF。**原版 PDF** 由出版方提供，**生成版 PDF** 由工具根据求是网公开发布的当期原文重新排版。

工具使用求是网的两个官方入口。**在线读刊目录**按年份和期号提供当期文章的目录页，**数字刊书架**提供可翻页的阅读页。工具按年份和期号把两者对应到同一期。已找到翻页版时，工具使用其刊物编号（阅读页链接中的 `id`）定位整刊 PDF。 [在线读刊目录](https://www.qstheory.cn/qs/mulu.htm) · [求是网首页](https://www.qstheory.cn/)

## 调用

```text
qiushi list [--year <年份>]
qiushi download [--output-dir <目录>] --latest
qiushi download [--output-dir <目录>] --year <年份> --issue <期号>
qiushi sync [--output-dir <目录>] [--year <年份>]
```

| 参数 | 约定 |
|---|---|
| `--year <年份>` | 四位出版年份，例如 `2030`。用于查询或同步该自然年（1 月 1 日至 12 月 31 日），或与 `--issue` 一起定位一期。 |
| `--issue <期号>` | 当年从第 `1` 期到第 `24` 期的顺序编号，接受十进制数，例如 `8` 或 `08`。 |
| `--latest` | 获取两个官方入口已收录的最新一期。先比较年份，再比较期号。 |
| `--output-dir <目录>` | 可选，默认为命令运行时所在的目录。相对路径以该目录为基准。指定的目录不存在时，命令会创建它及缺失的父目录。 |

`download` 每次处理一期，选刊方式是 `--latest` 或 `--year` 与 `--issue` 的组合。`sync` 按范围增量获取多期，范围与同样参数下的 `list` 一致。

```bash
qiushi list
qiushi list --year 2030
qiushi download --output-dir ./pdf --latest
qiushi download --output-dir ./pdf --year 2030 --issue 7
qiushi sync --output-dir ./pdf
qiushi sync --output-dir ./pdf --year 2030
```

## 输出格式

JSON 是机器可读的文本格式。标准输出（stdout）是程序提供给调用方读取的结果流。每次调用在标准输出写一行 JSON，参数错误也使用此格式。标准错误（stderr）是独立的诊断流，用于输出进度和诊断信息。结果字段 `ok` 是布尔值，成功为 `true`，失败为 `false`。`null` 表示没有可提供的值。

## 列出期次

`list` 合并官方入口中已收录的期次，同一期只列一条，按年份和期号从新到旧排列。带 `--year` 时，列出指定自然年；省略时，列出截至北京时间今天的最近 12 个月，起止日均包含。起点为往前推 12 个月的同一天，若该月无对应日期，取当月最后一天。

日期范围使用**刊期日**。按《求是》的半月刊出版日历，每月有两期，奇数期对应当月 1 日，偶数期对应当月 16 日。例如第 7 期的刊期日为 4 月 1 日。 [《求是》杂志简介](https://www.qstheory.cn/qssyggw/2021-02/18/c_1111961498.htm)

结果中的 `issues` 是期次列表。所需来源均读取成功且所选范围内没有已收录期次时，返回空列表 `[]`。下例展示同一年中只有文章目录的期次，以及已有数字刊阅读页的期次。

```json
{"ok":true,"issues":[{"year":2030,"issue":8,"issue_date":"2030-04-16","catalog_url":"https://www.qstheory.cn/20300416/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/c.html","reader_url":null,"issue_id":null},{"year":2030,"issue":7,"issue_date":"2030-04-01","catalog_url":"https://www.qstheory.cn/20300401/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb/c.html","reader_url":"https://ebook.qstheory.cn/elecPublish/content?id=12345","issue_id":"12345"}]}
```

| 字段 | 含义 |
|---|---|
| `year`、`issue` | 出版年份和期号，类型为整数。 |
| `issue_date` | 刊期日，格式为 `YYYY-MM-DD` 的字符串。 |
| `catalog_url` | 当期文章目录页链接。未找到时为 `null`。 |
| `reader_url`、`issue_id` | 数字刊阅读页链接和刊物编号，均为字符串。未找到阅读页时均为 `null`。是否能取得原版 PDF 由 `download` 确认，当期文章目录可用于生成 PDF。 |

## 获取 PDF

所有年份都按同一顺序选择来源。

1. 输出目录里已有该期经校验的原版 PDF 时，直接复用。
2. 找到可下载的原版 PDF 时，保存出版方提供的原始文件。若本地已有生成版，可以与原版一同保留。
3. 确认缺少原版来源时，优先复用已通过校验的生成版。需要创建生成版时，使用该期文章目录。确认缺少原版的依据包括未找到数字刊阅读页、版面数据未提供 PDF 地址，或 PDF 地址返回 HTTP `404`（文件未找到）或 `410`（文件已移除）。

原版来源请求超时、访问被拒绝、下载中断或文件未通过检查时，返回对应错误。

生成版会在首页标明「根据求是网原文生成」，并列出期号和官方目录链接。当期目录在原文链接前提供可识别的封面图片时，首页也收录该图。按目录顺序收录各条原文，每个原文链接收录一次。每篇保留标题、原文链接、正文和正文中的图片及图表，署名可取得时一并保留。正文有多页时按顺序收录。正文文字可选择和搜索。纯图片图表按原图收录。任一原文正文、正文图片或识别到的封面无法获取时，返回 `GENERATION_FAILED`，只有成功收录目录中的原文才会创建最终文件。

生成版采用宋体正文和黑体粗体标题。正文段落的首行缩进两个汉字宽，续行与正文左边界对齐。

单次网络请求最多等待 5 分钟。单个网页最多 8 MiB，单篇原文最多 100 页，单张图片最多 32 MiB 和 6400 万像素。MiB 是以 1,048,576 字节为单位的文件大小。

## 重复调用与本地记录

以「输出目录、年份、期号」定位一次获取。**幂等**指重复调用时，可复用的文件仍在原路径，调用返回 `skipped`。**增量**指只补齐缺失或未完成的期次，以及已有生成版而后来找到原版的期次。复用生成版前只检查原版是否已可获取，文章和图片沿用已生成的文件。

输出目录下的 `.qiushi/` 保存工具对每份 PDF 的来源和内容指纹。内容指纹是用文件字节计算的 SHA-256 摘要，用来核对文件是否仍与保存时一致。文件和记录都存在且校验通过时，结果可复用。文件缺失时，下次调用重新尝试。遇到同名文件但记录缺失或校验不一致时，保留该文件并返回 `OUTPUT_CONFLICT`。

原版需完整接收下载响应。两种文件均在检查 PDF 文件头（文件开头的 `%PDF-` 标记）后创建最终文件。最终文件和本地记录都保存成功才返回 `saved`。并行调用同一输出目录的同一期时，后续调用复查已有结果，再按相同规则决定是否复用。

## 单期获取成功

原版 PDF 的结果示例：

```json
{"ok":true,"year":2030,"issue":7,"issue_id":"12345","status":"saved","pdf_kind":"original","source_url":"https://example.com/original.pdf","article_count":null,"path":"/workspace/pdf/qiushi-2030-07.pdf","bytes":80000000}
```

复用已有生成版的结果示例：

```json
{"ok":true,"year":2030,"issue":8,"issue_id":null,"status":"skipped","pdf_kind":"generated","source_url":"https://www.qstheory.cn/20300416/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/c.html","article_count":20,"path":"/workspace/pdf/qiushi-2030-08-generated.pdf","bytes":3000000}
```

| 字段 | 含义 |
|---|---|
| `year`、`issue` | 出版年份和期号，类型为整数。 |
| `issue_id` | 数字刊刊物编号，类型为字符串。未找到数字刊时为 `null`。 |
| `status` | 字符串 `saved` 表示本次新保存，`skipped` 表示复用已有文件。两者均为成功。 |
| `pdf_kind` | PDF 的来源类型。字符串 `original` 表示原版，`generated` 表示生成版。 |
| `source_url` | 来源链接。原版为上游 PDF 地址，生成版为当期文章目录地址。 |
| `article_count` | 生成版实际收录的原文数，类型为整数。原版为 `null`。 |
| `path` | 保存文件的绝对路径，即从文件系统根目录开始的完整路径。原版文件名为 `qiushi-<年份>-<两位期号>.pdf`，生成版为 `qiushi-<年份>-<两位期号>-generated.pdf`。例如第 8 期使用 `08`。 |
| `bytes` | 已保存文件的实际大小，单位为字节，类型为整数。 |

## 增量同步结果

`sync` 逐期应用上述规则。单期失败时继续处理其他期，结果列表 `results` 按年份和期号从新到旧排列。成功项使用单期成功格式。失败项包含 `year`、`issue`、`ok: false` 和 `error`。任一期失败时，整个命令返回 `ok: false` 和退出码 `1`，同时给出所有期的结果。再次运行同一范围时，已完成的期次按复用规则处理，未完成的期次重新尝试。增量的单位是整期 PDF。

```json
{"ok":false,"results":[{"ok":false,"year":2030,"issue":8,"error":{"code":"GENERATION_FAILED","message":"无法获取当期原文图表"}},{"ok":true,"year":2030,"issue":7,"issue_id":"12345","status":"skipped","pdf_kind":"original","source_url":"https://example.com/original.pdf","article_count":null,"path":"/workspace/pdf/qiushi-2030-07.pdf","bytes":80000000}]}
```

所选范围无期次时返回 `{"ok":true,"results":[]}`。目录查询等整次调用失败时，返回下方的通用错误格式。

## 失败

退出码是程序结束时交给调用方的整数状态。Agent 可结合退出码和 `error.code` 判断下一步。`error.message` 用于向人解释错误。

```json
{"ok":false,"error":{"code":"OUTPUT_CONFLICT","message":"同名文件无法通过校验：/workspace/pdf/qiushi-2030-07.pdf"}}
```

| 退出码 | JSON 错误代码 | 含义 |
|---|---|---|
| `0` | 无 | 查询成功，或所选期次均已保存或复用。 |
| `2` | `INVALID_ARGUMENT` | 命令或选项无效、参数缺失，或同时使用两种选刊方式。 |
| `1` | `ISSUE_NOT_FOUND` | 按年份和期号下载时，两个入口都未收录指定期次，或使用 `--latest` 时两个入口均无收录。 |
| `1` | `PDF_UNAVAILABLE` | 未找到原版 PDF，且没有可用于生成的当期文章目录。 |
| `1` | `SOURCE_ERROR` | 获取或读取本次调用需要的目录、书架或版面数据失败。 |
| `1` | `DOWNLOAD_FAILED` | 下载请求失败、下载中断，或返回内容未通过 PDF 文件头检查。 |
| `1` | `GENERATION_FAILED` | 当期目录无法识别原文链接、封面或正文内容获取失败、超过生成限制，或 PDF 排版与生成失败。 |
| `1` | `OUTPUT_CONFLICT` | 目标文件已存在，但缺少本地记录或文件校验不一致。 |
| `1` | `OUTPUT_ERROR` | 无法创建目录、读取本地记录、写入或保存文件。 |
