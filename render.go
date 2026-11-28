package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/signintech/gopdf"
	"golang.org/x/net/html"
)

// Keep the serif prose and bold sans headings from the original's visual
// hierarchy. Both static TrueType faces are embedded for headless Agents.
//
//go:embed fonts/QiushiSerifSC-Regular.ttf
var serifFont []byte

//go:embed fonts/QiushiSansSC-Bold.ttf
var headingFont []byte

const (
	bodyFace    = "QiushiSerifSC-Regular"
	headingFace = "QiushiSansSC-Bold"
)

type articleLink struct {
	url    string
	title  string
	author string
}

type block struct {
	text   string
	image  string
	indent bool
}

func (s sources) generate(ctx context.Context, entry issue, output io.Writer) (int, error) {
	catalog, base, err := s.page(ctx, *entry.Catalog)
	if err != nil {
		return 0, err
	}
	outline := articleBody(catalog)
	if outline == nil {
		return 0, errors.New("无法识别当期文章目录正文")
	}
	articles, err := catalogArticles(outline, base)
	if err != nil {
		return 0, err
	}

	layout := pdfLayout{}
	layout.pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	if err := layout.pdf.AddTTFFontData(bodyFace, serifFont); err != nil {
		return 0, err
	}
	if err := layout.pdf.AddTTFFontData(headingFace, headingFont); err != nil {
		return 0, err
	}
	layout.newPage()
	if err := layout.text(fmt.Sprintf("《求是》%d 年第 %02d 期", entry.Year, entry.Issue), headingFace, 24, "", false); err != nil {
		return 0, err
	}
	if err := layout.text("根据求是网原文生成", bodyFace, 14, "", false); err != nil {
		return 0, err
	}
	if err := layout.text(*entry.Catalog, bodyFace, 10, *entry.Catalog, false); err != nil {
		return 0, err
	}
	// Older issue indexes place the cover before the first article and link
	// its image back to the annual index. Keep the image without counting
	// that navigation link as another article.
	for n := range outline.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		if n.Data == "a" && strings.TrimSpace(nodeText(n)) != "" {
			break
		}
		if n.Data == "img" {
			cover := checkedURL(base, attr(n, "src"), true)
			if cover != nil {
				if err := s.appendImage(ctx, &layout, cover.String(), true); err != nil {
					return 0, fmt.Errorf("封面: %w", err)
				}
			}
			break
		}
	}

	for _, article := range articles {
		if err := s.appendArticle(ctx, &layout, article); err != nil {
			return 0, fmt.Errorf("%s: %w", article.url, err)
		}
	}
	if _, err := layout.pdf.WriteTo(output); err != nil {
		return 0, err
	}
	return len(articles), nil
}

// Restrict the issue index to the editorial body. Duplicate links can occur
// when a title wraps over several links, and the first occurrence fixes order.
func catalogArticles(root *html.Node, base *url.URL) ([]articleLink, error) {
	var articles []articleLink
	seen := make(map[string]bool)
	for _, a := range nodes(root, "a") {
		raw := attr(a, "href")
		title := strings.Join(strings.Fields(nodeText(a)), " ")
		if raw == "" || strings.HasPrefix(raw, "#") || title == "" {
			continue
		}
		link := checkedURL(base, raw, false)
		if link == nil {
			return nil, fmt.Errorf("目录中的原文地址不受支持: %s", raw)
		}
		address := link.String()
		if seen[address] {
			continue
		}
		seen[address] = true

		// Catalogues sometimes list an author after the link, separated by a
		// slash. Use it only when it can be attributed to that link alone.
		var author string
		for parent := a.Parent; parent != nil && parent != root; parent = parent.Parent {
			if parent.Data == "p" && len(nodes(parent, "a")) == 1 {
				if _, tail, found := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(nodeText(parent)), title)), "/"); found {
					author = strings.TrimSpace(tail)
				}
				break
			}
		}
		articles = append(articles, articleLink{address, title, author})
	}
	if len(articles) == 0 {
		return nil, errors.New("当期目录没有可读取的原文链接")
	}
	return articles, nil
}

func articleBody(root *html.Node) *html.Node {
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && (attr(n, "id") == "detailContent" ||
			(hasClass(n, "highlight") && ancestorHasClass(n, "clipboard_text"))) {
			return n
		}
	}
	return nil
}

func hasClass(n *html.Node, class string) bool {
	for _, token := range strings.Fields(attr(n, "class")) {
		if token == class {
			return true
		}
	}
	return false
}

func ancestorHasClass(n *html.Node, class string) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if hasClass(p, class) {
			return true
		}
	}
	return false
}

func (s sources) appendArticle(ctx context.Context, layout *pdfLayout, article articleLink) error {
	current := article.url
	seen := make(map[string]bool)
	layout.newPage()
	for pageNumber := 1; current != ""; pageNumber++ {
		if seen[current] || pageNumber > 100 {
			return errors.New("原文分页链接重复或超过 100 页")
		}
		seen[current] = true
		doc, base, err := s.page(ctx, current)
		if err != nil {
			return err
		}
		// The publisher returns HTTP 200 for its explicit missing-page screen.
		// Preserve the catalogue title and URL, and disclose the missing text;
		// other parsing failures still fail so incomplete articles aren't hidden.
		missing := false
		for _, title := range nodes(doc, "title") {
			missing = strings.TrimSpace(nodeText(title)) == "找不到页面了"
			if missing {
				break
			}
		}
		if pageNumber == 1 {
			title := article.title
			if headings := nodes(doc, "h1"); len(headings) > 0 {
				if heading := strings.Join(strings.Fields(nodeText(headings[0])), " "); heading != "" {
					title = heading
				}
			}
			if err := layout.text(title, headingFace, 18, "", false); err != nil {
				return err
			}
			if article.author != "" {
				if err := layout.text(article.author, bodyFace, 11, "", false); err != nil {
					return err
				}
			}
			if err := layout.text(article.url, bodyFace, 9, article.url, false); err != nil {
				return err
			}
			layout.y += 10
		}
		if missing {
			return layout.text("原文页面显示找不到页面，正文无法获取。", bodyFace, 11, "", false)
		}
		body := articleBody(doc)
		if body == nil {
			return errors.New("无法识别原文正文")
		}
		blocks, err := bodyBlocks(body, base)
		if err != nil {
			return err
		}
		if len(blocks) == 0 {
			return errors.New("原文正文为空")
		}
		for _, block := range blocks {
			if block.image == "" {
				err = layout.text(block.text, bodyFace, 11, "", block.indent)
			} else {
				err = s.appendImage(ctx, layout, block.image, false)
			}
			if err != nil {
				return err
			}
		}
		current = nextArticlePage(doc, base)
	}
	return nil
}

var pageSuffix = regexp.MustCompile(`(?:_[0-9]+)?\.(?:htm|html)$`)

func nextArticlePage(doc *html.Node, base *url.URL) string {
	for _, a := range nodes(doc, "a") {
		if attr(a, "rel") != "next" && noSpaces(nodeText(a)) != "下一页" {
			continue
		}
		u := checkedURL(base, attr(a, "href"), false)
		if u != nil && u.Host == base.Host && u.String() != base.String() &&
			pageSuffix.ReplaceAllString(u.Path, "") == pageSuffix.ReplaceAllString(base.Path, "") {
			return u.String()
		}
	}
	return ""
}

// Keep paragraphs and images in source order. Text-only extraction would drop
// entire statistical entries whose editorial body is a single chart image.
func bodyBlocks(root *html.Node, base *url.URL) ([]block, error) {
	var blocks []block
	var text strings.Builder
	firstParagraphLine := false
	flush := func() {
		if content := strings.Join(strings.Fields(text.String()), " "); content != "" {
			blocks = append(blocks, block{text: content, indent: firstParagraphLine})
			firstParagraphLine = false
		}
		text.Reset()
	}
	var walk func(*html.Node, bool) error
	walk = func(n *html.Node, indentParagraphs bool) error {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
			return nil
		}
		switch n.Data {
		case "script", "style", "noscript", "video", "audio":
			return nil
		case "img":
			flush()
			raw := attr(n, "data-src")
			if raw == "" {
				raw = attr(n, "src")
			}
			u := checkedURL(base, raw, true)
			if u == nil {
				return fmt.Errorf("正文图片地址不受支持: %s", raw)
			}
			blocks = append(blocks, block{image: u.String()})
			return nil
		}

		switch n.Data {
		case "p":
			// Mark the first nonempty text of a prose paragraph before
			// whitespace normalization discards the source's indentation.
			// An inline break or image can split the block but does not
			// create a new paragraph.
			flush()
			align := strings.ToLower(strings.TrimSpace(attr(n, "align")))
			style := strings.ToLower(noSpaces(attr(n, "style")))
			firstParagraphLine = indentParagraphs && align != "center" && align != "right" &&
				!strings.Contains(style, "text-align:center") && !strings.Contains(style, "text-align:right")
			defer func() {
				flush()
				firstParagraphLine = false
			}()
		case "table", "figure", "ul", "ol", "figcaption":
			// Captions, list items and table cells follow their own layout
			// even if their source HTML uses nested paragraph tags.
			indentParagraphs = false
			flush()
			defer flush()
		case "div", "blockquote", "li", "tr", "br", "h2", "h3", "h4":
			flush()
			defer flush()
		case "td", "th":
			if text.Len() > 0 {
				text.WriteString(" | ")
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child, indentParagraphs); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, true); err != nil {
		return nil, err
	}
	flush()
	return blocks, nil
}

const (
	pageMargin = 48.0
	pageWidth  = 595.28 - 2*pageMargin
	pageBottom = 841.89 - pageMargin
)

type pdfLayout struct {
	pdf gopdf.GoPdf
	y   float64
}

func (p *pdfLayout) newPage() {
	p.pdf.AddPage()
	p.y = pageMargin
}

func (p *pdfLayout) text(value, font string, size int, link string, indent bool) error {
	if err := p.pdf.SetFont(font, "", size); err != nil {
		return err
	}
	// Reserve the width of two ideographic spaces while wrapping, then
	// render the first line at that offset without adding searchable text.
	const indentSpaces = "\u3000\u3000"
	var indentWidth float64
	if indent {
		var err error
		indentWidth, err = p.pdf.MeasureTextWidth(indentSpaces)
		if err != nil {
			return err
		}
		value = indentSpaces + value
	}
	lines, err := p.pdf.SplitText(value, pageWidth)
	if err != nil {
		return err
	}
	lineHeight := float64(size) * 1.55
	for index, line := range lines {
		if p.y+lineHeight > pageBottom {
			p.newPage()
		}
		x, width := pageMargin, pageWidth
		if indent && index == 0 {
			x, width = x+indentWidth, width-indentWidth
			line = strings.TrimPrefix(line, indentSpaces)
		}
		p.pdf.SetXY(x, p.y)
		if err := p.pdf.Cell(&gopdf.Rect{W: width, H: lineHeight}, line); err != nil {
			return err
		}
		if link != "" {
			p.pdf.AddExternalLink(link, x, p.y, width, lineHeight)
		}
		p.y += lineHeight
	}
	p.y += 4
	return nil
}

func (s sources) appendImage(ctx context.Context, layout *pdfLayout, address string, cover bool) error {
	response, err := s.get(ctx, address)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("正文图片 %s: HTTP %d", address, response.StatusCode)
	}
	const maxBytes = 32 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return err
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if len(data) > maxBytes || err != nil || config.Width <= 0 || config.Height <= 0 ||
		int64(config.Width)*int64(config.Height) > 64_000_000 {
		return fmt.Errorf("正文图片无效或超过大小限制: %s", address)
	}
	width := min(pageWidth, float64(config.Width)*0.75)
	if cover {
		width = min(width, (pageBottom-layout.y-8)*float64(config.Width)/float64(config.Height))
	}
	scale := width / float64(config.Width)
	height := float64(config.Height) * scale
	if height <= pageBottom-pageMargin {
		if layout.y+height > pageBottom {
			layout.newPage()
		}
		rect := &gopdf.Rect{W: width, H: height}
		if format == "jpeg" || format == "png" {
			img, err := gopdf.ImageHolderByBytes(data)
			if err != nil {
				return err
			}
			if err := layout.pdf.ImageByHolder(img, pageMargin, layout.y, rect); err != nil {
				return err
			}
		} else {
			// Convert formats such as GIF to a raster supported by the PDF
			// library. A still document uses its first frame.
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				return err
			}
			if err := layout.pdf.ImageFrom(img, pageMargin, layout.y, rect); err != nil {
				return err
			}
		}
		layout.y += height + 8
		return nil
	}

	// Slice long charts across pages at a consistent scale so their content
	// stays legible and no portion of the source image is omitted.
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	bounds := img.Bounds()
	rowsPerPage := int((pageBottom - pageMargin) / scale)
	if layout.y != pageMargin {
		layout.newPage()
	}
	for top := bounds.Min.Y; top < bounds.Max.Y; top += rowsPerPage {
		bottom := min(top+rowsPerPage, bounds.Max.Y)
		slice := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bottom-top))
		draw.Draw(slice, slice.Bounds(), img, image.Pt(bounds.Min.X, top), draw.Src)
		height := float64(bottom-top) * scale
		if err := layout.pdf.ImageFrom(slice, pageMargin, layout.y, &gopdf.Rect{W: width, H: height}); err != nil {
			return err
		}
		layout.y += height + 8
		if bottom < bounds.Max.Y {
			layout.newPage()
		}
	}
	return nil
}
