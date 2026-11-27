package reconcile

import (
	"bytes"
	"context"
	"testing"

	"github.com/irgipaulius/cogs/pkg/state"
)

func TestStageRecordsLastError(t *testing.T) {
	root := t.TempDir()
	st, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetDesired(state.AppDesired{ID: "todo", Present: true}); err != nil {
		t.Fatal(err)
	}
	runID, err := st.BeginRun("todo", "")
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	err = stage(st, "todo", runID, "cf_resources", &log, func() error {
		return errAuth
	})
	if err == nil {
		t.Fatal("expected error")
	}
	app, _ := st.GetApp("todo")
	if app.LastError == "" {
		t.Fatal("expected last_error on stage failure")
	}
	_ = context.Background()
}

var errAuth = &stageErr{msg: "Authentication error [code: 10000]"}

type stageErr struct{ msg string }

func (e *stageErr) Error() string { return e.msg }

// Regression: a failing stage wrote nothing to the reconcile log (only
// "=== worker ===", then the next stage's "no migrations to run"), and joined
// soft-stage errors did not say which stage failed.
func TestStageLogsFailureWithStageName(t *testing.T) {
	st, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetDesired(state.AppDesired{ID: "demo", Present: true})
	runID, _ := st.BeginRun("demo", "")
	var log bytes.Buffer
	err = stage(st, "demo", runID, "worker", &log, func() error { return errAuth })
	if err == nil || err.Error() != "worker: Authentication error [code: 10000]" {
		t.Fatalf("err %v", err)
	}
	if !bytes.Contains(log.Bytes(), []byte("FAILED: worker: Authentication error")) {
		t.Fatalf("log %q", log.String())
	}
	app, _ := st.GetApp("demo")
	if app.LastError != "worker: Authentication error [code: 10000]" {
		t.Fatalf("last_error %q", app.LastError)
	}
}
