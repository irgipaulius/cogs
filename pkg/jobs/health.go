package jobs

import (
	"sort"
	"sync"
	"time"
)

// Status is the latest outcome of one background job in this process.
type Status struct {
	Name      string    `json:"name"`
	LastRun   time.Time `json:"last_run,omitempty"`
	LastOK    time.Time `json:"last_ok,omitempty"`
	LastError string    `json:"last_error,omitempty"`
	// Failures counts consecutive failed runs (0 after a success).
	Failures int `json:"failures"`
	// Stale is set when a job registered with an interval has not run for three
	// intervals (hung or never started).
	Stale bool `json:"stale,omitempty"`
}

// Failing reports whether the job needs attention.
func (s Status) Failing() bool { return s.Failures > 0 || s.Stale }

// Health tracks background job outcomes so the app's /health endpoint (and
// through it the CoGS dashboard) can show a broken job instead of only logging it.
type Health struct {
	mu   sync.Mutex
	jobs map[string]*entry
	now  func() time.Time
}

type entry struct {
	Status
	every      time.Duration
	registered time.Time
}

// DefaultHealth is the process-wide tracker that pkg/server's /health reports.
var DefaultHealth = &Health{}

func (h *Health) clock() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

func (h *Health) get(name string) *entry {
	if h.jobs == nil {
		h.jobs = map[string]*entry{}
	}
	e, ok := h.jobs[name]
	if !ok {
		e = &entry{Status: Status{Name: name}, registered: h.clock()}
		h.jobs[name] = e
	}
	return e
}

// Expect registers a job that should run about every interval, so a job that
// stops running is reported stale.
func (h *Health) Expect(name string, every time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.get(name).every = every
}

// Report records one run of name; err == nil is a success.
func (h *Health) Report(name string, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := h.get(name)
	now := h.clock()
	e.LastRun = now
	if err == nil {
		e.LastOK = now
		e.LastError = ""
		e.Failures = 0
		return
	}
	e.LastError = err.Error()
	e.Failures++
}

// Snapshot returns every known job, sorted by name.
func (h *Health) Snapshot() []Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.clock()
	out := make([]Status, 0, len(h.jobs))
	for _, e := range h.jobs {
		s := e.Status
		if e.every > 0 {
			since := e.registered
			if !e.LastRun.IsZero() {
				since = e.LastRun
			}
			s.Stale = now.Sub(since) > 3*e.every
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Expect registers name on DefaultHealth.
func Expect(name string, every time.Duration) { DefaultHealth.Expect(name, every) }

// Report records a run of name on DefaultHealth.
func Report(name string, err error) { DefaultHealth.Report(name, err) }
