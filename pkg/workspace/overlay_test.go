package workspace

import (
	"testing"

	"github.com/irgipaulius/cogs/pkg/state"
)

// Regression: cogs up loaded installed apps once at start, so an app installed
// while it ran was neither supervised nor matched to Workers build events until
// a restart. OverlayStateApps lets it re-read state without mutating its base.
func TestOverlayStateAppsPicksUpLaterInstalls(t *testing.T) {
	root := t.TempDir()
	st, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	base := Root{Apps: []App{{Name: "admin", Path: "apps/admin"}}}

	got, err := OverlayStateApps(base, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Apps) != 1 {
		t.Fatalf("before install: %v", got.Apps)
	}

	if err := st.SetDesired(state.AppDesired{ID: "late", Present: true, AppPath: ".cogs/clones/owner-late"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDesired(state.AppDesired{ID: "gone", Present: false, AppPath: ".cogs/clones/owner-gone"}); err != nil {
		t.Fatal(err)
	}
	got, err = OverlayStateApps(base, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Apps) != 2 || got.Apps[1].Name != "late" || got.Apps[1].Path != ".cogs/clones/owner-late" {
		t.Fatalf("after install: %v", got.Apps)
	}
	if len(base.Apps) != 1 {
		t.Fatalf("base mutated: %v", base.Apps)
	}
}
