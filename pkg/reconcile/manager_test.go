package reconcile

import (
	"context"
	"testing"
	"time"
)

func TestManagerBackoffBlocksImmediateRetry(t *testing.T) {
	m := &Manager{
		failures: map[string]int{},
		nextTry:  map[string]time.Time{},
	}
	m.scheduleRetry("todo")
	m.mu.Lock()
	until := m.nextTry["todo"]
	m.mu.Unlock()
	if !time.Now().Before(until) {
		t.Fatalf("expected future retry, got %v", until)
	}
	if until.Sub(time.Now()) < reconcileBackoffBase/2 {
		t.Fatalf("backoff too short: %v", until.Sub(time.Now()))
	}
}

// Regression: the admin retry button used Enqueue, which is dropped while the
// app backs off after a failure, so a click right after a failure did nothing.
func TestRetryNowSkipsBackoff(t *testing.T) {
	m := &Manager{
		running:  map[string]context.CancelFunc{"demo": func() {}}, // queue instead of starting a run
		pending:  map[string]Options{},
		failures: map[string]int{},
		nextTry:  map[string]time.Time{},
	}
	m.scheduleRetry("demo")
	m.Enqueue("demo", Options{})
	if _, ok := m.pending["demo"]; ok {
		t.Fatal("Enqueue during backoff should be dropped")
	}
	m.RetryNow("demo", Options{})
	if _, ok := m.pending["demo"]; !ok {
		t.Fatal("RetryNow during backoff was dropped")
	}
}
