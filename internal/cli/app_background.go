package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/irgipaulius/cogs/pkg/state"
)

var bgJobFailRE = regexp.MustCompile(`(?i)(exit status [1-9][0-9]*|can't open|no such file|failed|error)`)

var appJobHealthClient = &http.Client{Timeout: 2 * time.Second}

// appJobHealth is the part of a CoGS app's /health body that reports background jobs.
type appJobHealth struct {
	Degraded bool `json:"degraded"`
	Jobs     []struct {
		Name      string `json:"name"`
		LastError string `json:"last_error"`
		Failures  int    `json:"failures"`
		Stale     bool   `json:"stale"`
	} `json:"jobs"`
}

// probeAppJobHealth reads /health; ok is false when the app did not answer with JSON.
func probeAppJobHealth(url string) (appJobHealth, bool) {
	var h appJobHealth
	if url == "" {
		return h, false
	}
	resp, err := appJobHealthClient.Get(url)
	if err != nil {
		return h, false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return h, false
	}
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		return h, false
	}
	return h, true
}

func (h appJobHealth) detail() string {
	var parts []string
	for _, j := range h.Jobs {
		switch {
		case j.Failures > 0:
			parts = append(parts, fmt.Sprintf("job %s failing (%d runs): %s", j.Name, j.Failures, j.LastError))
		case j.Stale:
			parts = append(parts, fmt.Sprintf("job %s has stopped running", j.Name))
		}
	}
	return strings.Join(parts, "; ")
}

// recordAppHealth stores the running app's runtime health in state, separate from
// reconcile convergence. Apps built on pkg/server report jobs in /health; for apps
// that do not, a failing "scraper:" line in app.log since start is the fallback.
func recordAppHealth(st *state.Store, appID, projectDir string) {
	if st == nil || appID == "" {
		return
	}
	if _, ok := appRunning(projectDir); !ok || appInHealthGrace(projectDir) {
		return
	}
	if h, ok := probeAppJobHealth(appHealthURL(projectDir)); ok && len(h.Jobs) > 0 {
		_ = st.SetHealth(appID, !h.Degraded, h.detail())
		return
	}
	recordAppBackgroundJobErrors(st, appID, projectDir)
}

// recordAppBackgroundJobErrors marks the app unhealthy when app.log since start
// shows a failing background worker.
func recordAppBackgroundJobErrors(st *state.Store, appID, projectDir string) {
	if st == nil || appID == "" {
		return
	}
	b := appLogBytesSinceStart(projectDir)
	lines := strings.Split(string(b), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if backgroundJobFailedLine(line) {
			_ = st.SetHealth(appID, false, "background job: "+line)
			return
		}
	}
	_ = st.SetHealth(appID, true, "")
}

func backgroundJobFailedLine(line string) bool {
	if line == "" {
		return false
	}
	// Apps without job health log background workers with a "scraper:" prefix.
	if !strings.Contains(line, "scraper:") {
		return false
	}
	return bgJobFailRE.MatchString(line)
}
