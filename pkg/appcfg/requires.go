package appcfg

import (
	"fmt"
	"regexp"
	"strings"
)

// Requires declares host packages an app needs at runtime (for example a Python
// interpreter and modules for a background job). Check is run in the app
// directory; when it fails, Packages[<host os>] are what fixes it.
type Requires struct {
	Check    []string
	Packages map[string][]string // freebsd | debian | alpine | darwin
}

// RequireOSes are the host families a requires_<os> key may name.
var RequireOSes = []string{"freebsd", "debian", "alpine", "darwin"}

var packageNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+@:-]*$`)

// Declared reports whether the app declares any runtime requirement.
func (r Requires) Declared() bool { return len(r.Check) > 0 }

func applyRequires(a *App, key, raw string) (bool, error) {
	if key == "requires_check" {
		argv, err := parseJSONArgv(unquote(raw))
		if err != nil {
			return true, err
		}
		a.Requires.Check = argv
		return true, nil
	}
	osName, ok := strings.CutPrefix(key, "requires_")
	if !ok {
		return false, nil
	}
	known := false
	for _, o := range RequireOSes {
		known = known || o == osName
	}
	if !known {
		return true, fmt.Errorf("unknown key %q (requires_<os> takes one of %s)", key, strings.Join(RequireOSes, ", "))
	}
	pkgs := strings.Fields(unquote(raw))
	for _, p := range pkgs {
		if !packageNameRE.MatchString(p) {
			return true, fmt.Errorf("%s: %q is not a package name", key, p)
		}
	}
	if a.Requires.Packages == nil {
		a.Requires.Packages = map[string][]string{}
	}
	a.Requires.Packages[osName] = pkgs
	return true, nil
}
