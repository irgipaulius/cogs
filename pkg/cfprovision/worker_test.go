package cfprovision

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/appbuild"
	"github.com/irgipaulius/cogs/pkg/launch"
)

// Regression: config.js was written into pages-dist before the UI build, and builds
// that empty their out dir (vite emptyOutDir) deleted it, so the deployed UI had no
// API base.
func TestBuildWorkerUIKeepsPageConfig(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm not installed")
	}
	appDir := t.TempDir()
	script := `node -e "const fs=require('fs'),d=process.env.COGS_VITE_OUT_DIR;fs.rmSync(d,{recursive:true,force:true});fs.mkdirSync(d,{recursive:true});fs.writeFileSync(d+'/index.html','api='+process.env.COGS_PUBLIC_API_URL)"`
	pkg := `{"name":"ui","private":true,"scripts":{"build":` + strconvQuote(script) + `}}`
	if err := os.WriteFile(filepath.Join(appDir, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := buildWorkerUI(appDir, "app.example.com", "api.example.com", launch.Manifest{Name: "app"}); err != nil {
		t.Fatal(err)
	}
	dist := appbuild.PagesDistDir(appDir)
	cfg, err := os.ReadFile(filepath.Join(dist, "config.js"))
	if err != nil {
		t.Fatalf("config.js missing after build: %v", err)
	}
	if !strings.Contains(string(cfg), `apiBase: "https://api.example.com"`) {
		t.Fatalf("config.js = %s", cfg)
	}
	idx, _ := os.ReadFile(filepath.Join(dist, "index.html"))
	if string(idx) != "api=https://api.example.com" {
		t.Fatalf("UI build did not get COGS_PUBLIC_API_URL: %q", idx)
	}
}

func strconvQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}
