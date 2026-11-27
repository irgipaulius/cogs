package release

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppFilePrefersReleaseSnapshot(t *testing.T) {
	if got := AppFile("scripts/none.py"); got != "scripts/none.py" {
		t.Fatalf("no snapshot: %q", got)
	}
	exe, _ := os.Executable()
	exe, _ = filepath.EvalSymlinks(exe)
	p := filepath.Join(filepath.Dir(exe), AppFilesDir, "scripts", "job.py")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Skip("binary dir not writable")
	}
	defer os.RemoveAll(filepath.Join(filepath.Dir(exe), AppFilesDir))
	_ = os.WriteFile(p, nil, 0o644)
	if got := AppFile("scripts/job.py"); got != p {
		t.Fatalf("got %q want %q", got, p)
	}
}
