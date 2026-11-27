package cfprovision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/appcfg"
)

// Regression: the Builds command ran `wrangler deploy --config .cogs/generated/...`,
// a gitignored host-only file that never exists in the Workers Builds clone.
func TestPullCommandsUseOnlyCommittedFiles(t *testing.T) {
	for _, c := range []string{PullBuildCommand, PullDeployCommand} {
		if strings.Contains(c, ".cogs") {
			t.Fatalf("%q references host-only .cogs", c)
		}
	}
	if strings.Contains(PullBuildCommand, "wrangler deploy") {
		t.Fatalf("build command must not deploy: %q", PullBuildCommand)
	}
	env := PullBuildEnv("app.example.com", "api.example.com")
	if env["COGS_PUBLIC_API_URL"] != "https://api.example.com" || env["COGS_PUBLIC_PAGE_ORIGIN"] != "https://app.example.com" {
		t.Fatalf("env %v", env)
	}
}

func TestPullRootDirectory(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "cogs.workspace.json"), []byte(`{"name":"ws","apps":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(ws, ".cogs", "clones", "owner-app")
	if err := os.MkdirAll(filepath.Join(clone, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Standalone repo: the app is the repository root.
	if got := PullRootDirectory(ws, clone, appcfg.App{Name: "app", GitRepo: "owner/app"}); got != "" {
		t.Fatalf("standalone got %q", got)
	}
	// Monorepo app in the workspace checkout.
	if got := PullRootDirectory(ws, filepath.Join(ws, "apps", "web"), appcfg.App{Name: "web"}); got != "apps/web" {
		t.Fatalf("monorepo got %q", got)
	}
	// Explicit root_directory wins.
	if got := PullRootDirectory(ws, clone, appcfg.App{Name: "app", RootDirectory: "sub/dir"}); got != "sub/dir" {
		t.Fatalf("explicit got %q", got)
	}
}
