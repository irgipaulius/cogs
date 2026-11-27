package cfprovision

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irgipaulius/cogs/pkg/state"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

func buildTokensServer(t *testing.T, good string, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/builds/tokens") {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+good {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"Authentication error"}],"result":null}`))
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

const twoBuildTokens = `{"success":true,"errors":[],"result":[{"build_token_uuid":"u-a","build_token_name":"alpha build token"},{"build_token_uuid":"u-b","build_token_name":"beta build token"}]}`

// Regression: a fresh pull-mode install only learned that the Builds API token was
// missing or unusable at the worker stage, with a bare "Authentication error" and
// no way to fix it other than hand-writing files under .cogs/cloudflare/.
func TestResolvePullCredentialsExplainsMissingPermission(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("COGS_CF_BUILDS_API_TOKEN", "oauth-like")
	t.Setenv("COGS_CF_BUILD_TOKEN", "")
	srv := buildTokensServer(t, "good", twoBuildTokens)
	_, err := resolvePullCredentials(context.Background(), ws, "acct", srv.URL)
	if err == nil || !strings.Contains(err.Error(), "cogs cf builds token") || !strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolvePullCredentialsBuildTokenChoice(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("COGS_CF_BUILDS_API_TOKEN", "good")
	t.Setenv("COGS_CF_BUILD_TOKEN", "")
	srv := buildTokensServer(t, "good", twoBuildTokens)
	_, err := resolvePullCredentials(context.Background(), ws, "acct", srv.URL)
	if err == nil || !strings.Contains(err.Error(), "cogs cf builds use") {
		t.Fatalf("several tokens, no choice: err = %v", err)
	}
	if err := workspace.SaveBuildTokenChoice(ws, "beta build token"); err != nil {
		t.Fatal(err)
	}
	creds, err := resolvePullCredentials(context.Background(), ws, "acct", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if creds.APIToken != "good" || creds.BuildTokenUUID != "u-b" {
		t.Fatalf("creds %+v", creds)
	}
}

func TestPreflightPullStopsBeforeProvisioning(t *testing.T) {
	dir := t.TempDir()
	toml := "name = \"demo\"\nkind = \"split\"\nzone = \"example.com\"\npage_subdomain = \"demo\"\napi_subdomain = \"demo-api\"\nworker_name = \"cogs-demo\"\ndeploy_mode = \"pull\"\ndeploy_branch = \"main\"\ngit_repo = \"owner/demo\"\n"
	if err := os.WriteFile(filepath.Join(dir, "cogs.app.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	app := state.AppView{AppDesired: state.AppDesired{ID: "demo", Zone: "example.com", PageSubdomain: "demo", APISubdomain: "demo-api"}}
	err = PreflightPull(context.Background(), Config{}, st, app, dir)
	if err == nil || !strings.Contains(err.Error(), "wrangler.toml") {
		t.Fatalf("err = %v", err)
	}
	// Push apps are not checked.
	if err := os.WriteFile(filepath.Join(dir, "cogs.app.toml"), []byte(strings.Replace(toml, `"pull"`, `"push"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := PreflightPull(context.Background(), Config{}, st, app, dir); err != nil {
		t.Fatalf("push app: %v", err)
	}
}
