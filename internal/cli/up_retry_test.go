package cli

import (
	"testing"

	"github.com/irgipaulius/cogs/pkg/state"
)

// Regression: the periodic retry skipped apps marked for removal, so a removal
// that failed once (for example a Cloudflare error) was never retried.
func TestNeedsReconcileRetryIncludesRemovals(t *testing.T) {
	removing := state.AppView{AppDesired: state.AppDesired{ID: "demo", Present: false}}
	if !needsReconcileRetry(removing) {
		t.Fatal("failed removal must be retried")
	}
	ok := state.AppView{AppDesired: state.AppDesired{ID: "demo", Present: true}, Converged: true}
	if needsReconcileRetry(ok) {
		t.Fatal("converged app must not be retried")
	}
}
