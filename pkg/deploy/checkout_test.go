package deploy

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefForReconcilePrefersPinThenBranch(t *testing.T) {
	if got := RefForReconcile("abc", "def", "main", false); got != "abc" {
		t.Fatalf("opts.Commit: %q", got)
	}
	if got := RefForReconcile("", "def", "main", false); got != "def" {
		t.Fatalf("current release: %q", got)
	}
	if got := RefForReconcile("", "", "main", false); got != "origin/main" {
		t.Fatalf("branch tip: %q", got)
	}
	if got := RefForReconcile("", "", "", false); got != "origin/main" {
		t.Fatalf("default branch: %q", got)
	}
}

func TestRefForReconcileManualFollowsBranchIgnoresPin(t *testing.T) {
	if got := RefForReconcile("", "def", "main", true); got != "origin/main" {
		t.Fatalf("manual should ignore pin: %q", got)
	}
	if got := RefForReconcile("abc", "def", "main", true); got != "abc" {
		t.Fatalf("explicit commit still wins: %q", got)
	}
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@t", "-c", "user.name=t"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestSyncCheckoutFetchesBranchWhenUnpinned(t *testing.T) {
	origin, clone, shaA, shaB := twoCommitRemoteAndStaleClone(t)

	// Dirty tracked file + untracked .env, as PatchAppMeta and EnsureEnv do.
	if err := os.WriteFile(filepath.Join(clone, "app.toml"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clone, ".env"), []byte("SECRET=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := SyncCheckout(context.Background(), clone, RefForReconcile("", "", "main", false), "")
	if err != nil {
		t.Fatal(err)
	}
	if got != shaB {
		t.Fatalf("unpinned checkout %s, want origin/main %s (origin %s, first %s)", got, shaB, origin, shaA)
	}
	b, err := os.ReadFile(filepath.Join(clone, "app.toml"))
	if err != nil || string(b) != "v2\n" {
		t.Fatalf("app.toml after fetch: %q %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(clone, ".env")); err != nil || string(b) != "SECRET=x\n" {
		t.Fatalf(".env should stay: %q %v", b, err)
	}
}

func TestSyncCheckoutKeepsPinnedReleaseWhenBranchMoves(t *testing.T) {
	_, clone, shaA, shaB := twoCommitRemoteAndStaleClone(t)
	if err := os.WriteFile(filepath.Join(clone, "app.toml"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := SyncCheckout(context.Background(), clone, RefForReconcile("", shaA, "main", false), "")
	if err != nil {
		t.Fatal(err)
	}
	if got != shaA {
		t.Fatalf("pinned checkout %s, want %s (branch tip is %s)", got, shaA, shaB)
	}
	b, _ := os.ReadFile(filepath.Join(clone, "app.toml"))
	if string(b) != "v1\n" {
		t.Fatalf("pinned tree: %q", b)
	}
}

func twoCommitRemoteAndStaleClone(t *testing.T) (origin, clone, shaA, shaB string) {
	t.Helper()
	origin = t.TempDir()
	gitRun(t, origin, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(origin, "app.toml"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, origin, "add", "app.toml")
	gitRun(t, origin, "commit", "-q", "-m", "a")
	shaA = gitRun(t, origin, "rev-parse", "HEAD")

	clone = t.TempDir()
	if out, err := exec.Command("git", "clone", "-q", origin, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v %s", err, out)
	}

	if err := os.WriteFile(filepath.Join(origin, "app.toml"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, origin, "add", "app.toml")
	gitRun(t, origin, "commit", "-q", "-m", "b")
	shaB = gitRun(t, origin, "rev-parse", "HEAD")
	return origin, clone, shaA, shaB
}
