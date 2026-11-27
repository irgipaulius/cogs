package appcfg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regression guard for the documented layout rule: a missing ./cmd/app (or a
// wrong root_directory) used to surface only as a go build error.
func TestCheckGoMain(t *testing.T) {
	repo := t.TempDir()
	_ = os.Mkdir(filepath.Join(repo, ".git"), 0o755)
	app := App{Name: "demo", RootDirectory: "backend"}
	if err := CheckGoMain(repo, app); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("got %v", err)
	}
	_ = os.MkdirAll(filepath.Join(repo, "backend", "cmd", "app"), 0o755)
	if err := CheckGoMain(repo, app); err == nil || !strings.Contains(err.Error(), "go build ./cmd/app") {
		t.Fatalf("got %v", err)
	}
	_ = os.WriteFile(filepath.Join(repo, "backend", "cmd", "app", "main.go"), []byte("package main\n"), 0o644)
	if err := CheckGoMain(repo, app); err != nil {
		t.Fatal(err)
	}
	if got := BuildDir(filepath.Join(repo, "sub"), App{RootDirectory: "/backend/"}); got != filepath.Join(repo, "backend") {
		t.Fatalf("BuildDir %q", got)
	}
}
