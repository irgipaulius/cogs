package hostreq

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/appcfg"
)

type fakeHost struct {
	installed bool
	dryRun    string
	calls     []string
}

func (f *fakeHost) run(_ context.Context, _ string, _ []string, argv ...string) ([]byte, error) {
	cmd := strings.Join(argv, " ")
	f.calls = append(f.calls, cmd)
	switch {
	case argv[0] == "check":
		if !f.installed {
			return []byte("ModuleNotFoundError: No module named '_sqlite3'"), errors.New("exit status 1")
		}
		return nil, nil
	case strings.HasPrefix(cmd, "pkg install -n"):
		return []byte(f.dryRun), nil
	case strings.HasPrefix(cmd, "pkg install -y"):
		f.installed = true
		return nil, nil
	}
	return nil, errors.New("unexpected " + cmd)
}

func goldilocksLike() appcfg.Requires {
	return appcfg.Requires{
		Check:    []string{"check"},
		Packages: map[string][]string{"freebsd": {"py311-sqlite3", "py311-numpy"}},
	}
}

// Regression: an app whose background job needs host packages was installed
// without them, and nothing said so until its job failed at runtime.
func TestEnsureInstallsDeclaredPackagesAsRoot(t *testing.T) {
	f := &fakeHost{dryRun: "New packages to be INSTALLED:\n\tpy311-sqlite3: 3.11\n"}
	e := &Ensurer{Host: Host{OS: "freebsd", Manager: "pkg"}, Root: true, Run: f.run}
	if err := e.Ensure(context.Background(), "/app", goldilocksLike()); err != nil {
		t.Fatal(err)
	}
	if !f.installed {
		t.Fatalf("packages not installed: %v", f.calls)
	}
}

func TestEnsureWithoutPrivilegeNamesTheInstallCommand(t *testing.T) {
	f := &fakeHost{}
	e := &Ensurer{Host: Host{OS: "freebsd", Manager: "pkg"}, Run: f.run}
	err := e.Ensure(context.Background(), "/app", goldilocksLike())
	if err == nil || !strings.Contains(err.Error(), "pkg install -y py311-sqlite3 py311-numpy") || !strings.Contains(err.Error(), "_sqlite3") {
		t.Fatalf("got %v", err)
	}
	if f.installed {
		t.Fatal("installed without privilege")
	}
}

func TestEnsureRefusesToUpgradeExistingPackages(t *testing.T) {
	f := &fakeHost{dryRun: "Installed packages to be UPGRADED:\n\tpython311: 3.11.1 -> 3.11.15\n"}
	e := &Ensurer{Host: Host{OS: "freebsd", Manager: "pkg"}, Root: true, Run: f.run}
	err := e.Ensure(context.Background(), "/app", goldilocksLike())
	if err == nil || !strings.Contains(err.Error(), "upgrade") || f.installed {
		t.Fatalf("err=%v installed=%v", err, f.installed)
	}
}

func TestAptDryRunDetectsUpgrade(t *testing.T) {
	h := Host{OS: "debian", Manager: "apt-get"}
	if changesExisting(h, []byte("Inst python3-numpy (1:1.24 Debian:12)\n")) {
		t.Fatal("new package flagged as upgrade")
	}
	if !changesExisting(h, []byte("Inst libc6 [2.36-9] (2.36-9+deb12u4 Debian:12)\n")) {
		t.Fatal("upgrade not flagged")
	}
}

func TestHostFromOSRelease(t *testing.T) {
	if h := hostFromOSRelease("ID=ubuntu\nID_LIKE=debian\n"); h.Manager != "apt-get" {
		t.Fatalf("%+v", h)
	}
	if h := hostFromOSRelease(`ID="alpine"`); h.Manager != "apk" {
		t.Fatalf("%+v", h)
	}
}
