package deploy

import (
	"path/filepath"
	"testing"
)

func TestWorktreeBuildDir(t *testing.T) {
	ws := filepath.FromSlash("/srv/cogs")
	wt := filepath.FromSlash("/srv/cogs/.cogs/worktrees/app/abc")
	cases := []struct {
		name, gitRoot, appDir, rootDir, want string
	}{
		{"monorepo app", ws, ws + "/apps/todo", "", wt + "/apps/todo"},
		{"root_directory wins", ws, ws + "/apps/todo", "apps/other", wt + "/apps/other"},
		// Regression: an app at the root of its own repo clone built from
		// <worktree>/.cogs/clones/<repo>, a path that does not exist.
		{"standalone repo at clone root", ws + "/.cogs/clones/owner-app", ws + "/.cogs/clones/owner-app", "", wt},
		{"subdir of a cloned repo", ws + "/.cogs/clones/owner-mono", ws + "/.cogs/clones/owner-mono/apps/web", "", wt + "/apps/web"},
	}
	for _, c := range cases {
		got := worktreeBuildDir(wt, filepath.FromSlash(c.gitRoot), filepath.FromSlash(c.appDir), c.rootDir)
		if got != filepath.FromSlash(c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
