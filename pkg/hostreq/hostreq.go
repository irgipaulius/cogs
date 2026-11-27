// Package hostreq makes sure the host has the packages an app declares in
// cogs.app.toml (requires_check plus requires_<os> package lists).
package hostreq

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/irgipaulius/cogs/pkg/appcfg"
)

// Host is the package family of the machine CoGS runs on.
type Host struct {
	OS      string // freebsd | debian | alpine | darwin | ""
	Manager string // pkg | apt-get | apk | brew
}

// Runner runs argv in dir and returns combined output. Tests replace it.
type Runner func(ctx context.Context, dir string, env []string, argv ...string) ([]byte, error)

func execRunner(ctx context.Context, dir string, env []string, argv ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	return cmd.CombinedOutput()
}

// Ensurer checks and, when allowed, installs an app's requirements.
type Ensurer struct {
	Host Host
	// Escalate prefixes install commands: "" (only when root), "sudo" or "doas"
	// (non-interactive). Set from COGS_PKG_ESCALATE.
	Escalate string
	Root     bool
	Run      Runner
	Log      io.Writer
}

// NewEnsurer describes this host.
func NewEnsurer(log io.Writer) *Ensurer {
	return &Ensurer{
		Host:     DetectHost(),
		Escalate: strings.TrimSpace(os.Getenv("COGS_PKG_ESCALATE")),
		Root:     os.Geteuid() == 0,
		Run:      execRunner,
		Log:      log,
	}
}

// DetectHost maps the running OS to a package family.
func DetectHost() Host {
	switch runtime.GOOS {
	case "freebsd":
		return Host{OS: "freebsd", Manager: "pkg"}
	case "darwin":
		return Host{OS: "darwin", Manager: "brew"}
	case "linux":
		b, _ := os.ReadFile("/etc/os-release")
		return hostFromOSRelease(string(b))
	}
	return Host{}
}

func hostFromOSRelease(s string) Host {
	ids := ""
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if ok && (k == "ID" || k == "ID_LIKE") {
			ids += " " + strings.Trim(v, `"'`)
		}
	}
	for _, id := range strings.Fields(ids) {
		switch id {
		case "debian", "ubuntu":
			return Host{OS: "debian", Manager: "apt-get"}
		case "alpine":
			return Host{OS: "alpine", Manager: "apk"}
		}
	}
	return Host{}
}

// InstallArgv is the command that installs pkgs on h (without escalation).
func InstallArgv(h Host, pkgs []string) []string {
	var argv []string
	switch h.Manager {
	case "pkg":
		argv = []string{"pkg", "install", "-y"}
	case "apt-get":
		argv = []string{"apt-get", "install", "-y", "--no-upgrade"}
	case "apk":
		argv = []string{"apk", "add"}
	case "brew":
		argv = []string{"brew", "install"}
	default:
		return nil
	}
	return append(argv, pkgs...)
}

func dryRunArgv(h Host, pkgs []string) []string {
	switch h.Manager {
	case "pkg":
		return append([]string{"pkg", "install", "-n"}, pkgs...)
	case "apt-get":
		return append([]string{"apt-get", "-s", "install", "--no-upgrade"}, pkgs...)
	}
	return nil
}

var (
	pkgChangesExistingRE = regexp.MustCompile(`(?m)to be (UPGRADED|REINSTALLED|DOWNGRADED|REMOVED|DELETED)`)
	aptChangesExistingRE = regexp.MustCompile(`(?m)^(Inst \S+ \[|Remv )`)
)

// changesExisting reports whether a dry run would upgrade, reinstall or remove
// packages already on the host. CoGS only ever adds packages; touching
// existing ones is an OS upgrade decision for the operator.
func changesExisting(h Host, dryRun []byte) bool {
	switch h.Manager {
	case "pkg":
		return pkgChangesExistingRE.Match(dryRun)
	case "apt-get":
		return aptChangesExistingRE.Match(dryRun)
	}
	return true
}

// Check runs the app's requires_check in dir.
func (e *Ensurer) Check(ctx context.Context, dir string, req appcfg.Requires) error {
	if !req.Declared() {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := e.Run(cctx, dir, nil, req.Check...)
	if err != nil {
		return fmt.Errorf("%s: %v: %s", strings.Join(req.Check, " "), err, lastLines(out, 3))
	}
	return nil
}

// Ensure makes the requirement check pass, installing the declared packages for
// this host when CoGS may (root, or COGS_PKG_ESCALATE=sudo|doas). Otherwise it
// fails with the exact command to run.
func (e *Ensurer) Ensure(ctx context.Context, dir string, req appcfg.Requires) error {
	checkErr := e.Check(ctx, dir, req)
	if checkErr == nil {
		return nil
	}
	pkgs := req.Packages[e.Host.OS]
	install := InstallArgv(e.Host, pkgs)
	if len(pkgs) == 0 || install == nil {
		return fmt.Errorf("runtime requirements missing (%v), and cogs.app.toml declares no requires_%s packages for this host", checkErr, orUnknown(e.Host.OS))
	}
	prefix, canInstall := e.escalation()
	if !canInstall {
		return fmt.Errorf("runtime requirements missing (%v); install them as root: %s (or set COGS_PKG_ESCALATE=sudo|doas so CoGS can)", checkErr, strings.Join(install, " "))
	}
	dry := dryRunArgv(e.Host, pkgs)
	if dry == nil {
		// No reliable dry run to prove the install only adds packages.
		return fmt.Errorf("runtime requirements missing (%v); install them: %s", checkErr, strings.Join(install, " "))
	}
	out, err := e.Run(ctx, dir, nil, append(prefix, dry...)...)
	if err != nil {
		return fmt.Errorf("%s: %v: %s", strings.Join(dry, " "), err, lastLines(out, 3))
	}
	if changesExisting(e.Host, out) {
		return fmt.Errorf("runtime requirements missing (%v); installing them would upgrade or reinstall existing packages, so CoGS left the host alone. Review and run as root: %s", checkErr, strings.Join(install, " "))
	}
	e.logf("requires: installing %s", strings.Join(pkgs, " "))
	env := []string{}
	if e.Host.Manager == "pkg" {
		env = append(env, "ASSUME_ALWAYS_YES=yes")
	}
	if e.Host.Manager == "apt-get" {
		env = append(env, "DEBIAN_FRONTEND=noninteractive")
	}
	if out, err := e.Run(ctx, dir, env, append(prefix, install...)...); err != nil {
		return fmt.Errorf("%s: %v: %s", strings.Join(install, " "), err, lastLines(out, 5))
	}
	if err := e.Check(ctx, dir, req); err != nil {
		return fmt.Errorf("installed %s but the requirement check still fails: %v", strings.Join(pkgs, " "), err)
	}
	e.logf("requires: ok")
	return nil
}

func (e *Ensurer) escalation() ([]string, bool) {
	if e.Root {
		return nil, true
	}
	switch e.Escalate {
	case "sudo":
		return []string{"sudo", "-n"}, true
	case "doas":
		return []string{"doas", "-n"}, true
	}
	return nil, false
}

func (e *Ensurer) logf(format string, args ...any) {
	if e.Log != nil {
		fmt.Fprintf(e.Log, format+"\n", args...)
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "<os>"
	}
	return s
}

func lastLines(b []byte, n int) string {
	lines := strings.Split(strings.TrimSpace(string(bytes.TrimSpace(b))), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}
