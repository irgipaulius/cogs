package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/adminstore"
)

// Regression: deleting an app CoGS had already removed answered 404 "app not
// found" and left the stale card with no way to clear it.
func TestRemoveUnknownAppIsIdempotent(t *testing.T) {
	s := &Server{WorkspaceRoot: t.TempDir()}
	req := httptest.NewRequest(http.MethodPost, "/api/apps/gone/remove", nil)
	req.SetPathValue("name", "gone")
	rec := httptest.NewRecorder()
	s.handleAppRemoveReconcile(rec, req, &adminstore.EffectiveUser{IsRoot: true})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "already removed") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
