package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/html"
)

// The fixture intercepts only public URL shapes used by the real client. This
// keeps CLI, parsing, rendering and disk behavior covered without live traffic.
type fixture struct {
	mu    sync.Mutex
	hits  map[string]int
	files map[string]fixtureResponse
}

type fixtureResponse struct {
	code int
	body string
}

func (f *fixture) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := r.URL.Host + r.URL.RequestURI()
	f.hits[key]++
	value, present := f.files[key]
	if !present {
		value = fixtureResponse{404, "missing"}
	}
	return &http.Response{
		Request: r, StatusCode: value.code,
		Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}},
		Body:   io.NopCloser(strings.NewReader(value.body)), ContentLength: int64(len(value.body)),
	}, nil
}

func (f *fixture) set(path string, code int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[path] = fixtureResponse{code, body}
}

const (
	shelfFixture  = "www.founderfx.cn/web/ebook/mobile/getAlbumById?id=99"
	layoutFixture = "www.founderfx.cn/web/ebook/epaper/getDaYangByEpaperId?id=7&module=ebook"
	originalAsset = "img2.founderfx.cn/TQMS/ebook/run/ebook.pdf"
	chartFixture  = "www.qstheory.cn/chart.png"
	coverFixture  = "www.qstheory.cn/cover.png"
)

func newFixture(t *testing.T) (*fixture, sources) {
	t.Helper()
	f := &fixture{hits: make(map[string]int), files: make(map[string]fixtureResponse)}
	f.set("www.qstheory.cn/qs/mulu.htm", 200, `<a href="/old.htm">2022年</a><a href="/year.htm">2026年</a>`)
	f.set("www.qstheory.cn/old.htm", 200, `<a href="/old24.htm">《求是》2022年第24期</a>`)
	f.set("www.qstheory.cn/year.htm", 200, `<a href="/seven.htm">《求是》2026年第7期</a><a href="/eight.htm"><strong>《求是》2026年第8期</strong></a>`)
	f.set("www.qstheory.cn/", 200, `<a href="https://ebook.qstheory.cn/elecPublish/bookshelfdetail?id=99">数字刊</a>`)
	f.set(shelfFixture, 200, `{"code":0,"data":{"ebookList":[{"id":7,"title":"《求是》2026年第7期"}]}}`)
	f.set(layoutFixture, 200, `{"status":0,"data":[{"pdfFile":"ebook/run/ebook.pdf","picFile":"//img2.founderfx.cn/TQMS/ebook/run/1.jpg"}]}`)
	// The cover links back to the annual index, but remains an image in the
	// output and must not count as an article.
	f.set("www.qstheory.cn/eight.htm", 200, `<div class="clipboard_text"><div class="highlight"><a href="/old.htm"><img src="/cover.png"></a><p><a href="/article.htm">标题</a> / 作者</p><a href="/article.htm#again">同文</a><a href="/picture.htm">统计图表</a></div></div>`)
	f.set("www.qstheory.cn/article.htm", 200, `<h1>标题</h1><div id="detailContent"><p>中文正文</p></div><a href="/article_1.htm">下一页</a>`)
	f.set("www.qstheory.cn/article_1.htm", 200, `<div id="detailContent"><p>下一页文字</p></div>`)
	f.set("www.qstheory.cn/picture.htm", 200, `<h1>统计图表</h1><div id="detailContent"><img src="/chart.png"></div>`)
	img := image.NewRGBA(image.Rect(0, 0, 400, 1800))
	img.Set(0, 0, color.Black)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	f.set(chartFixture, 200, data.String())
	f.set(coverFixture, 200, data.String())

	// Use the actual PDF writer for the publisher fixture as well, allowing
	// the test to verify that the original is saved byte-for-byte.
	var original bytes.Buffer
	src := sources{client: &http.Client{Transport: f}}
	key := issueKey{2026, 8}
	catalog := "https://www.qstheory.cn/eight.htm"
	if _, err := src.generate(context.Background(), issue{issueKey: key, Catalog: &catalog}, &original); err != nil {
		t.Fatal(err)
	}
	f.set(originalAsset, 200, original.String())
	f.hits = make(map[string]int)
	return f, src
}

// A publisher missing-page response must produce an issue, while an unknown
// page layout must still fail instead of silently omitting article content.
func TestGenerateMissingArticle(t *testing.T) {
	f, src := newFixture(t)
	catalog := "https://www.qstheory.cn/eight.htm"
	entry := issue{issueKey: issueKey{2026, 8}, Catalog: &catalog}
	f.set("www.qstheory.cn/article.htm", 200, `<title>找不到页面了</title>`)
	var output bytes.Buffer
	if count, err := src.generate(context.Background(), entry, &output); err != nil || count != 2 || output.Len() == 0 {
		t.Fatalf("missing page: count=%d bytes=%d err=%v", count, output.Len(), err)
	}
	f.set("www.qstheory.cn/article.htm", 200, `<title>未知页面</title>`)
	if _, err := src.generate(context.Background(), entry, &bytes.Buffer{}); err == nil {
		t.Fatal("unknown page layout must fail")
	}
}

func call(t *testing.T, src sources, args ...string) (map[string]json.RawMessage, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr, src, time.Date(2026, 11, 27, 0, 0, 0, 0, beijing))
	var decoded map[string]json.RawMessage
	if strings.Count(stdout.String(), "\n") != 1 || json.Unmarshal(stdout.Bytes(), &decoded) != nil || stderr.Len() != 0 {
		t.Fatalf("invalid response: %s stderr=%s", &stdout, &stderr)
	}
	return decoded, code
}

func requireField(t *testing.T, response map[string]json.RawMessage, name, expected string) {
	t.Helper()
	if actual := string(response[name]); actual != expected {
		t.Fatalf("%s = %s, want %s; response=%s", name, actual, expected, response)
	}
}

func TestArgumentsAndRecentRange(t *testing.T) {
	for _, args := range [][]string{
		{}, {"list", "--json"}, {"download", "https://example.com"},
		{"download", "--year", "2026", "--issue", "25"}, {"download", "--latest", "--year", "2026"},
		{"sync", "--year", ""}, {"download", "--year", "2026", "--issue", "0x8"},
	} {
		response, code := call(t, sources{}, args...)
		if code != 2 || !strings.Contains(string(response["error"]), "INVALID_ARGUMENT") {
			t.Fatalf("%v: %d %s", args, code, response)
		}
	}
	start, _ := recentRange(time.Date(2024, 2, 29, 1, 0, 0, 0, time.UTC))
	if start.Format("2006-01-02") != "2023-02-28" {
		t.Fatal(start)
	}
}

func TestDiscoveryAndOriginalAddress(t *testing.T) {
	f, src := newFixture(t)
	response, code := call(t, src, "list", "--year", "2026")
	var issues []issue
	if code != 0 || json.Unmarshal(response["issues"], &issues) != nil || len(issues) != 2 ||
		issues[0].Issue != 8 || issues[0].Reader != nil || issues[1].ID == nil || issues[1].Date != "2026-04-01" {
		t.Fatal(response, code)
	}
	address, err := src.originalURL(context.Background(), issues[1])
	if err != nil || address != "https://"+originalAsset {
		t.Fatal(address, err)
	}
	for _, inputs := range [][2]string{{"../ebook.pdf", "//img2.founderfx.cn/TQMS/ebook/run/1.jpg"}, {"ebook/different/ebook.pdf", "//img2.founderfx.cn/TQMS/ebook/run/1.jpg"}, {"https://evil.test/ebook.pdf", ""}} {
		if _, err := pdfAddress(inputs[0], inputs[1]); err == nil {
			t.Fatalf("accepted invalid PDF source %v", inputs)
		}
	}
	f.set(shelfFixture, 500, "")
	if response, code := call(t, src, "list"); code != 1 || !strings.Contains(string(response["error"]), "SOURCE_ERROR") {
		t.Fatal(response, code)
	}
}

func TestIncrementalSyncAndUpgrade(t *testing.T) {
	f, src := newFixture(t)
	dir := t.TempDir()
	args := []string{"sync", "--output-dir", dir, "--year", "2026"}

	// One issue fails generation; the following original still saves, and
	// the next sync retries only the missing result.
	f.set(chartFixture, 503, "")
	response, code := call(t, src, args...)
	if code != 1 || !strings.Contains(string(response["results"]), "GENERATION_FAILED") || f.hits[originalAsset] != 1 {
		t.Fatal(response, code, f.hits)
	}
	if _, err := os.Stat(filepath.Join(dir, "qiushi-2026-08-generated.pdf")); !os.IsNotExist(err) {
		t.Fatalf("partial result published: %v", err)
	}
	rescue, _ := newFixture(t)
	f.files[chartFixture] = rescue.files[chartFixture]
	response, code = call(t, src, args...)
	if code != 0 || f.hits[originalAsset] != 1 || f.hits[coverFixture] != 2 || !strings.Contains(string(response["results"]), `"article_count":2`) ||
		f.hits["www.qstheory.cn/article_1.htm"] != 2 {
		t.Fatal(response, code, f.hits)
	}
	response, code = call(t, src, "download", "--output-dir", dir, "--latest")
	if code != 0 || f.hits[chartFixture] != 2 {
		t.Fatal(response, code, f.hits)
	}
	requireField(t, response, "status", `"skipped"`)

	// A newly published original is preferred without deleting or replacing
	// the generated version, and repeat requests can reuse it offline.
	f.set(shelfFixture, 200, `{"code":0,"data":{"ebookList":[{"id":8,"title":"《求是》2026年第8期"}]}}`)
	f.set(strings.Replace(layoutFixture, "id=7", "id=8", 1), 200, f.files[layoutFixture].body)
	exact := []string{"download", "--output-dir", dir, "--year", "2026", "--issue", "08"}
	response, code = call(t, src, exact...)
	if code != 0 || f.hits[originalAsset] != 2 {
		t.Fatal(response, code, f.hits)
	}
	requireField(t, response, "pdf_kind", `"original"`)
	requireField(t, response, "status", `"saved"`)
	pdf := filepath.Join(dir, "qiushi-2026-08.pdf")
	data, err := os.ReadFile(pdf)
	if err != nil || string(data) != f.files[originalAsset].body {
		t.Fatalf("original changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "qiushi-2026-08-generated.pdf")); err != nil {
		t.Fatal(err)
	}
	response, code = call(t, sources{}, exact...)
	if code != 0 {
		t.Fatal(response, code)
	}
	requireField(t, response, "status", `"skipped"`)
	data[len(data)-1] ^= 1
	if err := os.WriteFile(pdf, data, 0600); err != nil {
		t.Fatal(err)
	}
	response, code = call(t, sources{}, exact...)
	if code != 1 || !strings.Contains(string(response["error"]), "OUTPUT_CONFLICT") {
		t.Fatal(response, code)
	}
}

func TestOriginalPreferredOrMissing(t *testing.T) {
	for _, test := range []struct {
		status int
		kind   string
	}{
		{http.StatusOK, "original"},
		{http.StatusNotFound, "generated"},
		{http.StatusGone, "generated"},
	} {
		t.Run(fmt.Sprint(test.status), func(t *testing.T) {
			f, src := newFixture(t)
			// Use the same 2026 issue and let the original file's response
			// alone decide whether the fallback reads the article directory.
			f.set(shelfFixture, 200, `{"code":0,"data":{"ebookList":[{"id":8,"title":"《求是》2026年第8期"}]}}`)
			f.set(strings.Replace(layoutFixture, "id=7", "id=8", 1), 200, f.files[layoutFixture].body)
			f.set(originalAsset, test.status, f.files[originalAsset].body)
			response, code := call(t, src, "download", "--year", "2026", "--issue", "8", "--output-dir", t.TempDir())
			if code != 0 || f.hits[originalAsset] != 1 {
				t.Fatal(response, code, f.hits)
			}
			requireField(t, response, "pdf_kind", fmt.Sprintf("%q", test.kind))
			if checkedCatalog := f.hits["www.qstheory.cn/eight.htm"] > 0; checkedCatalog != (test.kind == "generated") {
				t.Fatal(f.hits)
			}
		})
	}
}

func TestBodyParagraphIndentation(t *testing.T) {
	// Whitespace in pasted editorial HTML should not control the amount
	// of indentation. A line break is still part of the same paragraph.
	doc, err := html.Parse(strings.NewReader(`<div id="detailContent"><h3>标题</h3>
<p>　　正文首行<br>正文续行</p><p>下一段</p>
<p style="text-align: center;">居中说明</p><figure><figcaption><p>图注</p></figcaption></figure>
<table><tr><td><p>数据</p></td></tr></table></div>`))
	if err != nil {
		t.Fatal(err)
	}
	base := &url.URL{Scheme: "https", Host: "www.qstheory.cn"}
	blocks, err := bodyBlocks(articleBody(doc), base)
	want := []block{
		{text: "标题"}, {text: "正文首行", indent: true}, {text: "正文续行"},
		{text: "下一段", indent: true}, {text: "居中说明"}, {text: "图注"}, {text: "数据"},
	}
	if err != nil || len(blocks) != len(want) {
		t.Fatalf("blocks = %#v, error = %v", blocks, err)
	}
	for i, expected := range want {
		if blocks[i] != expected {
			t.Errorf("block %d = %#v, want %#v", i, blocks[i], expected)
		}
	}
}

// Each supported OS must release the lock on close and honor cancellation
// while a second download is blocked. Test without accessing the network.
func TestIssueLockCancellationAndReuse(t *testing.T) {
	store := outputStore{state: t.TempDir()}
	key := issueKey{2026, 7}
	first, err := store.lock(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	second, err := store.lock(ctx, key)
	first.Close()
	if second != nil || err != context.Canceled {
		t.Fatalf("contended lock: got %v, %v", second, err)
	}
	// A bounded wait also catches an OS adapter that leaks its lock.
	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	again, err := store.lock(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
}

func TestConcurrentOriginalAndTransientFailure(t *testing.T) {
	f, src := newFixture(t)
	dir := t.TempDir()
	key := issueKey{2026, 7}
	id := "7"
	catalog := "https://www.qstheory.cn/seven.htm"
	entry := issue{issueKey: key, ID: &id, Catalog: &catalog}
	f.set(originalAsset, 503, "")
	value := acquireIssue(context.Background(), src, dir, entry, true)
	if failed, ok := value.(failure); !ok || failed.Error.Code != "DOWNLOAD_FAILED" || f.hits["www.qstheory.cn/seven.htm"] != 0 {
		t.Fatal(value, f.hits)
	}

	rescue, _ := newFixture(t)
	f.files[originalAsset] = rescue.files[originalAsset]
	out := make(chan any, 2)
	for range 2 {
		go func() { out <- acquireIssue(context.Background(), src, dir, entry, true) }()
	}
	states := make(map[string]bool)
	for range 2 {
		value, ok := (<-out).(result)
		if !ok {
			t.Fatal("concurrent download failed")
		}
		states[value.Status] = true
	}
	if f.hits[originalAsset] != 2 || !states["saved"] || !states["skipped"] {
		t.Fatal(fmt.Sprint(f.hits), states)
	}
}
