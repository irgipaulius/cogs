package apppath

import "testing"

func TestIsEphemeral(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/srv/cogs/.cogs/worktrees/todo/abc123/apps/todo", true},
		{"/srv/cogs/.cogs/releases/todo/abc123", true},
		{"/srv/cogs/.cogs/build/todo/abc123", true},
		{"/srv/cogs/apps/todo", false},
		// Standalone app repos are installed as persistent clones.
		{"/srv/cogs/.cogs/clones/owner-app", false},
		{"/srv/cogs/.cogs/clones/owner-mono/apps/web", false},
	}
	for _, c := range cases {
		if got := IsEphemeral(c.path); got != c.want {
			t.Errorf("IsEphemeral(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}
