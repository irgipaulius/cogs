package cli

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/state"
)

func backgroundTestApp(t *testing.T, log string) (*state.Store, string) {
	t.Helper()
	root := t.TempDir()
	st, err := state.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	dir := filepath.Join(root, "apps", "goldilocks")
	run := filepath.Join(dir, ".cogs", "run")
	_ = os.MkdirAll(run, 0o755)
	_ = os.WriteFile(filepath.Join(run, "app.log"), []byte(log), 0o644)
	_ = os.WriteFile(filepath.Join(run, "app.log.start"), []byte("0\n"), 0o644)
	if err := st.SetDesired(state.AppDesired{ID: "goldilocks", Present: true, AppPath: "apps/goldilocks"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetConverged("goldilocks", true, ""); err != nil {
		t.Fatal(err)
	}
	return st, dir
}

func requireUnhealthy(t *testing.T, st *state.Store, want string) {
	t.Helper()
	v, err := st.GetApp("goldilocks")
	if err != nil {
		t.Fatal(err)
	}
	if v.Healthy || !strings.Contains(v.HealthDetail, want) {
		t.Fatalf("healthy=%v detail=%q, want unhealthy with %q", v.Healthy, v.HealthDetail, want)
	}
	// Runtime health must not flip reconcile convergence: the next reconcile would
	// otherwise reset it and hide the failure again.
	if !v.Converged {
		t.Fatal("background job failure must not mark the app unconverged")
	}
}

func TestRecordAppBackgroundJobErrorsScraper(t *testing.T) {
	st, dir := backgroundTestApp(t, "scraper: can't open scripts/scripts/scrape_chunk.py\n")
	recordAppBackgroundJobErrors(st, "goldilocks", dir)
	requireUnhealthy(t, st, "can't open")
}

func TestRecordAppBackgroundJobExitStatus(t *testing.T) {
	st, dir := backgroundTestApp(t, "scraper: exit status 1\n")
	recordAppBackgroundJobErrors(st, "goldilocks", dir)
	requireUnhealthy(t, st, "exit status 1")
}

// Regression: goldilocks' scraper failed every run while the dashboard showed it
// Live, because only a converged flag existed and each reconcile reset it.
func TestRecordAppHealthFromJobReport(t *testing.T) {
	body := `{"ok":true,"degraded":true,"jobs":[{"name":"scraper","last_error":"No module named '_sqlite3'","failures":3}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	host, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	st, dir := backgroundTestApp(t, "")
	toml := "name = \"goldilocks\"\nbind_host = \"" + host + "\"\nport = " + port + "\n"
	if err := os.WriteFile(filepath.Join(dir, "cogs.app.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(appPIDPath(dir), []byte(strconv.Itoa(os.Getpid())), 0o644)

	recordAppHealth(st, "goldilocks", dir)
	requireUnhealthy(t, st, "job scraper failing (3 runs): No module named '_sqlite3'")

	body = `{"ok":true,"degraded":false,"jobs":[{"name":"scraper","failures":0}]}`
	recordAppHealth(st, "goldilocks", dir)
	v, _ := st.GetApp("goldilocks")
	if !v.Healthy || v.HealthDetail != "" {
		t.Fatalf("recovered job: healthy=%v detail=%q", v.Healthy, v.HealthDetail)
	}
}
