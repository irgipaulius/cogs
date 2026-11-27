package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/workspace"
)

func fakeBuildTokensAPI(t *testing.T, good string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+good {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000}],"result":null}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"errors":[],"result":[{"build_token_uuid":"u-a","build_token_name":"alpha"},{"build_token_uuid":"u-b","build_token_name":"beta"}]}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Regression: pull mode read .cogs/cloudflare/builds.token and build_token but no
// command wrote them, so every new host needed hand-made files.
func TestCFBuildsTokenSavesOnlyWorkingToken(t *testing.T) {
	root := t.TempDir()
	t.Setenv("COGS_CF_BUILD_TOKEN", "")
	srv := fakeBuildTokensAPI(t, "good")
	var out bytes.Buffer
	if err := cfBuildsSaveToken(root, "acct", strings.NewReader("bad\n"), &out, srv.URL); err == nil {
		t.Fatal("rejected token was accepted")
	}
	if _, err := workspace.BuildsToken(root); err == nil {
		t.Fatal("rejected token was saved")
	}
	if err := cfBuildsSaveToken(root, "acct", strings.NewReader("good\n"), &out, srv.URL); err != nil {
		t.Fatal(err)
	}
	if got, _ := workspace.BuildsToken(root); got != "good" {
		t.Fatalf("saved %q", got)
	}
	if strings.Contains(out.String(), "good") {
		t.Fatal("token echoed")
	}
	if !strings.Contains(out.String(), "cogs cf builds use") {
		t.Fatalf("no hint to choose a build token: %s", out.String())
	}
}

func TestCFBuildsUseRecordsUUID(t *testing.T) {
	root := t.TempDir()
	t.Setenv("COGS_CF_BUILDS_API_TOKEN", "good")
	t.Setenv("COGS_CF_API_TOKEN", "")
	t.Setenv("COGS_CF_BUILD_TOKEN", "")
	srv := fakeBuildTokensAPI(t, "good")
	var out bytes.Buffer
	if err := cfBuildsUse(root, "acct", "nope", &out, srv.URL); err == nil {
		t.Fatal("unknown build token accepted")
	}
	if err := cfBuildsUse(root, "acct", "beta", &out, srv.URL); err != nil {
		t.Fatal(err)
	}
	if got := workspace.BuildTokenChoice(root); got != "u-b" {
		t.Fatalf("choice %q want u-b", got)
	}
}
