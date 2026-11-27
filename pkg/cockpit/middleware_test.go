package cockpit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Streaming handlers behind the telemetry middleware must be able to lift the
// server write deadline; that needs the wrapper to expose Unwrap.
func TestMiddlewareSupportsResponseController(t *testing.T) {
	tel := &Telemetry{App: "demo"}
	var deadlineErr error
	h := tel.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deadlineErr = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if deadlineErr != nil {
		t.Fatalf("SetWriteDeadline through middleware: %v", deadlineErr)
	}
}
