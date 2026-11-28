package cockpit

import "testing"

// Regression: a failed Workers build left "Workers build failed" on the app card
// after later deploys succeeded, because success never cleared last_error.
func TestSuccessfulDeployClearsLastError(t *testing.T) {
	ws := t.TempDir()
	if err := RecordDeploy(ws, DeployEvent{App: "a", Action: "pull_build", Status: "failed", Detail: "Workers build failed"}); err != nil {
		t.Fatal(err)
	}
	if err := RecordDeploy(ws, DeployEvent{App: "a", Action: "reconcile", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	df, _ := LoadDeployments(ws)
	if df.Meta["a"].LastError != "Workers build failed" {
		t.Fatalf("running must keep the error until the outcome is known: %+v", df.Meta["a"])
	}
	if err := RecordDeploy(ws, DeployEvent{App: "a", Action: "reconcile", Status: "succeeded"}); err != nil {
		t.Fatal(err)
	}
	df, _ = LoadDeployments(ws)
	if m := df.Meta["a"]; m.LastError != "" || m.LastStatus != "succeeded" {
		t.Fatalf("meta = %+v", m)
	}
}
