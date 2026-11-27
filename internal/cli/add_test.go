package cli

import (
	"testing"

	"github.com/irgipaulius/cogs/pkg/state"
)

func TestAddAppRecordsDesiredUnconverged(t *testing.T) {
	root := t.TempDir()
	st, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := addApp(st, root, "https://github.com/acme/maps", "", "pull", "maps", "")
	if err != nil {
		t.Fatal(err)
	}
	if id != "maps" {
		t.Fatalf("id = %q", id)
	}
	app, err := st.GetApp("maps")
	if err != nil {
		t.Fatal(err)
	}
	if !app.Present || app.Repo != "acme/maps" || app.DeployMode != "pull" || app.PageSubdomain != "maps" || app.Converged {
		t.Fatalf("app = %+v", app)
	}
	if _, err := addApp(st, root, "acme/maps", "other", "pull", "", ""); err == nil {
		t.Fatal("same repo under another name should be refused")
	}
	if _, err := addApp(st, root, "acme/x", "", "sideways", "", ""); err == nil {
		t.Fatal("bad mode should be refused")
	}
}
