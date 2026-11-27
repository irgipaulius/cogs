package appbuild

import (
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/fileutil"
)

// Regression: "npm install: exit status 1" said nothing about the cause
// (a dependency's install script rejecting the host platform).
func TestNpmErrorSummaryQuotesTheCause(t *testing.T) {
	tail := &fileutil.TailBuffer{}
	_, _ = tail.Write([]byte("added 3 packages\nnpm error code 1\nnpm error path /app/node_modules/workerd\nnpm error command failed\nnpm error command sh -c node install.js\nnpm error /app/node_modules/workerd/install.js:43\nnpm error Error: Unsupported platform: freebsd x64 LE\nnpm error     at x (install.js:43:11)\n"))
	got := npmErrorSummary(tail)
	for _, want := range []string{"path /app/node_modules/workerd", "Unsupported platform: freebsd x64 LE"} {
		if !strings.Contains(got, want) {
			t.Fatalf("summary %q lacks %q", got, want)
		}
	}
}
