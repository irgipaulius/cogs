package cftoken

import (
	"strings"
	"testing"
)

// isolateWranglerHome points every wrangler config location at home. Setting HOME
// alone is not enough: wrangler (and wranglerpaths) prefer XDG_CONFIG_HOME, which
// CI runners set, so tests otherwise read the runner's real config dir.
func isolateWranglerHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("COGS_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("WRANGLER_HOME", "")
}

// Regression: with XDG_CONFIG_HOME set (GitHub Actions), the OAuth tests looked
// for default.toml under the runner's config dir and failed every CI run.
func TestIsolateWranglerHomeClearsXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/nonexistent/xdg")
	home := t.TempDir()
	isolateWranglerHome(t, home)
	if _, err := WranglerOAuthToken(); err == nil {
		t.Fatal("expected no token in an empty home")
	} else if strings.Contains(err.Error(), "/nonexistent/xdg") {
		t.Fatalf("still reading XDG_CONFIG_HOME: %v", err)
	}
}
