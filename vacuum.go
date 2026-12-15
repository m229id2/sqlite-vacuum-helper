package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type pageStats struct {
	PageCount int64 `json:"page_count"`
	FreeList  int64 `json:"freelist_count"`
	PageSize  int64 `json:"page_size"`
}

type report struct {
	Database       string    `json:"database"`
	PagesRequested int       `json:"pages_requested"`
	Before         pageStats `json:"before"`
	After          pageStats `json:"after"`
	Reclaimed      int64     `json:"reclaimed"`
	ElapsedMS      int64     `json:"elapsed_ms"`
}

func validateNotifyURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid notify URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("notify URL must use http or https")
	}
	if u.Host == "" {
		return errors.New("notify URL needs a host")
	}
	return nil
}

func parseSQLiteInt(text string) (int64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, errors.New("empty sqlite output")
	}
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = strings.TrimSpace(text[:i])
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %q: %w", text, err)
	}
	return n, nil
}

func queryInt(ctx context.Context, bin, db, pragma string, timeout time.Duration) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, db, pragma)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("%s failed: %v: %s", pragma, err, strings.TrimSpace(stderr.String()))
	}
	n, err := parseSQLiteInt(string(out))
	if err != nil {
		return 0, fmt.Errorf("%s: %w", pragma, err)
	}
	return n, nil
}

func readStats(ctx context.Context, bin, db string, timeout time.Duration) (pageStats, error) {
	pc, err := queryInt(ctx, bin, db, "PRAGMA page_count;", timeout)
	if err != nil {
		return pageStats{}, err
	}
	fl, err := queryInt(ctx, bin, db, "PRAGMA freelist_count;", timeout)
	if err != nil {
		return pageStats{}, err
	}
	ps, err := queryInt(ctx, bin, db, "PRAGMA page_size;", timeout)
	if err != nil {
		return pageStats{}, err
	}
	return pageStats{PageCount: pc, FreeList: fl, PageSize: ps}, nil
}

func buildVacuumScript(pages int) string {
	return fmt.Sprintf("PRAGMA incremental_vacuum(%d);\nPRAGMA wal_checkpoint(TRUNCATE);\n", pages)
}

func vacuum(cfg config) (report, error) {
	start := time.Now()
	before, err := readStats(context.Background(), cfg.sqliteBin, cfg.dbPath, cfg.timeout)
	if err != nil {
		return report{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, cfg.sqliteBin, cfg.dbPath)
	cmd.Stdin = strings.NewReader(buildVacuumScript(cfg.pages))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return report{}, fmt.Errorf("incremental_vacuum failed: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	after, err := readStats(context.Background(), cfg.sqliteBin, cfg.dbPath, cfg.timeout)
	if err != nil {
		return report{}, err
	}
	reclaimed := before.FreeList - after.FreeList
	if reclaimed < 0 {
		reclaimed = 0
	}
	return report{
		Database:       cfg.dbPath,
		PagesRequested: cfg.pages,
		Before:         before,
		After:          after,
		Reclaimed:      reclaimed,
		ElapsedMS:      time.Since(start).Milliseconds(),
	}, nil
}

func postReport(client *http.Client, endpoint string, rep report) error {
	body, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("notify endpoint returned %s", resp.Status)
	}
	return nil
}
