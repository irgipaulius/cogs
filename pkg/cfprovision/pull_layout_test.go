package cfprovision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/appcfg"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Regression: a pull app whose root_directory had no wrangler.toml/package.json,
// next to a repo-root wrangler.toml for a different Worker, passed validate and
// only failed later inside the host npm build of the wrong package.
func TestCheckPullAppChecksTheBuildsRoot(t *testing.T) {
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "wrangler.toml"), "name = \"other-worker\"\n")
	writeFile(t, filepath.Join(repo, "package.json"), `{"scripts":{"build":"x"}}`)
	writeFile(t, filepath.Join(repo, "backend", "go.mod"), "module x\n")
	app := appcfg.App{Name: "demo", GitRepo: "owner/demo", WorkerName: "cogs-demo", RootDirectory: "backend", DeployMode: appcfg.DeployPull}
	check := func(want string) {
		t.Helper()
		err := CheckPullApp(repo, app, "demo.example.com", "demo-api.example.com")
		if want == "" {
			if err != nil {
				t.Fatalf("unexpected: %v", err)
			}
			return
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("want %q, got %v", want, err)
		}
	}
	check("root_directory backend, which has no wrangler.toml")
	writeFile(t, filepath.Join(repo, "backend", "wrangler.toml"), "name = \"other-worker\"\n[assets]\nname = \"no\"\n")
	check(`names Worker "other-worker" but cogs.app.toml has worker_name = "cogs-demo"`)
	writeFile(t, filepath.Join(repo, "backend", "wrangler.toml"), "name = \"cogs-demo\"\n")
	check("has no route for demo.example.com")
	writeFile(t, filepath.Join(repo, "backend", "wrangler.toml"), "name = \"cogs-demo\"\n[[routes]]\npattern = \"old.example.com\"\n")
	check("routes old.example.com, but page_subdomain and zone")
	writeFile(t, filepath.Join(repo, "backend", "wrangler.toml"), "name = \"cogs-demo\"\n[[routes]]\npattern = \"demo.example.com\"\ncustom_domain = true\n")
	check("no package.json there")
	writeFile(t, filepath.Join(repo, "backend", "package.json"), `{"scripts":{}}`)
	check(`no "build" script`)
	writeFile(t, filepath.Join(repo, "backend", "package.json"), `{"scripts":{"build":"node -e 0"}}`)
	check("")
	// Regression: a repo-root package-lock.json made Workers Builds run npm ci in
	// backend/, which had no lockfile, so every build failed at install.
	writeFile(t, filepath.Join(repo, "package-lock.json"), `{"lockfileVersion":3}`)
	check("run `npm ci` in root_directory backend, which has no package-lock.json")
	writeFile(t, filepath.Join(repo, "backend", "package-lock.json"), `{"lockfileVersion":3}`)
	check("")
}
