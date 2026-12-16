package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseSQLiteInt(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"42\n", 42, true},
		{" 7 \n1\n", 7, true},
		{"", 0, false},
		{"nope", 0, false},
	}
	for _, tc := range cases {
		got, err := parseSQLiteInt(tc.in)
		if tc.ok && err != nil {
			t.Fatalf("parseSQLiteInt(%q): %v", tc.in, err)
		}
		if !tc.ok && err == nil {
			t.Fatalf("parseSQLiteInt(%q): expected error", tc.in)
		}
		if got != tc.want {
			t.Fatalf("parseSQLiteInt(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestBuildVacuumScript(t *testing.T) {
	got := buildVacuumScript(200)
	want := "PRAGMA incremental_vacuum(200);\nPRAGMA wal_checkpoint(TRUNCATE);\n"
	if got != want {
		t.Fatalf("script = %q, want %q", got, want)
	}
}

func TestValidateNotifyURL(t *testing.T) {
	good := []string{"http://127.0.0.1:8080/report", "https://hooks.internal/vac"}
	for _, raw := range good {
		if err := validateNotifyURL(raw); err != nil {
			t.Fatalf("validateNotifyURL(%q): %v", raw, err)
		}
	}
	bad := []string{"", "ftp://x/y", "http://", "not a url"}
	for _, raw := range bad {
		if err := validateNotifyURL(raw); err == nil {
			t.Fatalf("validateNotifyURL(%q): expected error", raw)
		}
	}
}

func TestParseFlags(t *testing.T) {
	cfg, err := parseFlags([]string{"app.db", "--pages", "50", "--notify", "http://127.0.0.1:9/hook"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.dbPath != "app.db" || cfg.pages != 50 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if _, err := parseFlags([]string{"--pages", "0", "app.db"}); err == nil {
		t.Fatal("expected zero pages to fail")
	}
	if _, err := parseFlags(nil); err == nil {
		t.Fatal("expected missing database to fail")
	}
}

func TestPostReport(t *testing.T) {
	var got report
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type = %q", r.Header.Get("Content-Type"))
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	rep := report{Database: "app.db", PagesRequested: 200, Reclaimed: 3}
	if err := postReport(srv.Client(), srv.URL, rep); err != nil {
		t.Fatal(err)
	}
	if got.Database != "app.db" || got.Reclaimed != 3 {
		t.Fatalf("unexpected report: %+v", got)
	}
}

func TestRunRejectsMissingDatabase(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 2 {
		t.Fatalf("run exit = %d, want 2", code)
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected stdout: %q", out.String())
	}
}
