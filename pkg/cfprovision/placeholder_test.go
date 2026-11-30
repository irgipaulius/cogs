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
	raw, err := os.ReadFile(filepath.Join(app, ".cogs", "placeholder-ui", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	for _, want := range []string{
		"Demo is being built",
		"This page refreshes itself",
		`http-equiv="refresh"`,
		"prefers-reduced-motion",
		"data-cogs-placeholder",
		"<svg",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("placeholder page lacks %q", want)
		}
	}
	if strings.Contains(page, "https://") || strings.Contains(page, "http://") {
		t.Fatal("placeholder must not load external assets")
	}
	if _, err := os.Stat(filepath.Join(app, "package.json")); err == nil {
		t.Fatal("placeholder must not create a package.json")
	}
}

func TestPlaceholderDisplayName(t *testing.T) {
	cases := []struct {
		worker, host, want string
	}{
		{"cogs-demo", "demo.example.com", "Demo"},
		{"cogs-demo", "Demo.Example.COM", "Demo"},
		{"my-app", "www.example.com", "my-app"},
		{"my-app", "localhost", "my-app"},
		{"api", "", "Api"},
		{"", "", "This app"},
		{"app", "demo.example.com:443", "Demo"},
	}
	for _, tc := range cases {
		if got := placeholderDisplayName(tc.worker, tc.host); got != tc.want {
			t.Errorf("placeholderDisplayName(%q, %q) = %q, want %q", tc.worker, tc.host, got, tc.want)
		}
	}
}

func TestPlaceholderPageEscapesAppName(t *testing.T) {
	app := t.TempDir()
	if _, err := writePlaceholderWorker(app, "app", `<script>.example.com`); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(app, ".cogs", "placeholder-ui", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	if strings.Contains(page, "<script> is being built") || strings.Contains(page, "<script>.") {
		t.Fatal("unescaped host label in placeholder page")
	}
	if !strings.Contains(page, "&lt;script&gt; is being built") {
		t.Fatalf("expected escaped app name, got %s", page)
	}
}
