package supervisor

import (
	"encoding/json"
)

// Request is a supervisor RPC from the admin process.
type Request struct {
	Op      string          `json:"op"`
	Session string          `json:"session"`
	App     string          `json:"app,omitempty"`
	DBID    string          `json:"db_id,omitempty"`
	SQL     string          `json:"sql,omitempty"`
	Write   bool            `json:"write,omitempty"`
	LogKind string          `json:"log_kind,omitempty"`
	Raw     json.RawMessage `json:"raw,omitempty"`

	// metrics_history: window in seconds and maximum number of points.
	WindowSeconds int `json:"window_seconds,omitempty"`
	Points        int `json:"points,omitempty"`
	// metrics_watch: resume after this cursor ("" = live only).
	Cursor string `json:"cursor,omitempty"`
}

// Watch event types sent after a metrics_watch handshake.
const (
	WatchSample    = "sample"    // Data is a MetricsSample; ID is its cursor
	WatchDashboard = "dashboard" // Data is a DashboardState (on start and on change)
	WatchReset     = "reset"     // cursor not resumable; reload history
)

// WatchEvent is one line of a metrics_watch stream.
type WatchEvent struct {
	Type string          `json:"type"`
	ID   string          `json:"id,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

// Response is the RPC result.
type Response struct {
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

func encodeResponse(w interface{}) json.RawMessage {
	b, _ := json.Marshal(w)
	return b
}
