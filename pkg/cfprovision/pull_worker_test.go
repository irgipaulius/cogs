package cfprovision

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/state"
)

// Regression: the reconcile worker stage returned nil for every pull-mode app, so an
// app installed from the admin dashboard never got a Worker or a Builds connection
// and its page hostname stayed dark.
func TestEnsureWorkerPullModeIsNotSkipped(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "cogs.workspace.json"), []byte(`{"name":"ws","apps":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	appDir := filepath.Join(ws, ".cogs", "clones", "owner-app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	toml := `name = "app"
kind = "split"
zone = "example.com"
page_subdomain = "app"
api_subdomain = "app-api"
port = 18999
worker_name = "cogs-app"
deploy_mode = "pull"
git_repo = "owner/app"
`
	if err := os.WriteFile(filepath.Join(appDir, "cogs.app.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := state.Open(ws)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := state.AppView{AppDesired: state.AppDesired{ID: "app", Present: true, Repo: "owner/app", DeployMode: "pull", Zone: "example.com", PageSubdomain: "app"}}
	// No wrangler.toml committed: the pull stage must now run and report it.
	err = EnsureWorker(context.Background(), Config{}, st, app, appDir)
	if err == nil || !strings.Contains(err.Error(), "wrangler.toml") {
		t.Fatalf("pull-mode worker stage err = %v, want wrangler.toml requirement", err)
	}
}
