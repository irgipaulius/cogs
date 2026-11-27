package adminstore

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestRootUserAndSession(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "admin.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if err := s.CreateRootUser(ctx, "root", "password-ok-10"); err != nil {
		t.Fatal(err)
	}
	sid, err := s.Authenticate(ctx, "root", "password-ok-10")
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.ResolveSession(ctx, sid)
	if err != nil || !u.IsRoot {
		t.Fatalf("session: %+v err=%v", u, err)
	}
}

func TestSetGrantsJSONAppName(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "admin.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if err := s.CreateRootUser(ctx, "root", "password-ok-10"); err != nil {
		t.Fatal(err)
	}
	uid, err := s.CreateUser(ctx, "viewer", "password-ok-10")
	if err != nil {
		t.Fatal(err)
	}

	var g Grant
	if err := json.Unmarshal([]byte(`{"app_name":"*","permission":"metrics.read"}`), &g); err != nil {
		t.Fatal(err)
	}
	if g.AppName != "*" || g.Permission != PermMetricsRead {
		t.Fatalf("json tags: %+v", g)
	}
	if err := s.SetGrants(ctx, uid, []Grant{g}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListGrantsForUser(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].AppName != "*" || got[0].Permission != PermMetricsRead {
		t.Fatalf("stored grants: %+v", got)
	}

	raw, err := json.Marshal(got[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"app_name":"*"`) || !strings.Contains(string(raw), `"permission":"metrics.read"`) {
		t.Fatalf("marshal used unexpected field names: %s", raw)
	}

	if err := s.SetGrants(ctx, uid, []Grant{{AppName: "", Permission: PermLogsRead}}); err == nil {
		t.Fatal("empty app name should be rejected")
	}
	if err := s.SetGrants(ctx, uid, []Grant{{AppName: "  ", Permission: PermLogsRead}}); err == nil {
		t.Fatal("whitespace app name should be rejected")
	}
	got, err = s.ListGrantsForUser(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].AppName != "*" {
		t.Fatalf("rejected set must leave existing grants: %+v", got)
	}
}
