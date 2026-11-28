package cfprovision

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/boot"
	"github.com/irgipaulius/cogs/pkg/cfbuilds"
	"github.com/irgipaulius/cogs/pkg/ghcli"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

// DeployQueueName is the Cloudflare Queue that carries Workers Builds events to cogs up.
const DeployQueueName = "cogs-deploys"

// Pull-mode Workers Builds commands. Builds runs on a fresh clone of the repo, so they
// may only use committed files: the app's root `npm run build` writes the UI (public
// hostnames arrive as build variables) and `wrangler deploy` uses the committed
// wrangler.toml.
const (
	PullBuildCommand  = "npm run build"
	PullDeployCommand = "npx wrangler deploy"
)

// PullBuilds describes one pull-mode app for Workers Builds setup.
type PullBuilds struct {
	WSRoot    string
	AppDir    string
	App       appcfg.App
	PageHost  string
	APIHost   string
	AccountID string
	Log       io.Writer
}

// PullBuildEnv are the build-time variables Workers Builds passes to `npm run build`.
func PullBuildEnv(pageHost, apiHost string) map[string]string {
	return map[string]string{
		"COGS_PUBLIC_API_URL":     "https://" + strings.TrimPrefix(strings.TrimSpace(apiHost), "https://"),
		"COGS_PUBLIC_PAGE_ORIGIN": "https://" + strings.TrimPrefix(strings.TrimSpace(pageHost), "https://"),
	}
}

// PullRootDirectory is the app's path inside its git repository ("" = repository root).
func PullRootDirectory(wsRoot, appDir string, app appcfg.App) string {
	if d := strings.TrimSpace(app.RootDirectory); d != "" {
		return filepath.ToSlash(d)
	}
	gitRoot := workspace.GitRootForApp(wsRoot, app.Name, app.GitRepo)
	rel, err := filepath.Rel(gitRoot, appDir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel)
}

var wranglerNameRE = regexp.MustCompile(`^\s*name\s*=\s*"([^"]*)"`)

// wranglerWorkerName reads the top-level name from wrangler.toml.
func wranglerWorkerName(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "[") {
			break
		}
		if m := wranglerNameRE.FindStringSubmatch(line); m != nil {
			return m[1], nil
		}
	}
	return "", nil
}

// CheckPullApp validates what Workers Builds needs from a pull-mode app before any
// API call. Builds clones the repository and runs `npm run build` and
// `npx wrangler deploy` in root_directory, so that directory must hold a
// package.json with a build script and a wrangler.toml for this app's Worker.
func CheckPullApp(appDir string, app appcfg.App, pageHost, apiHost string) error {
	if pageHost == "" || apiHost == "" {
		return fmt.Errorf("pull mode needs page and api hostnames: set zone, page_subdomain and api_subdomain in %s", appcfg.Filename)
	}
	if strings.TrimSpace(app.GitRepo) == "" {
		return fmt.Errorf("pull mode needs git_repo = \"owner/name\" in %s", appcfg.Filename)
	}
	dir := appcfg.BuildDir(appDir, app)
	where := "the app directory"
	if rel := strings.TrimSpace(app.RootDirectory); rel != "" {
		where = "root_directory " + rel
	}
	worker := strings.TrimSpace(app.WorkerName)
	if worker == "" {
		worker = strings.TrimSpace(app.PagesProject)
	}
	wpath := filepath.Join(dir, "wrangler.toml")
	name, err := wranglerWorkerName(wpath)
	if err != nil {
		return fmt.Errorf("pull mode: Workers Builds runs `%s` in %s, which has no wrangler.toml. Commit one there with name = %q, a custom_domain route for %s and an [assets] directory (see docs/app-authoring.md)", PullDeployCommand, where, worker, pageHost)
	}
	if worker != "" && name != worker {
		return fmt.Errorf("pull mode: %s names Worker %q but %s has worker_name = %q; Workers Builds would deploy a different Worker. Use a wrangler.toml for this app in %s with name = %q", wpath, name, appcfg.Filename, worker, where, worker)
	}
	if err := checkPageRoute(wpath, pageHost); err != nil {
		return err
	}
	if err := checkBuildScript(filepath.Join(dir, "package.json")); err != nil {
		return fmt.Errorf("pull mode: Workers Builds runs `%s` in %s: %v", PullBuildCommand, where, err)
	}
	if lock := parentLockfile(dir); lock != "" {
		return fmt.Errorf("pull mode: %s makes Workers Builds run `npm ci` in %s, which has no package-lock.json. Commit one there (`npm install --package-lock-only`)", lock, where)
	}
	return nil
}

// parentLockfile returns a package-lock.json above dir (up to the git root) when dir
// has none. Workers Builds picks npm ci from it and then fails in dir.
func parentLockfile(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, "package-lock.json")); err == nil {
		return ""
	}
	for d := filepath.Dir(dir); ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "package-lock.json")); err == nil {
			return filepath.Join(d, "package-lock.json")
		}
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil || filepath.Dir(d) == d {
			return ""
		}
	}
}

var routePatternRE = regexp.MustCompile(`^\s*pattern\s*=\s*"([^"]*)"`)

// checkPageRoute: Workers Builds deploys the committed wrangler.toml, so its
// custom-domain route decides where the UI is served.
func checkPageRoute(wpath, pageHost string) error {
	b, err := os.ReadFile(wpath)
	if err != nil {
		return err
	}
	var got []string
	for _, line := range strings.Split(string(b), "\n") {
		if m := routePatternRE.FindStringSubmatch(line); m != nil {
			got = append(got, m[1])
			if strings.EqualFold(m[1], pageHost) {
				return nil
			}
		}
	}
	if len(got) == 0 {
		return fmt.Errorf("pull mode: %s has no route for %s; add\n[[routes]]\npattern = %q\ncustom_domain = true", wpath, pageHost, pageHost)
	}
	return fmt.Errorf("pull mode: %s routes %s, but page_subdomain and zone in %s give %s; make them match", wpath, strings.Join(got, ", "), appcfg.Filename, pageHost)
}

func checkBuildScript(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("no package.json there; commit one with a \"build\" script (it may only write config, e.g. \"node -e 0\")")
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(b, &pkg); err != nil {
		return fmt.Errorf("package.json: %v", err)
	}
	if strings.TrimSpace(pkg.Scripts["build"]) == "" {
		return fmt.Errorf("package.json has no \"build\" script")
	}
	return nil
}

// SetupPullBuilds connects the app's Worker to its repository with Workers Builds and
// wires build events to the deploy queue cogs up polls. Safe to call repeatedly.
func SetupPullBuilds(ctx context.Context, in PullBuilds) error {
	app := in.App
	if app.DeployMode != appcfg.DeployPull {
		return nil
	}
	if err := CheckPullApp(in.AppDir, app, in.PageHost, in.APIHost); err != nil {
		return err
	}
	repoFull := strings.TrimSpace(app.GitRepo)
	worker := strings.TrimSpace(app.WorkerName)
	if worker == "" {
		worker = app.PagesProject
	}
	if worker == "" {
		return fmt.Errorf("worker_name or pages_project required")
	}
	creds, err := ResolvePullCredentials(ctx, in.WSRoot, in.AccountID)
	if err != nil {
		return err
	}
	client := cfbuilds.Client{AccountID: in.AccountID, Token: creds.APIToken}

	tag, err := client.WorkerScriptTag(worker)
	created := false
	if err != nil {
		// Builds needs a script to attach to. The real UI is never built on this host.
		logf(in.Log, "worker %s missing — placeholder page until the first Workers Build", worker)
		if err := DeployPlaceholderWorker(in.WSRoot, in.AppDir, worker, in.PageHost); err != nil {
			return fmt.Errorf("placeholder Worker deploy: %w", err)
		}
		created = true
		tag, err = client.WorkerScriptTag(worker)
	}
	if err != nil {
		return fmt.Errorf("worker %q: %w", worker, err)
	}

	ids, err := ghcli.LookupRepoIdentity(ctx, repoFull)
	if err != nil {
		return fmt.Errorf("github repo %s: %w", repoFull, err)
	}
	changed, err := client.ConnectWorker(tag, cfbuilds.GitRepository{
		ProviderAccountID:   ids.OwnerID,
		ProviderAccountName: ids.Owner,
		RepoID:              ids.RepoID,
		RepoName:            ids.Name,
		Branch:              app.DeployBranch,
	}, cfbuilds.Settings{
		BuildCommand:   PullBuildCommand,
		DeployCommand:  PullDeployCommand,
		RootDirectory:  PullRootDirectory(in.WSRoot, in.AppDir, app),
		BuildTokenUUID: creds.BuildTokenUUID,
		Env:            PullBuildEnv(in.PageHost, in.APIHost),
	})
	if err != nil {
		if cfbuilds.IsGitHubAppError(err) {
			return fmt.Errorf("%w\n%s", err, cfbuilds.GitHubAppMissingHint)
		}
		return err
	}
	if changed {
		logf(in.Log, "workers builds: %s builds %s@%s", worker, repoFull, app.DeployBranch)
	}

	queueID, err := client.EnsureDeployQueue(DeployQueueName)
	if err != nil {
		return fmt.Errorf("deploy queue: %w", err)
	}
	if err := client.EnsureHTTPPullConsumer(queueID); err != nil {
		return fmt.Errorf("queue HTTP pull consumer: %w", err)
	}
	if err := client.EnsureBuildEventSubscription(queueID, worker); err != nil {
		return fmt.Errorf("build event subscription: %w", err)
	}
	if err := boot.WriteUpEnv(in.WSRoot, map[string]string{"COGS_DEPLOY_QUEUE_ID": queueID}); err != nil {
		return fmt.Errorf("write %s: %w", boot.UpEnvPath(in.WSRoot), err)
	}
	if created {
		// The real UI comes from Workers Builds, never from this host. Build once now
		// instead of waiting for the next push. A failure only delays the page.
		if err := client.StartBuild(tag, app.DeployBranch); err != nil {
			logf(in.Log, "first Workers Build not started (%v); the next push builds the page", err)
		} else {
			logf(in.Log, "first Workers Build of %s started", app.DeployBranch)
		}
	}
	return nil
}
