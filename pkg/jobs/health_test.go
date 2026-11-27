package jobs

import (
	"errors"
	"testing"
	"time"
)

func TestHealthTracksFailuresAndRecovery(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	h := &Health{now: func() time.Time { return now }}
	h.Report("scraper", errors.New("no module named _sqlite3"))
	h.Report("scraper", errors.New("no module named _sqlite3"))
	s := h.Snapshot()
	if len(s) != 1 || !s[0].Failing() || s[0].Failures != 2 || s[0].LastError == "" {
		t.Fatalf("after failures: %+v", s)
	}
	h.Report("scraper", nil)
	if s := h.Snapshot(); s[0].Failing() || s[0].LastError != "" || s[0].LastOK.IsZero() {
		t.Fatalf("after success: %+v", s)
	}
}

func TestHealthFlagsStaleJob(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	h := &Health{now: func() time.Time { return now }}
	h.Expect("poll", time.Minute)
	if s := h.Snapshot(); s[0].Failing() {
		t.Fatalf("fresh job stale: %+v", s)
	}
	now = now.Add(4 * time.Minute)
	if s := h.Snapshot(); !s[0].Stale {
		t.Fatalf("never-run job not stale: %+v", s)
	}
	h.Report("poll", nil)
	if s := h.Snapshot(); s[0].Failing() {
		t.Fatalf("job stale after run: %+v", s)
	}
}
