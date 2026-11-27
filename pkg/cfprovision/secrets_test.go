package cfprovision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/launch"
)

// Regression: every app CoGS installed got COGS_DB_PATH=data/todo.db, the
// reference todo app's file name, so a host's databases were indistinguishable.
func TestEnsureEnvNamesDatabaseAfterApp(t *testing.T) {
	dir := t.TempDir()
	m := launch.Manifest{Name: "ramp", Port: 18789}
	if err := EnsureEnv(dir, m, "ram.example.com", "ram-api.example.com"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "\nCOGS_DB_PATH=data/ramp.db\n") {
		t.Fatalf(".env:\n%s", b)
	}
	// An existing .env keeps its database path.
	legacy := "COGS_LISTEN=127.0.0.1:1\nCOGS_DB_PATH=data/todo.db\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureEnv(dir, m, "ram.example.com", "ram-api.example.com"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(dir, ".env"))
	if !strings.Contains(string(b), "COGS_DB_PATH=data/todo.db\n") {
		t.Fatalf("existing db path changed:\n%s", b)
	}
}

func TestDefaultDBPathSanitizesName(t *testing.T) {
	for in, want := range map[string]string{"ramp": "data/ramp.db", "my app/x": "data/my-app-x.db", "": "data/app.db"} {
		if got := launch.DefaultDBPath(launch.Manifest{Name: in}); got != want {
			t.Fatalf("%q: got %q want %q", in, got, want)
		}
	}
}
