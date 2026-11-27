package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/irgipaulius/cogs/pkg/adminstore"
	"github.com/irgipaulius/cogs/pkg/supervisor"
)

const (
	// sseHeartbeat keeps idle streams open through proxies that close quiet
	// connections (Cloudflare drops them after about 100 s).
	sseHeartbeat = 15 * time.Second
	// sseRetryMS is the reconnect delay the browser's EventSource uses.
	sseRetryMS = 3000
)

// handleMetricsHistory serves the chart backfill a dashboard loads once:
// downsampled host points plus the newest full sample and a stream cursor.
// Query: window (seconds) and points (max points); both are clamped.
func (s *Server) handleMetricsHistory(w http.ResponseWriter, r *http.Request, user *adminstore.EffectiveUser) {
	q := r.URL.Query()
	window, _ := strconv.Atoi(q.Get("window"))
	points, _ := strconv.Atoi(q.Get("points"))
	resp, err := s.supCall(supervisor.Request{
		Op: "metrics_history", Session: sessionFromRequest(r),
		WindowSeconds: window, Points: points,
	})
	if err != nil || !resp.OK {
		http.Error(w, errMsg(resp, err), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(resp.Data)
}

// handleMetricsStream is a server-sent event stream of new metrics samples.
//
// Events: "sample" (id = cursor), "dashboard" (deploy/db/provision state, on
// connect and on change), "reset" (the cursor can't be resumed; reload
// history). The stream starts after the Last-Event-ID header (sent by
// EventSource on reconnect) or the ?since= cursor from /api/metrics/history;
// without either it is live-only.
func (s *Server) handleMetricsStream(w http.ResponseWriter, r *http.Request, user *adminstore.EffectiveUser) {
	if _, ok := w.(http.Flusher); !ok {
		http.Error(w, "stream unsupported", http.StatusInternalServerError)
		return
	}
	cursor := r.Header.Get("Last-Event-ID")
	if cursor == "" {
		cursor = r.URL.Query().Get("since")
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	defer context.AfterFunc(s.streamsContext(), cancel)()

	watch, err := s.Supervisor.Watch(ctx, supervisor.Request{Session: sessionFromRequest(r), Cursor: cursor})
	if err != nil {
		var refused *supervisor.RefusedError
		if errors.As(err, &refused) {
			http.Error(w, refused.Msg, http.StatusForbidden)
			return
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer watch.Close()

	startSSE(w)
	fmt.Fprintf(w, "retry: %d\n\n", sseRetryMS)
	flush(w)

	events := make(chan supervisor.WatchEvent)
	go func() {
		defer close(events)
		for {
			ev, err := watch.Next()
			if err != nil {
				return
			}
			select {
			case events <- ev:
			case <-ctx.Done():
				return
			}
		}
	}()

	beat := time.NewTicker(sseHeartbeat)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-events:
			if !ok {
				return // supervisor ended the stream; EventSource reconnects
			}
			if ev.ID != "" {
				fmt.Fprintf(w, "id: %s\n", ev.ID)
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, ev.Data)
			flush(w)
		case <-beat.C:
			fmt.Fprint(w, ": ping\n\n")
			flush(w)
		}
	}
}

// startSSE sets event-stream headers that also keep proxies (Cloudflare,
// nginx) from buffering or compressing the stream, and lifts the server's
// write timeout for this response.
func startSSE(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	w.WriteHeader(http.StatusOK)
}

func flush(w http.ResponseWriter) {
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

// streamsContext is cancelled by CloseStreams.
func (s *Server) streamsContext() context.Context {
	s.streamsOnce.Do(func() {
		s.streamsCtx, s.closeStreams = context.WithCancel(context.Background())
	})
	return s.streamsCtx
}

// CloseStreams ends every open event stream so http.Server.Shutdown does not
// wait on them. Register it with http.Server.RegisterOnShutdown.
func (s *Server) CloseStreams() {
	s.streamsContext()
	s.closeStreams()
}
