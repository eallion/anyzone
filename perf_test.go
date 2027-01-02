package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()

	fn()
	if err := w.Close(); err != nil {
		t.Fatalf("close pipe failed: %v", err)
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatalf("read pipe failed: %v", err)
	}
	_ = r.Close()
	return buf.String()
}

type perfLine struct {
	Name      string  `json:"name"`
	ElapsedMS float64 `json:"elapsed_ms"`
	UnixNano  int64   `json:"unix_nano"`
}

var allowedPerfMarks = map[string]bool{
	"process_start":  true,
	"ui_ready":       true,
	"domain_click":   true,
	"records_loaded": true,
	"filter_change":  true,
	"table_painted":  true,
	"line_tree_open": true,
}

func TestPerfMarkSafeAndDeterministic(t *testing.T) {
	app := &App{}

	t.Setenv("ANYZONE_PERF", "")
	out := captureStdout(t, func() {
		app.PerfMark("domain_click")
		app.MarkUIReady()
	})
	if out != "" {
		t.Fatalf("expected no output without ANYZONE_PERF=1, got %q", out)
	}

	t.Setenv("ANYZONE_PERF", "1")
	out = captureStdout(t, func() {
		app.PerfMark("domain_click")
		app.PerfMark("secret.example.test")
		app.PerfMark("1234")
		app.PerfMark("api_token=super-secret")
		app.MarkUIReady()
		app.MarkUIReady()
	})

	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected exactly 2 perf lines, got %d: %q", len(lines), out)
	}
	names := make([]string, 0, len(lines))
	for _, line := range lines {
		var parsed perfLine
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			t.Fatalf("invalid perf JSON %q: %v", line, err)
		}
		if !allowedPerfMarks[parsed.Name] {
			t.Fatalf("unexpected perf mark name %q", parsed.Name)
		}
		if parsed.ElapsedMS < 0 {
			t.Fatalf("elapsed_ms must be non-negative, got %v", parsed.ElapsedMS)
		}
		if parsed.UnixNano <= 0 {
			t.Fatalf("unix_nano must be set, got %d", parsed.UnixNano)
		}
		names = append(names, parsed.Name)
	}
	if names[0] != "domain_click" || names[1] != "ui_ready" {
		t.Fatalf("unexpected perf mark order: %v", names)
	}
	for _, forbidden := range []string{"secret.example.test", "1234", "super-secret", "api_token"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("perf output leaked %q: %s", forbidden, out)
		}
	}
}
