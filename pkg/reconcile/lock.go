package reconcile

import (
	"os"
	"path/filepath"
	"time"
)

// lockWait is how long lockApp waits for another reconcile of the same app.
var lockWait = 30 * time.Second

func lockPath(wsRoot, appID string) (string, error) {
	dir := filepath.Join(wsRoot, ".cogs", "locks")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	return filepath.Join(dir, appID+".lock"), nil
}
