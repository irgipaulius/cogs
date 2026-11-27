package supervisor

import (
	"testing"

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
