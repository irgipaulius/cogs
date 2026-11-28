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

func TestAddRepoBeforeFlags(t *testing.T) {
	got := repoLast([]string{"acme/maps", "--mode", "pull"})
	want := []string{"--mode", "pull", "acme/maps"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("repoLast = %v", got)
	}
}
