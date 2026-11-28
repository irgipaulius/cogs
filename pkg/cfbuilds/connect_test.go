package cfbuilds

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type recorded struct {
	Method, Path string
	Body         map[string]any
}

func fakeCF(t *testing.T, handle func(method, path string) (int, string)) (*Client, *[]recorded) {
	t.Helper()
	var mu sync.Mutex
	var calls []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(b, &body)
		mu.Lock()
		calls = append(calls, recorded{r.Method, r.URL.Path, body})
		mu.Unlock()
		status, out := handle(r.Method, r.URL.Path)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, out)
	}))
	t.Cleanup(srv.Close)
	return &Client{AccountID: "acct", Token: "tok", BaseURL: srv.URL}, &calls
}

var testRepo = GitRepository{ProviderAccountID: "7", ProviderAccountName: "owner", RepoID: "42", RepoName: "app", Branch: "main"}
var testSettings = Settings{
	BuildCommand: "npm run build", DeployCommand: "npx wrangler deploy", BuildTokenUUID: "bt-1",
	Env: map[string]string{"COGS_PUBLIC_API_URL": "https://api.example.com"},
}

// Regression: setup used the removed repo-connection + trigger endpoints (no build
// token, `branch` instead of branch_includes), so no Worker was ever connected.
func TestConnectWorkerCreatesBuildConfig(t *testing.T) {
	c, calls := fakeCF(t, func(method, path string) (int, string) {
		if method == http.MethodGet {
			return 404, `{"success":false,"errors":[{"code":12040,"message":"No build configuration associated with that script tag was found for this account"}],"result":null}`
		}
		return 200, `{"success":true,"errors":[],"result":{}}`
	})
	changed, err := c.ConnectWorker("tag1", testRepo, testSettings)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	post := (*calls)[1]
	if post.Method != http.MethodPost || post.Path != "/accounts/acct/builds/workers" {
		t.Fatalf("got %s %s", post.Method, post.Path)
	}
	if post.Body["script_tag"] != "tag1" || post.Body["previews_enabled"] != false {
		t.Fatalf("body %v", post.Body)
	}
	// Regression: Cloudflare answers 12002 "Invalid request body" when the create
	// request has no previews_base_config, even with previews_enabled=false.
	prev, ok := post.Body["previews_base_config"].(map[string]any)
	if !ok || prev["build_token_uuid"] != "bt-1" || prev["deploy_command"] != "npx wrangler preview" {
		t.Fatalf("previews_base_config %v", post.Body["previews_base_config"])
	}
	repo := post.Body["git_repository"].(map[string]any)
	if repo["repo_id"] != "42" || repo["provider_account_id"] != "7" || repo["repo_name"] != "app" || repo["branch"] != "main" {
		t.Fatalf("git_repository %v", repo)
	}
	ps := post.Body["production_settings"].(map[string]any)
	if ps["build_token_uuid"] != "bt-1" || ps["build_command"] != "npm run build" || ps["root_directory"] != "/" {
		t.Fatalf("production_settings %v", ps)
	}
	env := ps["environment_variables"].(map[string]any)["COGS_PUBLIC_API_URL"].(map[string]any)
	if env["value"] != "https://api.example.com" || env["is_secret"] != false {
		t.Fatalf("env %v", env)
	}
}

const connectedConfig = `{"success":true,"errors":[],"result":{"git_repository":{"repo_id":"42","branch":"main"},
"production_settings":{"build_command":"npm run build","deploy_command":"npx wrangler deploy","root_directory":"/",
"build_token_uuid":"bt-1","environment_variables":{"COGS_PUBLIC_API_URL":{"value":"https://api.example.com","is_secret":false}}}}}`

func TestConnectWorkerNoopWhenMatching(t *testing.T) {
	c, calls := fakeCF(t, func(string, string) (int, string) { return 200, connectedConfig })
	changed, err := c.ConnectWorker("tag1", testRepo, testSettings)
	if err != nil || changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("expected only GET, got %v", *calls)
	}
}

func TestConnectWorkerPatchesDrift(t *testing.T) {
	c, calls := fakeCF(t, func(string, string) (int, string) { return 200, connectedConfig })
	s := testSettings
	s.Env = map[string]string{"COGS_PUBLIC_API_URL": "https://api2.example.com"}
	changed, err := c.ConnectWorker("tag1", testRepo, s)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	patch := (*calls)[1]
	if patch.Method != http.MethodPatch || patch.Path != "/accounts/acct/builds/workers/tag1" {
		t.Fatalf("got %s %s", patch.Method, patch.Path)
	}
}

func TestConnectWorkerRefusesOtherRepo(t *testing.T) {
	c, _ := fakeCF(t, func(string, string) (int, string) { return 200, connectedConfig })
	r := testRepo
	r.RepoID = "99"
	if _, err := c.ConnectWorker("tag1", r, testSettings); err == nil || !strings.Contains(err.Error(), "another repository") {
		t.Fatalf("err=%v", err)
	}
}

func TestPickBuildToken(t *testing.T) {
	one := []BuildToken{{UUID: "u1", Name: "only"}}
	if got, err := PickBuildToken(one, ""); err != nil || got != "u1" {
		t.Fatalf("got %q %v", got, err)
	}
	two := []BuildToken{{UUID: "u1", Name: "a"}, {UUID: "u2", Name: "b"}}
	if _, err := PickBuildToken(two, ""); err == nil {
		t.Fatal("ambiguous tokens must error")
	}
	if got, _ := PickBuildToken(two, "b"); got != "u2" {
		t.Fatalf("by name got %q", got)
	}
	if got, _ := PickBuildToken(two, "u1"); got != "u1" {
		t.Fatalf("by uuid got %q", got)
	}
	if _, err := PickBuildToken(nil, ""); err == nil {
		t.Fatal("no tokens must error")
	}
}

func TestEnsureBuildEventSubscriptionReusesExisting(t *testing.T) {
	c, calls := fakeCF(t, func(method, path string) (int, string) {
		return 200, `{"success":true,"errors":[],"result":[{"name":"hand-made","source":{"type":"workersBuilds.worker","worker_name":"w"},"destination":{"type":"queues.queue","queue_id":"q1"}}]}`
	})
	if err := c.EnsureBuildEventSubscription("q1", "w"); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0].Method != http.MethodGet {
		t.Fatalf("expected a single GET, got %v", *calls)
	}
}

// Regression: a newly connected pull Worker kept its placeholder page until the
// next push, because nothing asked Workers Builds for a first build.
func TestStartBuildUsesTheBranchTrigger(t *testing.T) {
	c, calls := fakeCF(t, func(method, path string) (int, string) {
		if method == http.MethodGet {
			return 200, `{"success":true,"errors":[],"result":[{"trigger_uuid":"preview","branch_includes":["*"]},{"trigger_uuid":"prod","branch_includes":["main"]}]}`
		}
		return 200, `{"success":true,"errors":[],"result":{"build_uuid":"b1"}}`
	})
	if err := c.StartBuild("tag1", "main"); err != nil {
		t.Fatal(err)
	}
	last := (*calls)[len(*calls)-1]
	if last.Method != http.MethodPost || last.Path != "/accounts/acct/builds/triggers/prod/builds" || last.Body["branch"] != "main" {
		t.Fatalf("got %s %s %v", last.Method, last.Path, last.Body)
	}
}
