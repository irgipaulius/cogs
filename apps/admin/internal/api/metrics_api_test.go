package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irgipaulius/cogs/pkg/adminstore"
	"github.com/irgipaulius/cogs/pkg/supervisor"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

type metricsFixture struct {
	url     string
	rootSID string
	userSID string
	api     *Server
}

// newMetricsFixture runs a real supervisor (1 Hz sampler, unix socket) behind
// the admin HTTP API.
func newMetricsFixture(t *testing.T) metricsFixture {
	t.Helper()
	t.Setenv("COGS_ADMIN_DEV", "1")
	dir, err := os.MkdirTemp("", "adm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	store, err := adminstore.Open(filepath.Join(dir, "admin.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	ctx := context.Background()
	if err := store.CreateRootUser(ctx, "root", "root-pw-test"); err != nil {
		t.Fatal(err)
	}
	rootSID, _ := store.Authenticate(ctx, "root", "root-pw-test")
	if _, err := store.CreateUser(ctx, "viewer", "viewer-pw-test"); err != nil {
		t.Fatal(err)
	}
	userSID, _ := store.Authenticate(ctx, "viewer", "viewer-pw-test")

	sock := filepath.Join(dir, "s.sock")
	sup := &supervisor.Server{
		SocketPath: sock, Store: store,
		Metrics:  supervisor.NewMetricsRing(dir, workspace.Root{}),
		Registry: supervisor.Registry{WorkspaceRoot: dir},
	}
	supCtx, stop := context.WithCancel(ctx)
	t.Cleanup(stop)
	go func() { _ = sup.Run(supCtx) }()

	a := &Server{Store: store, Supervisor: &supervisor.Client{SocketPath: sock}}
	mux := http.NewServeMux()
	spa := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<!DOCTYPE html>")) })
	a.Handler(mux, spa)
	hs := httptest.NewServer(mux)
	t.Cleanup(hs.Close)
	f := metricsFixture{url: hs.URL, rootSID: rootSID, userSID: userSID, api: a}
	// Wait for a couple of samples so history has something to return.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if h := f.history(t, ""); len(h.Points) >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("supervisor produced no samples")
		}
		time.Sleep(200 * time.Millisecond)
	}
	return f
}

func (f metricsFixture) get(t *testing.T, ctx context.Context, path, sid string, hdr map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, f.url+path, nil)
	req.Header.Set("X-Cogs-Admin-Session", sid)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func (f metricsFixture) history(t *testing.T, query string) supervisor.History {
	t.Helper()
	resp := f.get(t, context.Background(), "/api/metrics/history"+query, f.rootSID, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("history status %d", resp.StatusCode)
	}
	var h supervisor.History
	if err := json.NewDecoder(resp.Body).Decode(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

type sseEvent struct{ id, event, data string }

// readEvents parses an event stream, skipping comments and retry lines.
func readEvents(body *bufio.Reader, out chan<- sseEvent) {
	defer close(out)
	var ev sseEvent
	for {
		line, err := body.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case line == "":
			if ev.event != "" || ev.data != "" {
				out <- ev
			}
			ev = sseEvent{}
		case strings.HasPrefix(line, "id: "):
			ev.id = line[4:]
		case strings.HasPrefix(line, "event: "):
			ev.event = line[7:]
		case strings.HasPrefix(line, "data: "):
			ev.data = line[6:]
		}
	}
}

func openStream(t *testing.T, f metricsFixture, ctx context.Context, path string, hdr map[string]string) (*http.Response, chan sseEvent) {
	t.Helper()
	resp := f.get(t, ctx, path, f.rootSID, hdr)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	ch := make(chan sseEvent, 64)
	go readEvents(bufio.NewReader(resp.Body), ch)
	return resp, ch
}

func nextSample(t *testing.T, ch <-chan sseEvent) sseEvent {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatal("stream ended")
			}
			if ev.event == "sample" {
				return ev
			}
		case <-timeout:
			t.Fatal("no sample event")
		}
	}
}

func cursorID(t *testing.T, cur string) int {
	t.Helper()
	_, n, _ := strings.Cut(cur, ".")
	var id int
	for _, c := range n {
		id = id*10 + int(c-'0')
	}
	return id
}

func TestMetricsHistoryIsBoundedAndSlim(t *testing.T) {
	f := newMetricsFixture(t)
	h := f.history(t, "?points=1")
	if len(h.Points) != 1 {
		t.Fatalf("points=1 gave %d points", len(h.Points))
	}
	if h.Latest == nil || h.Cursor == "" {
		t.Fatalf("missing latest/cursor: %+v", h)
	}
	if got := len(f.history(t, "?points=999999").Points); got > 900 {
		t.Fatalf("points not capped: %d", got)
	}
}

func TestMetricsLatestEndpointIsGone(t *testing.T) {
	f := newMetricsFixture(t)
	resp := f.get(t, context.Background(), "/api/metrics/latest", f.rootSID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("/api/metrics/latest status %d, want 404", resp.StatusCode)
	}
}

func TestMetricsStreamSendsOnlyNewSamplesAndResumes(t *testing.T) {
	f := newMetricsFixture(t)
	h := f.history(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	resp, ch := openStream(t, f, ctx, "/api/metrics/stream?since="+h.Cursor, nil)
	for k, want := range map[string]string{
		"Content-Type":      "text/event-stream",
		"Cache-Control":     "no-cache, no-transform",
		"X-Accel-Buffering": "no",
	} {
		if got := resp.Header.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	first := nextSample(t, ch)
	if cursorID(t, first.id) != cursorID(t, h.Cursor)+1 {
		t.Fatalf("first sample %s after history cursor %s", first.id, h.Cursor)
	}
	var sample supervisor.MetricsSample
	if err := json.Unmarshal([]byte(first.data), &sample); err != nil || sample.ID == 0 {
		t.Fatalf("sample data %q: %v", first.data, err)
	}
	second := nextSample(t, ch)
	if cursorID(t, second.id) != cursorID(t, first.id)+1 {
		t.Fatalf("gap or duplicate: %s then %s", first.id, second.id)
	}
	cancel()
	resp.Body.Close()

	// Let a sample or two pass while disconnected, then resume like
	// EventSource does: the backlog fills the gap exactly.
	time.Sleep(1500 * time.Millisecond)
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	resp2, ch2 := openStream(t, f, ctx2, "/api/metrics/stream", map[string]string{"Last-Event-ID": second.id})
	defer resp2.Body.Close()
	resumed := nextSample(t, ch2)
	if cursorID(t, resumed.id) != cursorID(t, second.id)+1 {
		t.Fatalf("resume after %s started at %s", second.id, resumed.id)
	}
}

func TestMetricsStreamDashboardAndReset(t *testing.T) {
	f := newMetricsFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resp, ch := openStream(t, f, ctx, "/api/metrics/stream?since=otherepoch.5", nil)
	defer resp.Body.Close()
	seen := map[string]bool{}
	timeout := time.After(5 * time.Second)
	for !(seen["reset"] && seen["dashboard"]) {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatal("stream ended")
			}
			if ev.event == "sample" && !seen["reset"] {
				t.Fatal("sample before reset for a foreign cursor")
			}
			seen[ev.event] = true
		case <-timeout:
			t.Fatalf("saw %v", seen)
		}
	}
}

func TestMetricsStreamRequiresMetricsPermission(t *testing.T) {
	f := newMetricsFixture(t)
	resp := f.get(t, context.Background(), "/api/metrics/stream", f.userSID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d, want 403", resp.StatusCode)
	}
}

func TestCloseStreamsEndsOpenStreams(t *testing.T) {
	f := newMetricsFixture(t)
	resp, ch := openStream(t, f, context.Background(), "/api/metrics/stream", nil)
	defer resp.Body.Close()
	nextSample(t, ch)
	f.api.CloseStreams()
	timeout := time.After(3 * time.Second)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("stream still open after CloseStreams")
		}
	}
}
