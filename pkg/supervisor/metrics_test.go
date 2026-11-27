package supervisor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irgipaulius/cogs/pkg/adminstore"
	"github.com/irgipaulius/cogs/pkg/cockpit"
	"github.com/irgipaulius/cogs/pkg/observe"
	"github.com/irgipaulius/cogs/pkg/workspace"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func testRing(t *testing.T) *MetricsRing {
	t.Helper()
	return NewMetricsRing(t.TempDir(), workspace.Root{})
}

func pushN(r *MetricsRing, n int) {
	for i := 0; i < n; i++ {
		id := r.lastID + 1
		r.push(MetricsSample{
			At:   t0.Add(time.Duration(id) * time.Second),
			Host: observe.HostSnapshot{CPUPercent: float64(id), MemUsedMB: 100, MemTotalMB: 1000},
		})
	}
}

func recvIDs(t *testing.T, c <-chan MetricsSample, n int) []uint64 {
	t.Helper()
	var ids []uint64
	for len(ids) < n {
		select {
		case m := <-c:
			ids = append(ids, m.ID)
		case <-time.After(2 * time.Second):
			t.Fatalf("got %v, want %d samples", ids, n)
		}
	}
	return ids
}

func idsOf(ms []MetricsSample) []uint64 {
	var ids []uint64
	for _, m := range ms {
		ids = append(ids, m.ID)
	}
	return ids
}

func equalIDs(a []uint64, b ...uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSubscribeLiveOnlyGetsNewSamples(t *testing.T) {
	r := testRing(t)
	pushN(r, 3)
	sub := r.Subscribe("")
	defer sub.Close()
	if sub.Reset || len(sub.Backlog) != 0 {
		t.Fatalf("live subscribe: reset=%v backlog=%v", sub.Reset, idsOf(sub.Backlog))
	}
	pushN(r, 2)
	if got := recvIDs(t, sub.C, 2); !equalIDs(got, 4, 5) {
		t.Fatalf("got %v", got)
	}
}

func TestSubscribeResumesWithoutGapOrDuplicate(t *testing.T) {
	r := testRing(t)
	pushN(r, 5)
	sub := r.Subscribe(r.Cursor(2))
	defer sub.Close()
	if sub.Reset || !equalIDs(idsOf(sub.Backlog), 3, 4, 5) {
		t.Fatalf("reset=%v backlog=%v", sub.Reset, idsOf(sub.Backlog))
	}
	pushN(r, 1)
	if got := recvIDs(t, sub.C, 1); !equalIDs(got, 6) {
		t.Fatalf("got %v", got)
	}
}

func TestSubscribeResetsUnresumableCursor(t *testing.T) {
	r := testRing(t)
	pushN(r, maxReplay+10)
	for name, cur := range map[string]string{
		"other epoch": "zzz.3",
		"garbage":     "nope",
		"too old":     r.Cursor(5),
		"future":      r.Cursor(r.lastID + 50),
	} {
		sub := r.Subscribe(cur)
		if !sub.Reset || len(sub.Backlog) != 0 {
			t.Errorf("%s: reset=%v backlog=%d", name, sub.Reset, len(sub.Backlog))
		}
		sub.Close()
	}
}

func TestSlowSubscriberIsDroppedNotSkipped(t *testing.T) {
	r := testRing(t)
	sub := r.Subscribe("")
	pushN(r, subscriberBuffer+1)
	n := 0
	for range sub.C {
		n++
	}
	if n != subscriberBuffer {
		t.Fatalf("received %d before close, want %d", n, subscriberBuffer)
	}
	sub.Close() // must not panic after the ring closed it
	if r.watched() {
		t.Fatal("dropped subscriber still registered")
	}
}

func TestStoredSamplesCarryNoTelemetry(t *testing.T) {
	r := testRing(t)
	sub := r.Subscribe("")
	defer sub.Close()
	r.push(MetricsSample{At: t0, Telemetry: streamTelemetryFixture()})
	if m := <-sub.C; m.Telemetry == nil {
		t.Fatal("live sample lost telemetry")
	}
	if r.samples[0].Telemetry != nil {
		t.Fatal("ring stored telemetry")
	}
}

func TestHistoryIsBoundedAndDownsampled(t *testing.T) {
	r := testRing(t)
	pushN(r, metricsHistory+100)
	if len(r.samples) != metricsHistory {
		t.Fatalf("ring holds %d", len(r.samples))
	}
	h := r.History(0, 0)
	if len(h.Points) != defaultHistoryPoints {
		t.Fatalf("default points = %d", len(h.Points))
	}
	if h.StepMS != 3000 {
		t.Fatalf("step = %d", h.StepMS)
	}
	// Buckets average: first bucket holds IDs 101..103.
	if h.Points[0].CPU != 102 {
		t.Fatalf("first point cpu = %v", h.Points[0].CPU)
	}
	if h.Cursor != r.Cursor(r.lastID) || h.Latest == nil || h.Latest.ID != r.lastID {
		t.Fatalf("cursor=%s latest=%+v", h.Cursor, h.Latest)
	}
	if got := len(r.History(60*time.Second, 0).Points); got != 61 {
		t.Fatalf("60s window points = %d", got)
	}
	if got := len(r.History(0, 100000).Points); got != maxHistoryPoints {
		t.Fatalf("points not capped: %d", got)
	}
	empty := testRing(t).History(0, 0)
	if empty.Points == nil || len(empty.Points) != 0 || empty.Latest != nil {
		t.Fatalf("empty history = %+v", empty)
	}
}

func TestWatchStreamsOverSocketAndResumes(t *testing.T) {
	t.Setenv("COGS_ADMIN_DEV", "1")
	dir, err := os.MkdirTemp("", "sv")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	store, err := adminstore.Open(filepath.Join(dir, "admin.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	if err := store.CreateRootUser(ctx, "root", "pw-for-test"); err != nil {
		t.Fatal(err)
	}
	sid, err := store.Authenticate(ctx, "root", "pw-for-test")
	if err != nil {
		t.Fatal(err)
	}
	ring := NewMetricsRing(dir, workspace.Root{})
	pushN(ring, 5)
	srv := &Server{SocketPath: filepath.Join(dir, "s.sock"), Store: store, Metrics: ring, Registry: Registry{WorkspaceRoot: dir}}
	// Run starts the 1 Hz sampler too; the test pushes its own samples, so
	// only IDs matter here.
	runCtx, stopRun := context.WithCancel(ctx)
	defer stopRun()
	go func() { _ = srv.Run(runCtx) }()
	cl := &Client{SocketPath: srv.SocketPath}
	waitSocket(t, srv.SocketPath)

	if _, err := cl.Watch(ctx, Request{Session: "bad"}); !errors.As(err, new(*RefusedError)) {
		t.Fatalf("bad session: %v", err)
	}

	w, err := cl.Watch(ctx, Request{Session: sid, Cursor: ring.Cursor(3)})
	if err != nil {
		t.Fatal(err)
	}
	next := func() WatchEvent {
		t.Helper()
		ev, err := w.Next()
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	if ev := next(); ev.Type != WatchSample || ev.ID != ring.Cursor(4) {
		t.Fatalf("first = %+v", ev)
	}
	if ev := next(); ev.Type != WatchSample || ev.ID != ring.Cursor(5) {
		t.Fatalf("second = %+v", ev)
	}
	if ev := next(); ev.Type != WatchDashboard {
		t.Fatalf("third = %+v", ev)
	}
	// The next live sample comes from the supervisor's own 1 Hz sampler.
	if ev := next(); ev.Type != WatchSample || ev.ID != ring.Cursor(6) {
		t.Fatalf("live = %+v", ev)
	}
	w.Close()
	waitFor(t, "supervisor to drop the subscriber after the client left", func() bool { return !ring.watched() })

	// Shutting the supervisor down ends open watches.
	w2, err := cl.Watch(ctx, Request{Session: sid})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "subscriber", ring.watched)
	stopRun()
	ended := make(chan error, 1)
	go func() {
		for {
			if _, err := w2.Next(); err != nil {
				ended <- err
				return
			}
		}
	}()
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Fatal("watch survived supervisor shutdown")
	}
	w2.Close()
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitSocket(t *testing.T, path string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("socket never appeared")
}

func streamTelemetryFixture() map[string]cockpit.Snapshot {
	return map[string]cockpit.Snapshot{"demo": {App: "demo", RequestsTotal: 7}}
}
