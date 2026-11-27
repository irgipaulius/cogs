package cfprovision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regression: the first pull-mode Worker deploy required building the UI on the
// host ("initial Worker deploy: npm install: exit status 1" when a dependency had
// no build for the host OS). The fallback deploys a static placeholder that needs
// no npm at all.
func TestPlaceholderWorkerNeedsNoBuild(t *testing.T) {
	app := t.TempDir()
	gen, err := writePlaceholderWorker(app, "cogs-demo", "demo.example.com")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(filepath.Join(gen, "wrangler.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`name = "cogs-demo"`, `pattern = "demo.example.com"`, "placeholder-ui"} {
		if !strings.Contains(string(cfg), want) {
			t.Fatalf("config lacks %q:\n%s", want, cfg)
		}
	}
	if _, err := os.Stat(filepath.Join(app, ".cogs", "placeholder-ui", "index.html")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(app, "package.json")); err == nil {
		t.Fatal("placeholder must not create a package.json")
	}
}
