package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const (
	archiveURL = "https://www.qstheory.cn/qs/mulu.htm"
	homeURL    = "https://www.qstheory.cn/"
	ebookURL   = "https://ebook.qstheory.cn/elecPublish/content?id="
	platform   = "https://www.founderfx.cn/web/ebook/"
)

type sources struct {
	client *http.Client
}

func newSources() sources {
	return sources{client: &http.Client{
		Timeout: 5 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 || !officialURL(req.URL, true) {
				return errors.New("来源重定向到不受支持的地址")
			}
			return nil
		},
	}}
}

// URLs in the official directory and metadata are still input. Restrict
// requests and redirects to the publication sites and their PDF/image CDN.
func officialURL(u *url.URL, assets bool) bool {
	if u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, domain := range []string{"qstheory.cn", "qstheory.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return assets && (host == "www.founderfx.cn" || host == "img.founderfx.cn" || host == "img2.founderfx.cn")
}

func (s sources) get(ctx context.Context, address string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil || !officialURL(u, true) {
		return nil, fmt.Errorf("不受支持的来源 %q", address)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "qiushi/0.1")
	return s.client.Do(request)
}

func checkedURL(base *url.URL, raw string, assets bool) *url.URL {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	u, err := base.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil
	}
	// Some older year and article links still spell out HTTP even when the
	// same official host serves the resource over HTTPS.
	if u.Scheme == "http" {
		u.Scheme = "https"
	}
	u.Fragment = ""
	if !officialURL(u, assets) {
		return nil
	}
	return u
}

func (s sources) page(ctx context.Context, address string) (*html.Node, *url.URL, error) {
	response, err := s.get(ctx, address)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("%s: HTTP %d", address, response.StatusCode)
	}
	// Parse only a complete HTML document. A tolerant HTML parser can
	// otherwise accept an abruptly truncated article as complete.
	const maxHTML = 8 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxHTML+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > maxHTML {
		return nil, nil, fmt.Errorf("网页超过 8 MiB: %s", address)
	}
	decoded, err := charset.NewReader(bytes.NewReader(data), response.Header.Get("Content-Type"))
	if err != nil {
		return nil, nil, err
	}
	root, err := html.Parse(decoded)
	return root, response.Request.URL, err
}

func (s sources) data(ctx context.Context, address string, dest any) error {
	response, err := s.get(ctx, address)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", address, response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(dest)
}

// Catalogs are identified by their link text, so the same lookup supports
// legacy numbered pages as well as the current dated article URLs.
var (
	yearLabel  = regexp.MustCompile(`^([1-9][0-9]{3})年$`)
	issueLabel = regexp.MustCompile(`^《求是》([1-9][0-9]{3})年第([0-9]{1,2})期$`)
)

func labeledIssue(label string) issueKey {
	m := issueLabel.FindStringSubmatch(noSpaces(label))
	if m == nil {
		return issueKey{}
	}
	y, _ := strconv.Atoi(m[1])
	n, _ := strconv.Atoi(m[2])
	return issueKey{y, n}
}

func (s sources) discover(ctx context.Context, from, to int) ([]issue, error) {
	archive, archiveBase, err := s.page(ctx, archiveURL)
	if err != nil {
		return nil, fmt.Errorf("读取在线读刊目录: %w", err)
	}
	years := make(map[int]string)
	for _, a := range nodes(archive, "a") {
		m := yearLabel.FindStringSubmatch(noSpaces(nodeText(a)))
		u := checkedURL(archiveBase, attr(a, "href"), false)
		if m != nil && u != nil {
			y, _ := strconv.Atoi(m[1])
			years[y] = u.String()
		}
	}
	if len(years) == 0 {
		return nil, errors.New("在线读刊目录缺少年份链接")
	}

	// The latest query needs only the newest indexed year. A year-filtered
	// query reads each selected year, including both sides of a rolling range.
	ordered := make([]int, 0, len(years))
	for y := range years {
		if from == 0 || (y >= from && y <= to) {
			ordered = append(ordered, y)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ordered)))
	entries := make(map[issueKey]issue)
	for _, y := range ordered {
		page, base, err := s.page(ctx, years[y])
		if err != nil {
			return nil, fmt.Errorf("读取 %d 年目录: %w", y, err)
		}
		for _, a := range nodes(page, "a") {
			key := labeledIssue(nodeText(a))
			u := checkedURL(base, attr(a, "href"), false)
			if key.Year == y && key.valid() && u != nil {
				if _, exists := entries[key]; !exists {
					address := u.String()
					entries[key] = issue{issueKey: key, Catalog: &address}
				}
			}
		}
		if from == 0 && len(entries) != 0 {
			break
		}
	}

	if err := s.addShelf(ctx, entries, from, to); err != nil {
		return nil, err
	}
	return sortedIssues(entries), nil
}

func (s sources) addShelf(ctx context.Context, entries map[issueKey]issue, from, to int) error {
	home, base, err := s.page(ctx, homeURL)
	if err != nil {
		return fmt.Errorf("读取数字刊入口: %w", err)
	}

	// Resolve the shelf from the front page on every discovery, since a new
	// annual shelf may have a different ID after the publication year changes.
	ids := make(map[int]bool)
	for _, a := range nodes(home, "a") {
		u := checkedURL(base, attr(a, "href"), false)
		if u == nil || u.Hostname() != "ebook.qstheory.cn" || u.Path != "/elecPublish/bookshelfdetail" {
			continue
		}
		if id, err := strconv.Atoi(u.Query().Get("id")); err == nil && id > 0 {
			ids[id] = true
		}
	}
	if len(ids) == 0 {
		return errors.New("求是网首页缺少数字刊书架入口")
	}
	for id := range ids {
		var envelope struct {
			Code *int
			Data *struct {
				Books []struct {
					ID    int
					Title string
				} `json:"ebookList"`
			}
		}
		if err := s.data(ctx, platform+"mobile/getAlbumById?id="+strconv.Itoa(id), &envelope); err != nil {
			return fmt.Errorf("读取数字刊书架: %w", err)
		}
		if envelope.Code == nil || *envelope.Code != 0 || envelope.Data == nil || envelope.Data.Books == nil {
			return errors.New("数字刊书架响应无有效目录")
		}
		for _, book := range envelope.Data.Books {
			key := labeledIssue(book.Title)
			if !key.valid() || book.ID <= 0 || (from != 0 && (key.Year < from || key.Year > to)) {
				continue
			}
			workID := strconv.Itoa(book.ID)
			entry := entries[key]
			if entry.ID != nil && *entry.ID != workID {
				return fmt.Errorf("%d 年第 %d 期存在互相冲突的数字刊记录", key.Year, key.Issue)
			}
			reader := ebookURL + workID
			entry.issueKey, entry.ID, entry.Reader = key, &workID, &reader
			entries[key] = entry
		}
	}
	return nil
}

func (s sources) originalURL(ctx context.Context, entry issue) (string, error) {
	if entry.ID == nil {
		return "", nil
	}
	var envelope struct {
		Status *int
		Data   []struct {
			PDF string `json:"pdfFile"`
			Pic string `json:"picFile"`
		}
	}
	if err := s.data(ctx, platform+"epaper/getDaYangByEpaperId?id="+*entry.ID+"&module=ebook", &envelope); err != nil {
		return "", err
	}
	if envelope.Status == nil || *envelope.Status != 0 {
		return "", errors.New("刊物版面响应无有效状态")
	}
	var source string
	for _, page := range envelope.Data {
		if page.PDF == "" {
			continue
		}
		candidate, err := pdfAddress(page.PDF, page.Pic)
		if err != nil {
			return "", err
		}
		if source != "" && source != candidate {
			return "", errors.New("版面数据包含不同的整刊 PDF 地址")
		}
		source = candidate
	}
	return source, nil
}

func pdfAddress(pdf, picture string) (string, error) {
	invalid := errors.New("无法从版面数据确定 PDF 地址")
	base, _ := url.Parse("https://ebook.qstheory.cn/")
	relative, err := url.Parse(pdf)
	if err != nil || !strings.EqualFold(path.Ext(relative.Path), ".pdf") {
		return "", invalid
	}
	if relative.Host != "" {
		if u := checkedURL(base, pdf, true); u != nil {
			return u.String(), nil
		}
		return "", invalid
	}
	image := checkedURL(base, picture, true)
	if image == nil || relative.Scheme != "" {
		return "", invalid
	}

	// A path beginning with "ebook/" is relative to the shared image root.
	// Derive that root from the matching image directory instead of guessing
	// the CDN, its /TQMS prefix, or an issue's opaque asset directory.
	if !strings.HasPrefix(relative.Path, "/") {
		prefix, matches := strings.CutSuffix(path.Dir(image.Path), "/"+path.Dir(relative.Path))
		if !matches || path.Clean(relative.Path) != relative.Path || strings.HasPrefix(relative.Path, "../") {
			return "", invalid
		}
		relative.Path = path.Join("/", prefix, relative.Path)
		relative.RawPath = ""
	}
	return image.ResolveReference(relative).String(), nil
}

func nodes(root *html.Node, tag string) []*html.Node {
	var matches []*html.Node
	for n := range root.Descendants() {
		if n.Type == html.ElementNode && n.Data == tag {
			matches = append(matches, n)
		}
	}
	return matches
}

func attr(n *html.Node, name string) string {
	for _, item := range n.Attr {
		if item.Key == name {
			return item.Val
		}
	}
	return ""
}

func nodeText(n *html.Node) string {
	var value strings.Builder
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			value.WriteString(child.Data)
		}
	}
	return value.String()
}

func noSpaces(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, value)
}
