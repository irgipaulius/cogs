package cftoken

import (
	"context"
	"testing"

	"github.com/irgipaulius/cogs/pkg/workspace"
)

// Regression: the deploy-queue poller used the Wrangler OAuth session, which can
// lack Queues consume, so cogs up logged "queue pull 401" and pull-mode deploys
// never fired although the workspace Builds token (used to create the queue) had
// the permission.
func TestQueueScopeUsesWorkspaceBuildsToken(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.SaveBuildsToken(dir, "builds-tok"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COGS_CF_QUEUE_API_TOKEN", "")
	t.Setenv("COGS_CF_API_TOKEN", "")
	r := Resolver{WSRoot: dir, OAuth: func() (string, error) { return "oauth-session-token", nil }}
	got, err := r.For(context.Background(), ScopeQueue)
	if err != nil {
		t.Fatal(err)
	}
	if got != "builds-tok" {
		t.Fatalf("queue scope got %q want builds-tok", got)
	}
	t.Setenv("COGS_CF_QUEUE_API_TOKEN", "env-queue-tok")
	if got, _ := r.For(context.Background(), ScopeQueue); got != "env-queue-tok" {
		t.Fatalf("queue scope got %q want env-queue-tok", got)
	}
}
