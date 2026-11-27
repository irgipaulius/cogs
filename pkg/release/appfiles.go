package release

import (
	"os"
	"path/filepath"
)

// AppFilesDir is the directory next to a release binary holding the app's
// committed files (scripts, assets, cogs.app.toml) at that release's commit.
const AppFilesDir = "app"

// AppFilesPath is the app-files snapshot of a commit's release.
func AppFilesPath(wsRoot, appID, commit string) string {
	return filepath.Join(commitDir(wsRoot, appID, commit), AppFilesDir)
}

// AppFile resolves rel (a path relative to the app directory) for the running
// binary: inside its release's app-files snapshot when it has one, so files the
// app reads at runtime match the code that was deployed; otherwise rel as is
// (go run, tests, push-mode builds in the app directory).
func AppFile(rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	exe, err := os.Executable()
	if err != nil {
		return rel
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	p := filepath.Join(filepath.Dir(exe), AppFilesDir, rel)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return rel
}
