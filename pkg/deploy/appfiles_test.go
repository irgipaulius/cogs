package deploy

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Regression: pull-mode releases swapped the binary but the app kept reading
// scripts from its live directory's old checkout, so goldilocks ran a new
// binary against a scraper script that did not exist there yet.
func TestSnapshotAppFilesCopiesTrackedFilesOfTheCommit(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.email=t@t", "-c", "user.name=t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	app := filepath.Join(repo, "apps", "demo")
	_ = os.MkdirAll(filepath.Join(app, "scripts"), 0o755)
	_ = os.WriteFile(filepath.Join(app, "scripts", "job.sh"), []byte("echo v2\n"), 0o755)
	_ = os.WriteFile(filepath.Join(app, "cogs.app.toml"), []byte("name = \"demo\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "other.txt"), []byte("not demo"), 0o644)
	run("add", "-A")
	run("commit", "-q", "-m", "c")
	_ = os.WriteFile(filepath.Join(app, ".env"), []byte("SECRET=x\n"), 0o600) // untracked

	dest := filepath.Join(t.TempDir(), "app")
	if err := snapshotAppFiles(context.Background(), app, dest); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "scripts", "job.sh"))
	if err != nil || string(b) != "echo v2\n" {
		t.Fatalf("script: %q %v", b, err)
	}
	if fi, _ := os.Stat(filepath.Join(dest, "scripts", "job.sh")); fi.Mode().Perm()&0o100 == 0 {
		t.Fatal("exec bit lost")
	}
	if _, err := os.Stat(filepath.Join(dest, ".env")); err == nil {
		t.Fatal("untracked .env copied into the release")
	}
	if _, err := os.Stat(filepath.Join(dest, "other.txt")); err == nil {
		t.Fatal("files outside the app copied")
	}
}
