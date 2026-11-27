# PDF 排版字体

TrueType 是可直接嵌入 PDF 的字体文件格式。这里使用字重固定的 TrueType 文件，字重表示笔画的粗细。

| 用途 | 文件 | 来源 |
|---|---|---|
| 正文 | `QiushiSerifSC-Regular.ttf` | Noto Serif SC，常规字重 400。 [Serif 2.003](https://github.com/notofonts/noto-cjk/tree/Serif2.003/Serif/Variable/TTF/Subset) |
| 标题 | `QiushiSansSC-Bold.ttf` | Noto Sans SC，粗体字重 700。 [Sans 2.004](https://github.com/notofonts/noto-cjk/tree/Sans2.004/Sans/Variable/TTF/Subset) |

两个文件由相应版本的可变字体生成。可变字体可在同一文件内调整字重。这里用 FontTools 4.60.2 将字重固定，并以 Qiushi Serif SC 和 Qiushi Sans SC 重新命名以区分派生文件。原版权信息保存在字体文件中，许可文本随二进制一起分发。 [宋体许可](OFL-Serif.txt) · [黑体许可](OFL-Sans.txt)
