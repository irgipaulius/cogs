package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/adminstore"
	"github.com/irgipaulius/cogs/pkg/cockpit"
)

// Regression: deleting an app CoGS had already removed answered 404 "app not
// found" and left the stale card with no way to clear it.
func TestRemoveUnknownAppIsIdempotent(t *testing.T) {
	root := t.TempDir()
	_ = cockpit.RecordDeploy(root, cockpit.DeployEvent{App: "gone", Status: "succeeded"})
	s := &Server{WorkspaceRoot: root}
	req := httptest.NewRequest(http.MethodPost, "/api/apps/gone/remove", nil)
	req.SetPathValue("name", "gone")
	rec := httptest.NewRecorder()
	s.handleAppRemoveReconcile(rec, req, &adminstore.EffectiveUser{IsRoot: true})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "already removed") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if df, _ := cockpit.LoadDeployments(root); df.Meta["gone"].App != "" {
		t.Fatal("stale deploy summary kept")
	}
}
