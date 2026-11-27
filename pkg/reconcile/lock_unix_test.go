//go:build !windows

package reconcile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Regression: a reconcile killed mid-run (cogs up restart) left
// .cogs/locks/<app>.lock behind, and every later reconcile of that app timed out
// on the lock forever without logging.
func TestLockAppIgnoresFileLeftByDeadHolder(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".cogs", "locks")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo.lock"), []byte("42120\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := lockWait
	lockWait = 2 * time.Second
	defer func() { lockWait = old }()

	unlock, err := lockApp(root, "demo")
	if err != nil {
		t.Fatalf("stale lock file blocked reconcile: %v", err)
	}
	unlock()
}

func TestLockAppExcludesConcurrentHolder(t *testing.T) {
	root := t.TempDir()
	old := lockWait
	lockWait = 300 * time.Millisecond
	defer func() { lockWait = old }()

	unlock, err := lockApp(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockApp(root, "demo"); err == nil || !strings.Contains(err.Error(), "reconcile lock timeout") {
		t.Fatalf("second holder got lock: %v", err)
	}
	unlock()
	unlock2, err := lockApp(root, "demo")
	if err != nil {
		t.Fatalf("after unlock: %v", err)
	}
	unlock2()
}
