package supervisor

import (
	"sort"

	"github.com/irgipaulius/cogs/pkg/cockpit"
	"github.com/irgipaulius/cogs/pkg/state"
)

// ProvisionUI mirrors legacy provision.State for the admin dashboard.
type ProvisionUI struct {
	Ready   bool     `json:"ready"`
	Status  string   `json:"status"`
	Reasons []string `json:"reasons,omitempty"`
}

// DashboardState is the slow-changing part of the admin dashboard: deploys,
// databases and provisioning. Live numbers travel as MetricsSample events.
type DashboardState struct {
	// Apps is the app list the dashboard shows: the apps in CoGS state, the
	// only source of truth. Deploy history, metrics and the registry may still
	// mention a removed app and must not bring its card back.
	Apps         []string                   `json:"apps"`
	DeployMeta   map[string]cockpit.AppMeta `json:"deploy_meta"`
	DeployEvents []cockpit.DeployEvent      `json:"deploy_events"`
	Registry     Registry                   `json:"registry"`
	Provision    map[string]ProvisionUI     `json:"provision"`
}

// Dashboard loads the current DashboardState.
func (r *MetricsRing) Dashboard(reg Registry) DashboardState {
	meta, events := loadDeployMeta(r.wsRoot)
	enrichDeployMetaFromLaunch(r.wsRoot, r.ws, meta)
	prov := provisionFromState(r.wsRoot)
	return DashboardState{
		Apps:         appsFromProvision(prov),
		DeployMeta:   meta,
		DeployEvents: events,
		Registry:     reg,
		Provision:    prov,
	}
}

func appsFromProvision(prov map[string]ProvisionUI) []string {
	apps := make([]string, 0, len(prov))
	for id := range prov {
		apps = append(apps, id)
	}
	sort.Strings(apps)
	return apps
}

func provisionFromState(wsRoot string) map[string]ProvisionUI {
	out := map[string]ProvisionUI{}
	st, err := state.Open(wsRoot)
	if err != nil {
		return out
	}
	defer st.Close()
	apps, err := st.ListApps()
	if err != nil {
		return out
	}
	for _, a := range apps {
		if !a.Present {
			continue
		}
		ui := ProvisionUI{Ready: a.Converged, Status: "ready"}
		if !a.Converged {
			ui.Status = "incomplete"
			if a.LastError != "" {
				ui.Reasons = []string{a.LastError}
			} else if a.ReconcileStatus == "running" && a.CurrentStage != "" {
				ui.Reasons = []string{"Reconciling: " + a.CurrentStage}
			} else {
				ui.Reasons = []string{"Reconcile pending"}
			}
		}
		if a.CurrentCommit != "" && a.LastGoodCommit != "" && a.CurrentCommit == a.LastGoodCommit && !a.Converged && a.LastError != "" {
			ui.Reasons = []string{a.LastError}
		}
		if a.Converged && !a.Healthy {
			ui.Status = "unhealthy"
			ui.Reasons = []string{a.HealthDetail}
		}
		out[a.ID] = ui
	}
	return out
}
