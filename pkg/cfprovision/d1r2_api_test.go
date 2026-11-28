package cfprovision

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/irgipaulius/cogs/pkg/cfclient"
)

func TestEnsureD1DatabaseUsesAPIWithoutWrangler(t *testing.T) {
	var posts int
	var have bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && stringsHasSuffix(r.URL.Path, "/d1/database"):
			res := []any{}
			if have {
				res = []any{map[string]any{"uuid": "u1", "name": "cogs-todo-edge"}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  res,
			})
		case r.Method == http.MethodPost && stringsHasSuffix(r.URL.Path, "/d1/database"):
			posts++
			have = true
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"uuid": "u1"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &cfclient.Client{TestBase: srv.URL, TestToken: "test-token"}
	ctx := context.Background()
	if _, err := ensureD1Database(ctx, c, "acc", "cogs-todo-edge"); err != nil {
		t.Fatal(err)
	}
	if posts != 1 {
		t.Fatalf("expected 1 create POST, got %d", posts)
	}
	if _, err := ensureD1Database(ctx, c, "acc", "cogs-todo-edge"); err != nil {
		t.Fatal(err)
	}
	if posts != 1 {
		t.Fatalf("expected no second POST after existing db, got %d", posts)
	}
}

func stringsHasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

// Regression: an existing database or bucket named in cogs.app.toml (e.g. the
// user's own R2 bucket) was recorded as owned, so removing the app deleted it.
func TestEnsureReportsOnlyWhatItCreated(t *testing.T) {
	var haveD1, haveR2 bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res := any(map[string]any{})
		switch {
		case r.Method == http.MethodGet && stringsHasSuffix(r.URL.Path, "/d1/database"):
			res = []any{}
			if haveD1 {
				res = []any{map[string]any{"uuid": "u1", "name": "mine"}}
			}
		case r.Method == http.MethodGet && stringsHasSuffix(r.URL.Path, "/r2/buckets"):
			list := []any{}
			if haveR2 {
				list = []any{map[string]any{"name": "tiles"}}
			}
			res = map[string]any{"buckets": list}
		case r.Method == http.MethodPost && stringsHasSuffix(r.URL.Path, "/d1/database"):
			haveD1 = true
		case r.Method == http.MethodPost && stringsHasSuffix(r.URL.Path, "/r2/buckets"):
			haveR2 = true
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": res})
	}))
	defer srv.Close()
	c := &cfclient.Client{TestBase: srv.URL, TestToken: "t"}
	ctx := context.Background()
	if created, err := ensureD1Database(ctx, c, "acc", "mine"); err != nil || !created {
		t.Fatalf("new d1: created=%v err=%v", created, err)
	}
	if created, err := ensureD1Database(ctx, c, "acc", "mine"); err != nil || created {
		t.Fatalf("existing d1: created=%v err=%v", created, err)
	}
	if created, err := ensureR2Bucket(ctx, c, "acc", "tiles"); err != nil || !created {
		t.Fatalf("new r2: created=%v err=%v", created, err)
	}
	if created, err := ensureR2Bucket(ctx, c, "acc", "tiles"); err != nil || created {
		t.Fatalf("existing r2: created=%v err=%v", created, err)
	}
}
