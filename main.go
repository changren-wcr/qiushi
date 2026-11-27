package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"sort"
	"strconv"
	"syscall"
	"time"
)

// The CLI writes exactly one result. Nested failures reuse the same error shape
// while a batch also includes the year and issue so an Agent can retry it.
type problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type failure struct {
	OK    bool    `json:"ok"`
	Year  int     `json:"year,omitempty"`
	Issue int     `json:"issue,omitempty"`
	Error problem `json:"error"`
}

type issueKey struct {
	Year  int `json:"year"`
	Issue int `json:"issue"`
}

type issue struct {
	issueKey
	Date    string  `json:"issue_date"`
	Catalog *string `json:"catalog_url"`
	Reader  *string `json:"reader_url"`
	ID      *string `json:"issue_id"`
}

type result struct {
	OK bool `json:"ok"`
	issueKey
	ID           *string `json:"issue_id"`
	Status       string  `json:"status"`
	Kind         string  `json:"pdf_kind"`
	Source       string  `json:"source_url"`
	ArticleCount *int    `json:"article_count"`
	Path         string  `json:"path"`
	Bytes        int64   `json:"bytes"`
}

type options struct {
	command string
	dir     string
	key     issueKey
	latest  bool
}

var (
	yearFlag  = regexp.MustCompile(`^[1-9][0-9]{3}$`)
	issueFlag = regexp.MustCompile(`^[0-9]{1,2}$`)
	beijing   = time.FixedZone("北京时间", 8*60*60)
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr, newSources(), time.Now()))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, src sources, now time.Time) int {
	value, code := execute(ctx, args, src, now)
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return code
}

// Separate argument parsing from execution so argument failures also return JSON
// and a test can cover the CLI without contacting either publisher.
func parseOptions(args []string) (options, error) {
	if len(args) == 0 {
		return options{}, errors.New("需要指定 list、download 或 sync")
	}
	o := options{command: args[0]}
	flags := flag.NewFlagSet(o.command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	year := flags.String("year", "", "出版年份")
	var number *string
	switch o.command {
	case "download":
		number = flags.String("issue", "", "出版期号")
		flags.BoolVar(&o.latest, "latest", false, "最新一期")
		fallthrough
	case "sync":
		flags.StringVar(&o.dir, "output-dir", ".", "输出目录")
	case "list":
	default:
		return o, fmt.Errorf("未知命令 %q", o.command)
	}
	if err := flags.Parse(args[1:]); err != nil {
		return o, err
	}
	if flags.NArg() != 0 {
		return o, errors.New("此命令只接受选项参数")
	}
	var yearSet, issueSet bool
	flags.Visit(func(f *flag.Flag) {
		yearSet = yearSet || f.Name == "year"
		issueSet = issueSet || f.Name == "issue"
	})
	if yearSet {
		if !yearFlag.MatchString(*year) {
			return o, errors.New("年份须为四位数字")
		}
		o.key.Year, _ = strconv.Atoi(*year)
	}
	if o.command != "list" && o.dir == "" {
		return o, errors.New("输出目录不能为空")
	}
	if o.command == "download" && !(o.latest && !yearSet && !issueSet) {
		if o.latest || !yearSet || !issueSet || !issueFlag.MatchString(*number) {
			return o, errors.New("请使用 --latest 或同时指定 --year 和 --issue")
		}
		o.key.Issue, _ = strconv.Atoi(*number)
		if !o.key.valid() {
			return o, errors.New("期号须在 1 至 24 之间")
		}
	}
	return o, nil
}

func (key issueKey) valid() bool {
	return key.Year >= 1000 && key.Year <= 9999 && key.Issue >= 1 && key.Issue <= 24
}

func (key issueKey) date() time.Time {
	return time.Date(key.Year, time.Month((key.Issue+1)/2), 1+15*((key.Issue+1)%2), 0, 0, 0, 0, beijing)
}

// Clamp leap day before subtracting a calendar year to preserve the inclusive
// range described by the CLI rather than letting time.Date normalize to March.
func recentRange(now time.Time) (time.Time, time.Time) {
	y, m, d := now.In(beijing).Date()
	end := time.Date(y, m, d, 0, 0, 0, 0, beijing)
	lastDay := time.Date(y-1, m+1, 0, 0, 0, 0, 0, beijing).Day()
	start := time.Date(y-1, m, min(d, lastDay), 0, 0, 0, 0, beijing)
	return start, end
}

func execute(ctx context.Context, args []string, src sources, now time.Time) (any, int) {
	o, err := parseOptions(args)
	if err != nil {
		return fail("INVALID_ARGUMENT", err), 2
	}

	if o.command == "download" && !o.latest {
		value := acquireIssue(ctx, src, o.dir, issue{issueKey: o.key}, false)
		return value, resultExit(value)
	}

	start, end := recentRange(now)
	from, to := start.Year(), end.Year()
	if o.key.Year != 0 {
		from, to = o.key.Year, o.key.Year
	} else if o.latest {
		from, to = 0, 0
	}
	issues, err := src.discover(ctx, from, to)
	if err != nil {
		return fail("SOURCE_ERROR", err), 1
	}
	if !o.latest && o.key.Year == 0 {
		selected := issues[:0]
		for _, entry := range issues {
			date := entry.date()
			if !date.Before(start) && !date.After(end) {
				selected = append(selected, entry)
			}
		}
		issues = selected
	}
	if o.command == "list" {
		return struct {
			OK     bool    `json:"ok"`
			Issues []issue `json:"issues"`
		}{true, issues}, 0
	}
	if o.latest {
		if len(issues) == 0 {
			return fail("ISSUE_NOT_FOUND", errors.New("目录中未找到期次")), 1
		}
		value := acquireIssue(ctx, src, o.dir, issues[0], true)
		return value, resultExit(value)
	}

	batch := struct {
		OK      bool  `json:"ok"`
		Results []any `json:"results"`
	}{true, make([]any, 0, len(issues))}
	for _, entry := range issues {
		value := acquireIssue(ctx, src, o.dir, entry, true)
		if item, failed := value.(failure); failed {
			item.Year, item.Issue = entry.Year, entry.Issue
			value = item
			batch.OK = false
		}
		batch.Results = append(batch.Results, value)
	}
	if !batch.OK {
		return batch, 1
	}
	return batch, 0
}

func sortedIssues(entries map[issueKey]issue) []issue {
	out := make([]issue, 0, len(entries))
	for _, entry := range entries {
		entry.Date = entry.date().Format("2006-01-02")
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Year == out[j].Year {
			return out[i].Issue > out[j].Issue
		}
		return out[i].Year > out[j].Year
	})
	return out
}

func fail(code string, err error) failure {
	return failure{Error: problem{Code: code, Message: err.Error()}}
}

func resultExit(value any) int {
	if _, failed := value.(failure); failed {
		return 1
	}
	return 0
}
