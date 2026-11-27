package cfprovision

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/boot"
	"github.com/irgipaulius/cogs/pkg/cfbuilds"
	"github.com/irgipaulius/cogs/pkg/cftoken"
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
	// DeployInitialUI deploys the Worker once when it does not exist yet, so Builds has
	// a script tag to attach to.
	DeployInitialUI func() error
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

// CheckPullApp validates what Workers Builds needs from a pull-mode app before any API call.
func CheckPullApp(appDir string, app appcfg.App, pageHost, apiHost string) error {
	if pageHost == "" || apiHost == "" {
		return fmt.Errorf("pull mode needs page and api hostnames (zone/subdomains in %s)", appcfg.Filename)
	}
	if _, err := os.Stat(filepath.Join(appDir, "wrangler.toml")); err != nil {
		return fmt.Errorf("pull mode needs a committed wrangler.toml (worker name, custom domain route, [assets]) next to %s — Workers Builds deploys from the repo", appcfg.Filename)
	}
	if strings.TrimSpace(app.GitRepo) == "" {
		return fmt.Errorf("pull mode needs git_repo in %s", appcfg.Filename)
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
	r := cftoken.Resolver{WSRoot: in.WSRoot}
	token, err := r.For(ctx, cftoken.ScopeBuilds)
	if err != nil {
		return err
	}
	client := cfbuilds.Client{AccountID: in.AccountID, Token: token}

	tag, err := client.WorkerScriptTag(worker)
	if err != nil && in.DeployInitialUI != nil {
		logf(in.Log, "worker %s missing — initial UI deploy", worker)
		if err := in.DeployInitialUI(); err != nil {
			return fmt.Errorf("initial Worker deploy: %w", err)
		}
		tag, err = client.WorkerScriptTag(worker)
	}
	if err != nil {
		return fmt.Errorf("worker %q: %w", worker, err)
	}

	ids, err := ghcli.LookupRepoIdentity(ctx, repoFull)
	if err != nil {
		return fmt.Errorf("github repo %s: %w", repoFull, err)
	}
	tokens, err := client.BuildTokens()
	if err != nil {
		return fmt.Errorf("builds tokens: %w", err)
	}
	buildToken, err := cfbuilds.PickBuildToken(tokens, workspace.BuildTokenChoice(in.WSRoot))
	if err != nil {
		return err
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
		BuildTokenUUID: buildToken,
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
	return nil
}
