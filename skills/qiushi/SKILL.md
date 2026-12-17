---
name: qiushi
description: 查询《求是》杂志（Qiushi Journal）的最新期、年份和期号，下载指定期或增量同步整年及近 12 个月的 PDF。适用于查刊、找原版、补齐缺期，以及在原版缺失时根据求是网原文生成整期 PDF。
license: MIT
---

# 《求是》期刊

## 调用

需要能够运行本地命令、访问求是网和数字刊服务。使用当前 Agent 实际执行命令的环境，用户无须选择系统或处理器。完整安装包内置 macOS、Linux 和 Windows 的 x64、ARM64 程序和中文字体。

若通过仓库安装，且 `scripts/` 下没有 `qiushi-*` 程序，使用已校验的本地完整包。首次缺少时，从同一个 [GitHub Release](https://github.com/changren-wcr/qiushi/releases/latest) 获取 `qiushi-skill.zip` 和 `SHA256SUMS`，核对 ZIP 的 SHA-256（文件内容校验值），匹配后解压到用户缓存目录，使用其中的 `qiushi/`。校验失败时停止，避免覆盖已有文件。

在用户的工作目录执行命令。将 `$SKILL_DIR` 替换为完整包中 `SKILL.md` 所在目录的绝对路径，保留引号。根据执行环境选用下面的命令开头，启动器会自动选择处理器版本。

| 环境 | 示例 |
|---|---|
| macOS、Linux、WSL | `sh "$SKILL_DIR/scripts/run.sh" list` |
| Windows PowerShell | `& "$SKILL_DIR\scripts\run.cmd" list` |

将示例中的 `list` 换成所需参数。按用户要求替换年份、期号和输出目录，未指定目录时沿用工作目录下的 `./pdf`。

| 用户想做什么 | 参数 |
|---|---|
| 查看近 12 个月的期次或查最新一期 | `list` |
| 查某一自然年 | `list --year 2025` |
| 下载指定期 | `download --year 2025 --issue 8 --output-dir "./pdf"` |
| 下载最新一期 | `download --latest --output-dir "./pdf"` |
| 补齐某一自然年 | `sync --year 2025 --output-dir "./pdf"` |
| 同步近 12 个月 | `sync --output-dir "./pdf"` |

- 只查刊时用 `list`。`issues` 按从新到旧排序。列表为空时说明查询范围，没有结果时不要推算期号。`reader_url` 是数字刊入口，不能证明原版可下载。
- 期号为 1 至 24。只要几期就逐期运行 `download`，例如第 22、23 期各调用一次。`--latest` 不与年份或期号合用。缺少年份且上下文无法确定时询问用户。
- 下载会优先取官方原版，确认缺少原版时才根据官网文章生成。若用户明确禁止生成，工具没有关闭回退的开关，先只查目录并说明限制。

## 核对结果

程序向标准输出写一行 JSON（结构化文本）。同时检查命令的退出码和 `ok`。启动失败且没有 JSON 时，报告实际的启动错误。

- 成功时按 `year`、`issue` 和 `path` 给出期号和本地文件链接。`status=saved` 是新保存，`skipped` 是校验后复用。`pdf_kind=original` 才能称为官方原版。`generated` 必须标明是生成版，可能含缺文提示，不能仅凭 `article_count` 断定正文齐全。
- 批量同步即使退出码为 1，也要检查是否有 `results`，分别列出新保存、复用和失败的期次。失败时保留 `error.code` 和原因。遇到 `OUTPUT_CONFLICT` 时保留原文件，建议换目录。
- 保留输出目录中的 `.qiushi/` 校验记录。再次同步会复用已校验的文件，也能给已有生成版补下载原版。下载请求本身不包含上传、公开分享或删除归档的授权。
