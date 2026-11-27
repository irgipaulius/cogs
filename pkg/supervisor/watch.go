package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"time"

	"github.com/irgipaulius/cogs/pkg/adminstore"
)

const (
	// dashboardEvery is how often a watcher re-checks DashboardState and
	// sends it when it changed.
	dashboardEvery    = 5 * time.Second
	watchWriteTimeout = 5 * time.Second
)

// serveWatch answers a metrics_watch request: a Response line, then one
// WatchEvent per line until the peer disconnects or the supervisor stops.
func (s *Server) serveWatch(ctx context.Context, conn net.Conn, req Request) {
	user, err := s.Store.ResolveSession(ctx, req.Session)
	if err != nil {
		writeResp(conn, Response{OK: false, Error: err.Error()})
		return
	}
	if !user.HasPermission("*", adminstore.PermMetricsRead) {
		writeResp(conn, Response{OK: false, Error: "denied"})
		return
	}
	sub := s.Metrics.Subscribe(req.Cursor)
	defer sub.Close()

	// The client never writes after its request; EOF means it went away.
	gone := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, conn)
		close(gone)
	}()

	enc := json.NewEncoder(conn)
	send := func(v any) bool {
		_ = conn.SetWriteDeadline(time.Now().Add(watchWriteTimeout))
		return enc.Encode(v) == nil
	}
	sendSample := func(m MetricsSample) bool {
		return send(WatchEvent{Type: WatchSample, ID: s.Metrics.Cursor(m.ID), Data: encodeResponse(m)})
	}
	var lastDash []byte
	sendDashboard := func() bool {
		b := encodeResponse(s.Metrics.Dashboard(s.Registry))
		if bytes.Equal(b, lastDash) {
			return true
		}
		lastDash = b
		return send(WatchEvent{Type: WatchDashboard, Data: b})
	}

	if !send(Response{OK: true}) {
		return
	}
	if sub.Reset && !send(WatchEvent{Type: WatchReset}) {
		return
	}
	for _, m := range sub.Backlog {
		if !sendSample(m) {
			return
		}
	}
	if !sendDashboard() {
		return
	}
	tick := time.NewTicker(dashboardEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-gone:
			return
		case m, ok := <-sub.C:
			if !ok || !sendSample(m) {
				return
			}
		case <-tick.C:
			if !sendDashboard() {
				return
			}
		}
	}
}
