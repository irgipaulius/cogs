package reconcile

import (
	"github.com/irgipaulius/cogs/pkg/appcfg"
	"github.com/irgipaulius/cogs/pkg/state"
)

// applyManifestDesired copies repo-owned fields from cogs.app.toml onto the
// host's desired state. Zone, page subdomain and git repo stay host overrides.
// Combined apps have no separate API hostname, so that claim is cleared.
func applyManifestDesired(d state.AppDesired, cfg appcfg.App) state.AppDesired {
	if cfg.DeployMode != "" {
		d.DeployMode = cfg.DeployMode
	}
	if cfg.Kind == "combined" {
		d.APISubdomain = ""
	}
	return d
}
