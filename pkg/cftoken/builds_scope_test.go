package cftoken

import (
	"context"
	"testing"

	"github.com/irgipaulius/cogs/pkg/workspace"
)

// Regression: pull-mode Builds setup used the Wrangler OAuth session, which has no
// Workers Builds scope, so every repo connection/trigger call failed with
// "Authentication error". The builds scope must prefer a real API token.
func TestBuildsScopePrefersWorkspaceBuildsToken(t *testing.T) {
	dir := t.TempDir()
	if err := workspace.SaveBuildsToken(dir, "builds-tok"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COGS_CF_BUILDS_API_TOKEN", "")
	t.Setenv("COGS_CF_API_TOKEN", "")
	r := Resolver{WSRoot: dir, OAuth: func() (string, error) { return "oauth-session-token", nil }}
	got, err := r.For(context.Background(), ScopeBuilds)
	if err != nil {
		t.Fatal(err)
	}
	if got != "builds-tok" {
		t.Fatalf("builds scope got %q want builds-tok", got)
	}
	t.Setenv("COGS_CF_BUILDS_API_TOKEN", "env-builds-tok")
	if got, _ := r.For(context.Background(), ScopeBuilds); got != "env-builds-tok" {
		t.Fatalf("builds scope got %q want env-builds-tok", got)
	}
}

func TestBuildsScopeFallsBackToOAuth(t *testing.T) {
	t.Setenv("COGS_CF_BUILDS_API_TOKEN", "")
	t.Setenv("COGS_CF_API_TOKEN", "")
	r := Resolver{WSRoot: t.TempDir(), OAuth: func() (string, error) { return "oauth-session-token", nil }}
	got, err := r.For(context.Background(), ScopeBuilds)
	if err != nil {
		t.Fatal(err)
	}
	if got != "oauth-session-token" {
		t.Fatalf("got %q", got)
	}
}
