package supervisor

import (
	"testing"

	"github.com/irgipaulius/cogs/pkg/cockpit"

	"github.com/irgipaulius/cogs/pkg/state"
)

// Regression: a converged app with a failing background job showed as ready.
func TestProvisionFromStateShowsUnhealthyApp(t *testing.T) {
	root := t.TempDir()
	st, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetDesired(state.AppDesired{ID: "demo", Present: true, AppPath: "apps/demo"})
	_ = st.SetConverged("demo", true, "")
	_ = st.SetHealth("demo", false, "job scraper failing (2 runs): boom")
	st.Close()

	ui := provisionFromState(root)["demo"]
	if ui.Status != "unhealthy" || len(ui.Reasons) != 1 || ui.Reasons[0] != "job scraper failing (2 runs): boom" {
		t.Fatalf("got %+v", ui)
	}
}

// Regression: the dashboard built its app list from deploy history, metrics and
// the registry too, so an app removed from CoGS kept a card (whose Delete then
// said "not found").
func TestDashboardAppsComeFromStateOnly(t *testing.T) {
	root := t.TempDir()
	st, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetDesired(state.AppDesired{ID: "kept", Present: true, AppPath: "apps/kept"})
	_ = st.SetDesired(state.AppDesired{ID: "leaving", Present: false, AppPath: "apps/leaving"})
	st.Close()
	if err := cockpit.RecordDeploy(root, cockpit.DeployEvent{App: "gone", Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	r := &MetricsRing{wsRoot: root}
	d := r.Dashboard(Registry{})
	if len(d.Apps) != 1 || d.Apps[0] != "kept" {
		t.Fatalf("apps %v", d.Apps)
	}
}
