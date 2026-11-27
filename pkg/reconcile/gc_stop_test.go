//go:build !windows

package reconcile

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Regression: removing an app deleted its .cogs/run pid files but left the API
// and cloudflared running, so the tunnel stayed connected and could not be deleted.
func TestStopAppProcessesStopsPidFileProcesses(t *testing.T) {
	dir := t.TempDir()
	run := filepath.Join(dir, ".cogs", "run")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	if err := os.WriteFile(filepath.Join(run, "cogs-demo.pid"), []byte(strconv.Itoa(cmd.Process.Pid)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stopAppProcesses(dir)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("process still running after stopAppProcesses")
	}
}
