package cli

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/irgipaulius/cogs/pkg/boot"
	"github.com/irgipaulius/cogs/pkg/cfqueue"
	"github.com/irgipaulius/cogs/pkg/reconcile"
	"github.com/irgipaulius/cogs/pkg/state"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

type recordingEnqueuer struct {
	mu   sync.Mutex
	got  map[string]string
	st   *state.Store
	errs []error
}

func (r *recordingEnqueuer) Enqueue(appID string, opts reconcile.Options) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got[appID] = opts.Commit
	// A reconcile reads state as soon as it starts; the store must be open.
	if _, err := r.st.ListApps(); err != nil {
		r.errs = append(r.errs, err)
	}
}

// Regression: queue-triggered reconciles ran on a state store that the queue
// poller had already closed ("sql: database is closed").
func TestDeployQueueEnqueuesOnCallerStore(t *testing.T) {
	root := t.TempDir()
	appDir := filepath.Join(root, "apps", "demo")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "name = \"demo\"\nkind = \"split\"\nworker_name = \"cogs-demo\"\ndeploy_mode = \"pull\"\ndeploy_branch = \"main\"\ngit_repo = \"owner/demo\"\n"
	if err := os.WriteFile(filepath.Join(appDir, "cogs.app.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ws := workspace.Root{Apps: []workspace.App{{Name: "demo", Path: "apps/demo"}}}
	body := []byte(`{"type":"cf.workersBuilds.worker.build.succeeded","source":{"workerName":"cogs-demo"},"payload":{"buildTriggerMetadata":{"commitHash":"abc123","branch":"main"}}}`)
	rec := &recordingEnqueuer{got: map[string]string{}, st: st}

	acks := handleDeployQueueMessages(root, ws, st, rec, []cfqueue.Message{{LeaseID: "L1", Body: body}})

	if rec.got["demo"] != "abc123" {
		t.Fatalf("enqueued %v, want demo@abc123", rec.got)
	}
	if len(rec.errs) > 0 {
		t.Fatalf("store unusable during enqueue: %v", rec.errs)
	}
	if _, err := st.ListApps(); err != nil {
		t.Fatalf("store closed after handling queue: %v", err)
	}
	if len(acks) != 1 || acks[0] != "L1" {
		t.Fatalf("acks %v", acks)
	}
}

func TestDeployQueueWithoutStoreLeavesMessages(t *testing.T) {
	t.Setenv("COGS_DEPLOY_QUEUE_ID", "q1")
	// Must return before any network call when there is no store to deliver to.
	pullDeployQueueOnce(t.TempDir(), workspace.Root{}, nil, nil)
}

// Regression: the queue id was read from cogs-up.env only when cogs up started,
// so after the first pull app was installed from the admin no build event was
// polled until cogs up was restarted.
func TestDeployQueueIDPicksUpLaterSetup(t *testing.T) {
	root := t.TempDir()
	t.Setenv("COGS_DEPLOY_QUEUE_ID", "")
	t.Setenv("COGS_CF_QUEUE_ID", "")
	if got := deployQueueID(root); got != "" {
		t.Fatalf("before setup: %q", got)
	}
	if err := boot.WriteUpEnv(root, map[string]string{"COGS_DEPLOY_QUEUE_ID": "q-123"}); err != nil {
		t.Fatal(err)
	}
	if got := deployQueueID(root); got != "q-123" {
		t.Fatalf("after setup: %q want q-123", got)
	}
}
