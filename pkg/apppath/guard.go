package apppath

import (
	"path/filepath"
	"strings"
)

// IsEphemeral returns true for derived build artifacts (worktrees, releases, build
// scratch) that CoGS recreates at will and must never patch or register.
//
// Repository checkouts under .cogs/clones are not ephemeral: an app installed from its
// own repository lives there, and its .env and data/ sit next to the checkout.
func IsEphemeral(appDir string) bool {
	p := filepath.ToSlash(appDir)
	return strings.Contains(p, "/.cogs/worktrees/") ||
		strings.Contains(p, "/.cogs/releases/") ||
		strings.Contains(p, "/.cogs/build/")
}
