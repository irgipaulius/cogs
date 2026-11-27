//go:build !windows

package reconcile

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// lockApp serializes reconciles of appID across processes (cogs up, admin, CLI).
// It holds an flock on the lock file, which the kernel drops when the holder
// exits, so a reconcile killed mid-run (restart, crash) never leaves the app
// locked. The file itself stays; its content is only the holder's pid.
func lockApp(wsRoot, appID string) (unlock func(), err error) {
	path, err := lockPath(wsRoot, appID)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	fd := int(f.Fd())
	deadline := time.Now().Add(lockWait)
	for {
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			_ = f.Close()
			return nil, fmt.Errorf("reconcile lock %s: %w", appID, err)
		}
		if !time.Now().Before(deadline) {
			_ = f.Close()
			return nil, fmt.Errorf("reconcile lock timeout for %s", appID)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt([]byte(fmt.Sprintf("%d\n", os.Getpid())), 0)
	}
	return func() {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
