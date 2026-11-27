package appinstall

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/irgipaulius/cogs/pkg/hostenv"
)

func gitInit(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "init"},
	} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

// Regression: an app whose cogs.app.toml sits at the root of its own repository
// (installed into .cogs/clones) was rejected as an "ephemeral app dir".
func TestResolveAppDirStandaloneRepoClone(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "cogs.workspace.json"), []byte(`{"name":"ws","apps":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	clone := hostenv.CloneDir(ws, "owner/standalone")
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "name = \"solo\"\nkind = \"split\"\n"
	if err := os.WriteFile(filepath.Join(clone, "cogs.app.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	gitInit(t, clone)

	appDir, gitRel, err := ResolveAppDir(context.Background(), ws, "solo", "owner/standalone")
	if err != nil {
		t.Fatalf("ResolveAppDir: %v", err)
	}
	if appDir != clone {
		t.Fatalf("appDir = %q, want %q", appDir, clone)
	}
	if gitRel != ".cogs/clones/owner-standalone" {
		t.Fatalf("gitRel = %q", gitRel)
	}
}
