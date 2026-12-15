package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type config struct {
	dbPath    string
	pages     int
	sqliteBin string
	notifyURL string
	timeout   time.Duration
	quiet     bool
}

func parseFlags(args []string) (config, error) {
	cfg := config{sqliteBin: "sqlite3", timeout: 20 * time.Second}
	fs := flag.NewFlagSet("vac", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.sqliteBin, "sqlite", cfg.sqliteBin, "path to sqlite3")
	fs.IntVar(&cfg.pages, "pages", 200, "pages to reclaim")
	fs.StringVar(&cfg.notifyURL, "notify", "", "HTTP endpoint for JSON report")
	fs.DurationVar(&cfg.timeout, "timeout", cfg.timeout, "per-command timeout")
	fs.BoolVar(&cfg.quiet, "quiet", false, "suppress text summary")
	fs.Usage = func() {}

	var dbPath string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		dbPath = args[0]
		args = args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if dbPath == "" {
		if fs.NArg() != 1 {
			return config{}, fmt.Errorf("usage: vac <app.db> [flags]")
		}
		dbPath = fs.Arg(0)
	} else if fs.NArg() != 0 {
		return config{}, fmt.Errorf("usage: vac <app.db> [flags]")
	}
	cfg.dbPath = dbPath
	if cfg.pages < 1 {
		return config{}, fmt.Errorf("--pages must be at least 1")
	}
	if cfg.timeout <= 0 {
		return config{}, fmt.Errorf("--timeout must be positive")
	}
	if cfg.notifyURL != "" {
		if err := validateNotifyURL(cfg.notifyURL); err != nil {
			return config{}, err
		}
	}
	return cfg, nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cfg, err := parseFlags(args)
	if err != nil {
		fmt.Fprintln(stderr, "vac:", err)
		return 2
	}
	client := &http.Client{Timeout: cfg.timeout}
	rep, err := vacuum(cfg)
	if err != nil {
		fmt.Fprintln(stderr, "vac:", err)
		return 1
	}
	if !cfg.quiet {
		fmt.Fprintf(stdout, "pages before=%d free_before=%d pages_after=%d free_after=%d reclaimed=%d\n",
			rep.Before.PageCount, rep.Before.FreeList, rep.After.PageCount, rep.After.FreeList, rep.Reclaimed)
	}
	if cfg.notifyURL != "" {
		if err := postReport(client, cfg.notifyURL, rep); err != nil {
			fmt.Fprintln(stderr, "vac: notify:", err)
			return 1
		}
	}
	return 0
}
