package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type receipt struct {
	Result result
	SHA256 string
}

type outputStore struct {
	dir   string
	state string
}

func (key issueKey) stem() string {
	return fmt.Sprintf("qiushi-%04d-%02d", key.Year, key.Issue)
}

func (store outputStore) paths(key issueKey, kind string) (string, string) {
	name := key.stem()
	if kind == "generated" {
		name += "-generated"
	}
	return filepath.Join(store.dir, name+".pdf"), filepath.Join(store.state, name+".json")
}

// A per-issue OS lock serializes the cache check and publication across CLI
// processes. Unlike a lock directory, the lock is released after interruption.
func (store outputStore) lock(ctx context.Context, key issueKey) (*os.File, error) {
	if err := os.MkdirAll(store.state, 0755); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(store.state, key.stem()+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		// Both platforms use a nonblocking attempt so the same cancellation
		// and retry loop applies on Windows as well as on Unix.
		acquired, err := tryIssueLock(lock)
		if err != nil {
			lock.Close()
			return nil, err
		}
		if acquired {
			return lock, nil
		}
		select {
		case <-ctx.Done():
			lock.Close()
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func acquireIssue(ctx context.Context, src sources, dir string, entry issue, resolved bool) any {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fail("OUTPUT_ERROR", err)
	}
	store := outputStore{dir: abs, state: filepath.Join(abs, ".qiushi")}
	lock, err := store.lock(ctx, entry.issueKey)
	if err != nil {
		return fail("OUTPUT_ERROR", err)
	}
	defer lock.Close()
	if err := ctx.Err(); err != nil {
		return fail("SOURCE_ERROR", err)
	}

	// A proven local original is sufficient for an explicit issue request.
	// A generated copy is checked only after the original lookup so it can
	// be supplemented if the publisher later posts the source PDF.
	if value, found := store.existing(entry.issueKey, "original"); found {
		return value
	}
	if !resolved {
		entries, err := src.discover(ctx, entry.Year, entry.Year)
		if err != nil {
			return fail("SOURCE_ERROR", err)
		}
		matched := false
		for _, candidate := range entries {
			if candidate.issueKey == entry.issueKey {
				entry, matched = candidate, true
				break
			}
		}
		if !matched {
			return fail("ISSUE_NOT_FOUND", fmt.Errorf("未找到 %d 年第 %d 期", entry.Year, entry.Issue))
		}
	}

	source, err := src.originalURL(ctx, entry)
	if err != nil {
		return fail("SOURCE_ERROR", err)
	}
	value := result{OK: true, issueKey: entry.issueKey, ID: entry.ID, Status: "saved"}
	if source != "" {
		response, err := src.get(ctx, source)
		if err != nil {
			return fail("DOWNLOAD_FAILED", err)
		}
		defer response.Body.Close()
		switch response.StatusCode {
		case http.StatusOK:
			value.Kind, value.Source = "original", source
			return store.save(value, "DOWNLOAD_FAILED", func(f *os.File) (*int, error) {
				written, err := io.Copy(f, response.Body)
				if err == nil && response.ContentLength >= 0 && written != response.ContentLength {
					err = io.ErrUnexpectedEOF
				}
				return nil, err
			})
		case http.StatusNotFound, http.StatusGone:
			response.Body.Close()
		default:
			return fail("DOWNLOAD_FAILED", fmt.Errorf("原版 PDF: HTTP %d", response.StatusCode))
		}
	}

	if cached, found := store.existing(entry.issueKey, "generated"); found {
		return cached
	}
	if entry.Catalog == nil {
		return fail("PDF_UNAVAILABLE", errors.New("未找到原版 PDF 或当期文章目录"))
	}
	value.Kind, value.Source = "generated", *entry.Catalog
	return store.save(value, "GENERATION_FAILED", func(file *os.File) (*int, error) {
		count, err := src.generate(ctx, entry, file)
		return &count, err
	})
}

func (store outputStore) existing(key issueKey, kind string) (any, bool) {
	pdfPath, receiptPath := store.paths(key, kind)
	info, err := os.Lstat(pdfPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false
	}
	if err != nil {
		return fail("OUTPUT_ERROR", err), true
	}
	conflict := fail("OUTPUT_CONFLICT", fmt.Errorf("同名文件无法通过校验: %s", pdfPath))
	if !info.Mode().IsRegular() {
		return conflict, true
	}
	record, err := os.Open(receiptPath)
	if errors.Is(err, os.ErrNotExist) {
		return conflict, true
	}
	if err != nil {
		return fail("OUTPUT_ERROR", err), true
	}
	defer record.Close()
	var saved receipt
	if err := json.NewDecoder(io.LimitReader(record, 64<<10)).Decode(&saved); err != nil ||
		saved.Result.issueKey != key || saved.Result.Kind != kind || !saved.Result.OK ||
		saved.Result.Bytes != info.Size() || saved.Result.Source == "" {
		return conflict, true
	}
	file, err := os.Open(pdfPath)
	if err != nil {
		return fail("OUTPUT_ERROR", err), true
	}
	defer file.Close()
	digest, err := pdfFingerprint(file)
	if err != nil || digest != saved.SHA256 {
		return conflict, true
	}
	saved.Result.Status, saved.Result.Path = "skipped", pdfPath
	return saved.Result, true
}

func (store outputStore) save(value result, buildCode string, build func(*os.File) (*int, error)) any {
	pdfPath, recordPath := store.paths(value.issueKey, value.Kind)
	temp, err := os.CreateTemp(store.dir, ".qiushi-pdf-*")
	if err != nil {
		return fail("OUTPUT_ERROR", err)
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	value.ArticleCount, err = build(temp)
	if err != nil {
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			return fail("OUTPUT_ERROR", err)
		}
		return fail(buildCode, err)
	}
	digest, err := pdfFingerprint(temp)
	if err != nil {
		return fail(buildCode, err)
	}
	info, err := temp.Stat()
	if err != nil {
		return fail("OUTPUT_ERROR", err)
	}
	value.Path, value.Bytes = pdfPath, info.Size()
	if err := temp.Sync(); err != nil {
		return fail("OUTPUT_ERROR", err)
	}
	if err := temp.Close(); err != nil {
		return fail("OUTPUT_ERROR", err)
	}

	// Publish the receipt first, then link the completed PDF into place
	// without overwriting. An interruption before that final link leaves no
	// final PDF and the next run can replace the orphaned receipt.
	if err := saveReceipt(store.state, recordPath, receipt{value, digest}); err != nil {
		return fail("OUTPUT_ERROR", err)
	}
	if err := os.Link(temp.Name(), pdfPath); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fail("OUTPUT_CONFLICT", fmt.Errorf("同名文件已存在: %s", pdfPath))
		}
		return fail("OUTPUT_ERROR", err)
	}
	return value
}

func saveReceipt(dir, final string, record receipt) error {
	temp, err := os.CreateTemp(dir, ".receipt-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if err := json.NewEncoder(temp).Encode(record); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), final)
}

// Require a PDF signature and hash exactly the bytes written, using constant
// memory even for multi-megabyte original issues.
func pdfFingerprint(file *os.File) (string, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	var header [5]byte
	if _, err := io.ReadFull(file, header[:]); err != nil || string(header[:]) != "%PDF-" {
		return "", errors.New("文件缺少有效 PDF 文件头")
	}
	hash := sha256.New()
	hash.Write(header[:])
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
