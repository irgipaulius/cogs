//go:build windows

package reconcile

import (
	"fmt"
	"os"
	"time"
)

func lockApp(wsRoot, appID string) (unlock func(), err error) {
	path, err := lockPath(wsRoot, appID)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(lockWait)
	for time.Now().Before(deadline) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return nil, fmt.Errorf("reconcile lock timeout for %s", appID)
}
