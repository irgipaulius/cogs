package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/irgipaulius/cogs/pkg/config"
	"github.com/irgipaulius/cogs/pkg/jobs"
	"github.com/irgipaulius/cogs/pkg/session"
	"github.com/irgipaulius/cogs/pkg/sqliteopen"
)

// Regression: a background job failing on every run (goldilocks' scraper) left
// /health reporting a healthy app, so nothing outside the app log showed it.
func TestHealthReportsFailingJobAsDegraded(t *testing.T) {
	p, err := sqliteopen.Open(sqliteopen.Config{Path: filepath.Join(t.TempDir(), "h.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	tracker := &jobs.Health{}
	mux := NewMux(Deps{Config: config.App{}, DB: p.Reader, Session: &session.Manager{Secret: []byte("x")}, Jobs: tracker})

	get := func() map[string]any {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	tracker.Report("scraper", nil)
	if b := get(); b["degraded"] != false {
		t.Fatalf("healthy job: %v", b)
	}
	tracker.Report("scraper", errors.New("python: no module named _sqlite3"))
	b := get()
	if b["degraded"] != true || b["ok"] != true {
		t.Fatalf("failing job: %v", b)
	}
	js, _ := b["jobs"].([]any)
	if len(js) != 1 || js[0].(map[string]any)["last_error"] != "python: no module named _sqlite3" {
		t.Fatalf("jobs: %v", b["jobs"])
	}
}
