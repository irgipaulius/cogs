package cockpit

import "testing"

// Regression: a removed app's "Deploy succeeded" summary stayed in
// deployments.json and reappeared on a re-added app with the same name.
func TestForgetAppDropsMeta(t *testing.T) {
	root := t.TempDir()
	_ = RecordDeploy(root, DeployEvent{App: "demo", Status: "succeeded"})
	_ = RecordDeploy(root, DeployEvent{App: "other", Status: "succeeded"})
	if err := ForgetApp(root, "demo"); err != nil {
		t.Fatal(err)
	}
	df, _ := LoadDeployments(root)
	if _, ok := df.Meta["demo"]; ok {
		t.Fatal("demo meta kept")
	}
	if _, ok := df.Meta["other"]; !ok {
		t.Fatal("other meta lost")
	}
	if err := ForgetApp(root, "missing"); err != nil {
		t.Fatal(err)
	}
}
