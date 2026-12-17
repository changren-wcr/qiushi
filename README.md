# qiushi · 《求是》PDF 命令行工具

`qiushi` 是给终端和 AI Agent 使用的 Go 命令行工具。提供年份和期号即可查找《求是》。工具通过求是网的在线读刊目录和数字刊书架定位期刊，优先保存官方原版 PDF，确认缺少原版时按公开原文生成 PDF。 [在线读刊目录](https://www.qstheory.cn/qs/mulu.htm) · [求是网](https://www.qstheory.cn/)

## 在 AI 助手中使用

[下载最新版 qiushi-skill.zip](https://github.com/changren-wcr/qiushi/releases/latest/download/qiushi-skill.zip) · [文件校验值](https://github.com/changren-wcr/qiushi/releases/latest/download/SHA256SUMS) · [全部版本](https://github.com/changren-wcr/qiushi/releases)

[qiushi Skill](skills/qiushi/SKILL.md) 是一份遵循 [Agent Skills 标准](https://agentskills.io/specification) 的技能包。支持本地命令的 AI 助手可以根据自然语言查询、下载和补齐《求是》。**所有用户下载同一个 ZIP 压缩包**，内含程序和中文字体，无需安装 Go。启动时会按助手运行的系统和处理器选择对应程序，支持 macOS、Linux 和 Windows 的 x64、ARM64。查刊和下载需要联网。

### 一句话安装

将下面的话发给有下载、解压和本地命令执行能力的助手。

> 请从 https://github.com/changren-wcr/qiushi/releases/latest 下载同一版本的 qiushi-skill.zip 和 SHA256SUMS。核对文件校验值，匹配后把解压出的 qiushi 文件夹安装到你的个人技能目录。已有同名技能时先告诉我。安装后查询《求是》最新一期的期号和目录链接，暂不下载 PDF。

也可以手动解压，把整个 `qiushi` 文件夹放进 [Codex 的个人技能目录](https://developers.openai.com/codex/skills/) `~/.agents/skills/` 或 [Claude Code 的个人技能目录](https://code.claude.com/docs/en/skills) `~/.claude/skills/`。`~` 表示运行助手的账号的主目录。确认 `qiushi/SKILL.md` 直接位于该目录下。更新时替换整个技能文件夹，另行存放的 PDF 不受影响。

新建对话后，可以说「用 qiushi 下载最新一期《求是》，告诉我是原版还是生成版」，或「把 2025 年《求是》缺的期次补到当前目录下的 pdf 文件夹」。

如果已使用 [skills 安装工具](https://github.com/vercel-labs/skills)，也可以运行 `npx skills add changren-wcr/qiushi --skill qiushi` 安装仓库里的技能说明。此方式需要助手在首次使用时从发布页下载并校验完整包。

## 直接安装命令行工具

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

## 推送后自动发布

GitHub Actions 是 GitHub 的自动化服务。[发布工作流](.github/workflows/release.yml) 在每次推送到 `main` 分支时运行一次。一次推送包含多个提交时，以最后一个提交构建。其他分支和标签不会触发发布。

1. 运行 Go 测试和静态检查，构建一个包含六个程序的 ZIP。六个程序共用两份字体，命令行工具单独构建时仍内嵌字体。
2. 检查压缩包内容、校验值和生成版排版，在六种目标环境中验证启动器。测试不依赖求是网。
3. 检查全部通过后，用工作流运行序号创建版本标签，例如第 7 次运行对应 `v0.1.7`。先将 ZIP 和校验值清单上传到草稿，再公开发布。用户可一直使用页面顶部的最新版链接。

推送前将 `.github/workflows/release.yml`、`scripts/`、`skills/` 和 Go 源码等改动一起提交。无需提交 `bin/`、手动打标签或配置个人访问令牌。首次使用时确认仓库允许 Actions 运行，发布任务需要写入仓库内容的权限（`contents: write`）。

在 [Actions 运行记录](https://github.com/changren-wcr/qiushi/actions/workflows/release.yml) 查看结果。失败后可重跑原任务，复用同一版本号。已公开版本不会被覆盖。若该次推送的上传中断，重跑会补传草稿附件。

### 本地验证

在 macOS 或 Linux 上准备 Go、Bash、压缩与解压工具 `zip` 和 `unzip`、校验工具 `shasum`。在仓库根目录执行以下命令。最后一项模拟发布，不会操作 GitHub。

```bash
sh scripts/build-skill.sh
sh scripts/test-skill.sh
bash scripts/test-release.sh
```

分发文件为 `bin/skills/qiushi-skill.zip` 和 `bin/skills/SHA256SUMS`。包内不含期刊、个人设置或聊天记录。

## 许可

项目源码和文档采用 [MIT 许可](LICENSE)。字体和第三方依赖按各自的许可分发。打包可执行文件时，请附上 [宋体许可](fonts/OFL-Serif.txt)、[黑体许可](fonts/OFL-Sans.txt) 和 [第三方组件许可](THIRD_PARTY_NOTICES.txt)。《求是》的期刊内容遵循其来源的使用条件。
