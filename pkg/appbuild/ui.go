package appbuild

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/irgipaulius/cogs/pkg/fileutil"
)

const defaultFrontendDir = "frontend"

// Build runs npm install (when needed) and npm run build for frontend/ or project root package.json.
func Build(projectDir string, extraEnv []string, quick bool) error {
	frontDir := filepath.Join(projectDir, defaultFrontendDir)
	pkg := filepath.Join(frontDir, "package.json")
	buildDir := projectDir
	if _, err := os.Stat(pkg); err != nil {
		pkg = filepath.Join(projectDir, "package.json")
		buildDir = projectDir
	} else {
		buildDir = frontDir
	}
	if _, err := os.Stat(pkg); err != nil {
		return nil
	}
	if _, err := exec.LookPath("npm"); err != nil {
		return fmt.Errorf("npm not found — install Node.js to build UI in %s", buildDir)
	}
	nodeModules := filepath.Join(buildDir, "node_modules")
	if !quick || nodeModulesMissing(nodeModules) {
		if err := npm(buildDir, extraEnv, "install"); err != nil {
			return fmt.Errorf("npm install: %w", err)
		}
	}
	staging := PagesDistDir(projectDir)
	env := append(extraEnv, "COGS_VITE_OUT_DIR="+staging)
	if err := npm(buildDir, env, "run", "build"); err != nil {
		return fmt.Errorf("npm run build: %w", err)
	}
	return nil
}

func nodeModulesMissing(dir string) bool {
	_, err := os.Stat(dir)
	return err != nil
}

// npm runs npm in dir. Output still streams to stdout/stderr (cogs up's log);
// on failure the error quotes its last lines, so the dashboard shows why.
func npm(dir string, extraEnv []string, args ...string) error {
	cmd := exec.Command("npm", args...)
	cmd.Dir = dir
	cmd.Env = NpmEnv(extraEnv)
	tail := &fileutil.TailBuffer{Max: 8192}
	cmd.Stdout = io.MultiWriter(os.Stdout, tail)
	cmd.Stderr = io.MultiWriter(os.Stderr, tail)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w in %s: %s", err, dir, npmErrorSummary(tail))
	}
	return nil
}

// npmErrorSummary prefers npm's own "npm error" lines that say what failed.
func npmErrorSummary(t *fileutil.TailBuffer) string {
	all := t.Lines(200)
	var picked []string
	for _, l := range strings.Split(all, " | ") {
		if strings.HasPrefix(l, "npm error Error:") || strings.HasPrefix(l, "npm error path") || strings.HasPrefix(l, "npm error command sh") || strings.HasPrefix(l, "npm ERR!") {
			picked = append(picked, strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(l, "npm error"), "npm ERR!")))
		}
	}
	if len(picked) > 0 {
		if len(picked) > 4 {
			picked = picked[:4]
		}
		return strings.Join(picked, " | ")
	}
	return t.Lines(6)
}
