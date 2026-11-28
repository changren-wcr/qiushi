# qiushi · 《求是》PDF 命令行工具

`qiushi` 是给终端和 AI Agent 使用的 Go 命令行工具。提供年份和期号即可查找《求是》。工具通过求是网的在线读刊目录和数字刊书架定位期刊，优先保存官方原版 PDF，确认缺少原版时按公开原文生成 PDF。 [在线读刊目录](https://www.qstheory.cn/qs/mulu.htm) · [求是网](https://www.qstheory.cn/)

## 安装

在 macOS 或 Linux 上，使用 Go 1.24.5 或以上版本构建。生成的可执行文件内嵌中文字体，可以交给 Agent 直接运行。运行环境需要能访问求是网和数字刊资源。

```bash
git clone https://github.com/changren-wcr/qiushi.git
cd qiushi
mkdir -p bin
CGO_ENABLED=0 go build -trimpath -o bin/qiushi .
./bin/qiushi list
```

## 查刊、下载与同步

| 想做什么 | 命令 |
|---|---|
| 列出近 12 个月已收录的期次 | `./bin/qiushi list` |
| 列出一个自然年的期次 | `./bin/qiushi list --year 2022` |
| 获取指定期次 | `./bin/qiushi download --year 2022 --issue 24 --output-dir ./pdf` |
| 获取最新已收录的一期 | `./bin/qiushi download --latest --output-dir ./pdf` |
| 补齐指定年份的期次 | `./bin/qiushi sync --year 2022 --output-dir ./pdf` |
| 同步近 12 个月 | `./bin/qiushi sync --output-dir ./pdf` |

PDF 保存到指定的输出目录，默认是命令运行时所在的目录。增量同步以期次为单位，复用本地校验通过的文件，补齐缺失期次和后来上架的原版。迁移归档时，请将 PDF 和输出目录中的 `.qiushi/` 校验记录一起复制。

### 原版与生成版

- 原版文件名形如 `qiushi-2030-07.pdf`，保留出版方提供的文件内容。
- 生成版文件名形如 `qiushi-2030-07-generated.pdf`。工具按官方目录顺序收录原文，保留来源链接、正文图片和图表。中文正文采用宋体，首行缩进两个汉字宽，标题采用黑体粗体。 [字体来源和字重](fonts/README.md)
- 若原文页面明确显示“找不到页面了”，生成版保留目录中的文章标题、作者和链接，并注明正文无法获取；例如缺失的一篇文章不会阻止整期生成。其他无法识别的页面仍会报错。

## 给 Agent 的调用约定

每次调用的标准输出为一行 JSON。JSON 是机器可读的文本格式。下载成功时，`path` 是文件的绝对路径，`status` 表示新保存（`saved`）或复用（`skipped`），`pdf_kind` 表示原版（`original`）或生成版（`generated`）。下面用 `jq` 提取结果中的路径。 `jq` 是读取和处理 JSON 的终端工具。

```bash
./bin/qiushi download --year 2022 --issue 24 --output-dir ./pdf | jq -er 'select(.ok) | .path'
```

自动化调用应同时检查退出码和结果中的 `ok`。退出码是程序返回给调用方的整数状态。批量同步遇到单期失败时继续处理其他期次，`results` 保存每期的结果。 [完整接口、结果示例与错误代码](API.md)

## 测试与跨平台构建

自动化测试使用模拟网站数据，覆盖选刊、原版优先、增量同步、并发和正文段落处理。

```bash
go test -race ./...
go vet ./...
```

`GOOS` 指定目标操作系统，`GOARCH` 指定目标处理器架构。下面的命令在开发机上构建给 Linux ARM64 Agent 使用的二进制。

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o bin/qiushi-linux-arm64 .
```

Intel 或 AMD 64 位机器使用 `GOARCH=amd64`，macOS 使用 `GOOS=darwin`。持有预编译包时，解压对应平台的 `.tar.gz` 后运行 `./qiushi list`。可用 `shasum -a 256 -c SHA256SUMS` 验证分发包内容与随包给出的 SHA-256 指纹一致。SHA-256 指纹是依据文件内容计算出的校验值。

## 许可

项目源码和文档采用 [MIT 许可](LICENSE)。字体和第三方依赖按各自的许可分发。打包可执行文件时，请附上 [宋体许可](fonts/OFL-Serif.txt)、[黑体许可](fonts/OFL-Sans.txt) 和 [第三方组件许可](THIRD_PARTY_NOTICES.txt)。《求是》的期刊内容遵循其来源的使用条件。
