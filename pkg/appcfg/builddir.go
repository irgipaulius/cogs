package appcfg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// BuildDir is the directory an app's code is built in: root_directory inside the
// app's git repository, or the app directory. The Go backend (./cmd/app) and,
// in pull mode, Workers Builds (npm run build, wrangler deploy) both run here.
func BuildDir(appDir string, app App) string {
	rel := strings.Trim(strings.TrimSpace(app.RootDirectory), "/")
	if rel == "" {
		return appDir
	}
	for d := appDir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return filepath.Join(d, filepath.FromSlash(rel))
		}
		if filepath.Dir(d) == d {
			return filepath.Join(appDir, filepath.FromSlash(rel))
		}
	}
}

// CheckGoMain reports a missing backend entry point before the build stage:
// CoGS builds `go build ./cmd/app` in BuildDir and runs it as `serve` / `migrate`.
func CheckGoMain(appDir string, app App) error {
	dir := BuildDir(appDir, app)
	where := "the app directory"
	if rel := strings.TrimSpace(app.RootDirectory); rel != "" {
		where = "root_directory " + rel
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("%s does not exist in the repository; fix root_directory in %s", where, Filename)
	}
	m, _ := filepath.Glob(filepath.Join(dir, "cmd", "app", "*.go"))
	if len(m) == 0 {
		return fmt.Errorf("CoGS builds the backend with `go build ./cmd/app` in %s, but %s has no Go files; put the API's main package there (see docs/app-authoring.md)", where, filepath.Join(dir, "cmd", "app"))
	}
	return nil
}
