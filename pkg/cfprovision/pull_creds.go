package cfprovision

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/cfbuilds"
	"github.com/irgipaulius/cogs/pkg/cftoken"
	"github.com/irgipaulius/cogs/pkg/launch"
	"github.com/irgipaulius/cogs/pkg/state"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

// PullBuildsTokenHint says how to give CoGS the Cloudflare API token pull mode needs.
const PullBuildsTokenHint = "pull mode needs a user Cloudflare API token with Workers Builds Configuration: Edit, Workers Scripts: Read, Queues: Edit and Event Subscriptions: Edit (Wrangler's login has no Workers Builds scope) — save it with `cogs cf builds token` (reads stdin) or set COGS_CF_BUILDS_API_TOKEN"

// PullCredentials are what Workers Builds setup authenticates and deploys with.
type PullCredentials struct {
	APIToken       string // Cloudflare API token for the Builds, Queues and Event Subscriptions APIs
	BuildTokenUUID string // Workers Builds build token the builds deploy with
}

// ResolvePullCredentials finds the Builds API token and the build token for this
// workspace and checks the API token works. Errors say how to fix the setup.
func ResolvePullCredentials(ctx context.Context, wsRoot, accountID string) (PullCredentials, error) {
	return resolvePullCredentials(ctx, wsRoot, accountID, "")
}

func resolvePullCredentials(ctx context.Context, wsRoot, accountID, baseURL string) (PullCredentials, error) {
	r := cftoken.Resolver{WSRoot: wsRoot}
	token, err := r.For(ctx, cftoken.ScopeBuilds)
	if err != nil {
		return PullCredentials{}, fmt.Errorf("%w — %s", err, PullBuildsTokenHint)
	}
	client := cfbuilds.Client{AccountID: accountID, Token: token, BaseURL: baseURL}
	tokens, err := client.BuildTokens()
	if err != nil {
		var apiErr *cfbuilds.APIError
		if errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden) {
			return PullCredentials{}, fmt.Errorf("Cloudflare rejected the Workers Builds API token (HTTP %d) — %s", apiErr.Status, PullBuildsTokenHint)
		}
		return PullCredentials{}, fmt.Errorf("builds tokens: %w", err)
	}
	uuid, err := cfbuilds.PickBuildToken(tokens, workspace.BuildTokenChoice(wsRoot))
	if err != nil {
		return PullCredentials{}, err
	}
	return PullCredentials{APIToken: token, BuildTokenUUID: uuid}, nil
}

// PreflightPull checks a pull-mode app's repo layout and Cloudflare credentials
// before reconcile creates any resource, so a fresh install fails at validate with
// the fix instead of half-provisioned at the worker stage. No-op for push apps.
func PreflightPull(ctx context.Context, cfg Config, st *state.Store, app state.AppView, appDir string) error {
	appCfg, err := appcfg.Load(appDir)
	if err != nil || appCfg.DeployMode != appcfg.DeployPull {
		return err
	}
	m, err := launch.Load(appDir)
	if err != nil {
		return err
	}
	pageHost, apiHost := Hosts(app, m)
	if err := CheckPullApp(appDir, appCfg, pageHost, apiHost); err != nil {
		return err
	}
	if cfg.Client == nil {
		return nil
	}
	accountID, err := cfg.Client.AccountID(ctx)
	if err != nil {
		return err
	}
	_, err = ResolvePullCredentials(ctx, st.WSRoot(), accountID)
	return err
}
