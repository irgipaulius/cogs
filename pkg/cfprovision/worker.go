package cfprovision

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/irgipaulius/cogs/pkg/appbuild"
	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/fileutil"
	"github.com/irgipaulius/cogs/pkg/launch"
	"github.com/irgipaulius/cogs/pkg/workerwrangler"
	"github.com/irgipaulius/cogs/pkg/wranglerexec"
)

const pagesDistRel = ".cogs/pages-dist"

// DeployWorker builds frontend and deploys the generated Worker (custom domain routes).
func DeployWorker(wsRoot, appDir, pageHost, apiHost, releaseCommit string, m launch.Manifest) (workerName string, err error) {
	app, err := appcfg.Load(appDir)
	if err != nil {
		return "", err
	}
	worker := strings.TrimSpace(app.WorkerName)
	if worker == "" {
		worker = m.PagesProject
	}
	if worker == "" {
		return "", fmt.Errorf("worker_name or pages_project required")
	}
	releaseCommit = strings.TrimSpace(releaseCommit)
	marker := filepath.Join(appDir, ".cogs", "worker-deploy-sha")
	if releaseCommit != "" {
		if b, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(b)) == releaseCommit {
			return worker, nil
		}
	}
	if err := buildWorkerUI(appDir, pageHost, apiHost, m); err != nil {
		return "", err
	}
	genDir, err := workerwrangler.WriteGenerated(appDir, worker, pageHost, pagesDistRel)
	if err != nil {
		return "", err
	}
	cmd, err := wranglerexec.Command(wsRoot, "deploy")
	if err != nil {
		return "", err
	}
	cmd.Dir = genDir
	logPath := filepath.Join(wsRoot, ".cogs", "run", "wrangler.log")
	_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	tail := &fileutil.TailBuffer{Max: 8192}
	cmd.Stdout = io.MultiWriter(logFile, tail)
	cmd.Stderr = io.MultiWriter(logFile, tail)
	if err := cmd.Run(); err != nil {
		logFile.Close()
		return "", fmt.Errorf("wrangler deploy: %w: %s (full output: %s)", err, tail.Lines(6), logPath)
	}
	_ = logFile.Close()
	wranglerexec.RotateWorkspaceLog(logPath)
	if releaseCommit != "" {
		_ = os.WriteFile(marker, []byte(releaseCommit+"\n"), 0o644)
	}
	return worker, nil
}

// buildWorkerUI builds the UI into pages-dist with the public hostnames in its env, then
// writes CoGS's config.js last: app builds commonly empty their out dir, which used to
// delete the config written before the build.
func buildWorkerUI(appDir, pageHost, apiHost string, m launch.Manifest) error {
	_ = appbuild.RestoreTrackedUIArtifacts(appDir, m.PagesDir)
	env := []string{
		"COGS_PUBLIC_API_URL=https://" + apiHost,
		"COGS_PUBLIC_PAGE_ORIGIN=https://" + pageHost,
	}
	if err := appbuild.Build(appDir, env, true); err != nil {
		return err
	}
	return appbuild.WritePageConfig(appDir, pageHost, apiHost, m)
}

func deleteWorker(wsRoot, workerName string) error {
	return wranglerTryCreate(wsRoot, "delete", workerName)
}

// DeployPlaceholderWorker deploys the Worker with a one-page "being built"
// asset and the page route, without building the app's UI on this host. Pull
// mode uses it when the host cannot build the UI (for example a dependency with
// no build for this OS): the Worker then exists for Workers Builds to attach
// to, and the first Builds run replaces the placeholder.
func DeployPlaceholderWorker(wsRoot, appDir, workerName, pageHost string) error {
	genDir, err := writePlaceholderWorker(appDir, workerName, pageHost)
	if err != nil {
		return err
	}
	cmd, err := wranglerexec.Command(wsRoot, "deploy")
	if err != nil {
		return err
	}
	cmd.Dir = genDir
	tail := &fileutil.TailBuffer{Max: 8192}
	cmd.Stdout, cmd.Stderr = tail, tail
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("wrangler deploy (placeholder): %w: %s", err, tail.Lines(6))
	}
	return nil
}

func writePlaceholderWorker(appDir, workerName, pageHost string) (genDir string, err error) {
	dir := filepath.Join(appDir, ".cogs", "placeholder-ui")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	page := "<!doctype html><meta charset=utf-8><title>Deploying</title><p>This app is being built by Workers Builds. Reload in a few minutes.</p>\n"
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(page), 0o644); err != nil {
		return "", err
	}
	return workerwrangler.WriteGenerated(appDir, workerName, pageHost, ".cogs/placeholder-ui")
}
