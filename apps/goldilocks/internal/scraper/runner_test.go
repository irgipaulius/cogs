package scraper

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/jobs"
)

func fakePython(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "python")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func appWithScript(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "scripts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, DefaultScript), []byte("# stub\n"), 0o644)
	return root
}

// Regression: a missing python or script made a run return nil, so the
// scraper looked fine while it never ran.
func TestRunOnceReportsMissingScriptAndPython(t *testing.T) {
	r := &Runner{AppRoot: t.TempDir(), DBPath: "data/g.db"}
	r.defaults()
	if err := r.RunOnce(context.Background()); err == nil || !strings.Contains(err.Error(), "scraper script") {
		t.Fatalf("missing script: %v", err)
	}
	r = &Runner{AppRoot: appWithScript(t), DBPath: "data/g.db"}
	r.defaults()
	t.Setenv("COGS_PYTHON", filepath.Join(t.TempDir(), "no-python"))
	if err := r.RunOnce(context.Background()); err == nil {
		t.Fatal("missing python reported as success")
	}
}

// Regression: the script runs in scripts/, so relative ./data paths opened a
// different (new, empty) database and data directory.
func TestRunOncePassesAbsolutePaths(t *testing.T) {
	root := appWithScript(t)
	argsFile := filepath.Join(t.TempDir(), "args")
	t.Setenv("COGS_PYTHON", fakePython(t, `echo "$@" > `+argsFile+"\necho 'scrape: band 1..2 tiles=0 cells=0'\n"))
	r := &Runner{AppRoot: root, DBPath: "./data/goldilocks.db", TCPath: "./tc"}
	r.defaults()
	if err := r.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(argsFile)
	want := "--db " + filepath.Join(root, "data/goldilocks.db") + " --tc " + filepath.Join(root, "tc")
	if !strings.Contains(string(b), want) {
		t.Fatalf("args %q, want %q", b, want)
	}
}

// Regression: failures were only logged; the error a run returns (and Start reports
// to job health) carries the script's own message.
func TestRunFailureCarriesScriptError(t *testing.T) {
	t.Setenv("COGS_PYTHON", fakePython(t, "echo \"ModuleNotFoundError: No module named '_sqlite3'\" >&2\nexit 1\n"))
	h := &jobs.Health{}
	r := &Runner{AppRoot: appWithScript(t), DBPath: "g.db", Health: h}
	r.defaults()
	err := r.RunOnce(context.Background())
	h.Report(JobName, err)
	s := h.Snapshot()
	if len(s) != 1 || !s[0].Failing() || !strings.Contains(s[0].LastError, "_sqlite3") {
		t.Fatalf("snapshot %+v", s)
	}
}
