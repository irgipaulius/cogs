package supervisor

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/irgipaulius/cogs/pkg/cockpit"
	"github.com/irgipaulius/cogs/pkg/observe"
	"github.com/irgipaulius/cogs/pkg/workspace"
	"github.com/shirou/gopsutil/v3/process"
)

const (
	// metricsHistory is how many 1 Hz samples the ring keeps (15 minutes).
	metricsHistory = 900
	// maxReplay bounds how many samples a resuming watcher is sent; a client
	// that was away longer gets a reset and reloads the downsampled history.
	maxReplay = 300
	// subscriberBuffer is how many samples a slow watcher may lag behind
	// before it is dropped (it then reconnects and resumes from its cursor).
	subscriberBuffer = 64
)

// MetricsSample is one point in time.
type MetricsSample struct {
	ID        uint64                      `json:"id"`
	At        time.Time                   `json:"at"`
	Host      observe.HostSnapshot        `json:"host"`
	Apps      []AppMetrics                `json:"apps"`
	Telemetry map[string]cockpit.Snapshot `json:"telemetry,omitempty"`
}

// AppMetrics per workspace app.
type AppMetrics struct {
	Name       string  `json:"name"`
	Running    bool    `json:"running"`
	PID        int     `json:"pid,omitempty"`
	CPUPercent float64 `json:"cpu_percent,omitempty"`
	RSSMB      float64 `json:"rss_mb,omitempty"`
	DBBytes    int64   `json:"db_bytes,omitempty"`
	BlobBytes  int64   `json:"blob_bytes,omitempty"`
}

// MetricsRing stores recent samples and fans new ones out to watchers.
//
// Every sample gets an ID that increases by one; together with the ring's
// epoch (fixed per process) it forms a cursor "epoch.id" that clients use to
// resume a stream without gaps or duplicates.
type MetricsRing struct {
	mu       sync.RWMutex
	samples  []MetricsSample
	lastID   uint64
	epoch    string
	subs     map[chan MetricsSample]struct{}
	stopped  bool
	wsRoot   string
	ws       workspace.Root
	appPaths map[string]string
}

func NewMetricsRing(wsRoot string, ws workspace.Root) *MetricsRing {
	paths := map[string]string{}
	for _, a := range ws.Apps {
		paths[a.Name] = filepath.Join(wsRoot, a.Path)
	}
	return &MetricsRing{
		wsRoot:   wsRoot,
		ws:       ws,
		appPaths: paths,
		epoch:    strconv.FormatInt(time.Now().UnixNano(), 36),
		subs:     map[chan MetricsSample]struct{}{},
	}
}

// Start samples once per second until stop is closed, then ends all watchers.
func (r *MetricsRing) Start(stop <-chan struct{}) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	defer r.closeSubscribers()
	for {
		select {
		case <-stop:
			return
		case t := <-tick.C:
			s := r.collect(t)
			if r.watched() {
				s.Telemetry = r.streamTelemetry()
			}
			r.push(s)
		}
	}
}

// push stores s (without telemetry) and hands it (with telemetry) to watchers.
func (r *MetricsRing) push(s MetricsSample) MetricsSample {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastID++
	s.ID = r.lastID
	stored := s
	stored.Telemetry = nil
	r.samples = append(r.samples, stored)
	if len(r.samples) > metricsHistory {
		r.samples = append(r.samples[:0:0], r.samples[len(r.samples)-metricsHistory:]...)
	}
	for ch := range r.subs {
		select {
		case ch <- s:
		default:
			// Too slow: drop it rather than skip samples. Its stream ends and
			// the client resumes from the last ID it actually received.
			delete(r.subs, ch)
			close(ch)
		}
	}
	return s
}

func (r *MetricsRing) watched() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.subs) > 0
}

func (r *MetricsRing) closeSubscribers() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = true
	for ch := range r.subs {
		delete(r.subs, ch)
		close(ch)
	}
}

// Cursor formats the stream position of sample id.
func (r *MetricsRing) Cursor(id uint64) string {
	return r.epoch + "." + strconv.FormatUint(id, 10)
}

// Subscription is a live feed of new samples.
type Subscription struct {
	// Reset is true when the requested cursor cannot be resumed (another
	// process epoch, or too far behind); the client must reload history.
	Reset bool
	// Backlog holds the samples after the cursor that were already stored.
	Backlog []MetricsSample
	// C receives every later sample. It is closed when the ring stops or the
	// subscriber falls too far behind.
	C      <-chan MetricsSample
	ch     chan MetricsSample
	ring   *MetricsRing
	cancel sync.Once
}

// Close stops delivery.
func (s *Subscription) Close() {
	s.cancel.Do(func() {
		r := s.ring
		r.mu.Lock()
		defer r.mu.Unlock()
		if _, ok := r.subs[s.ch]; ok {
			delete(r.subs, s.ch)
			close(s.ch)
		}
	})
}

// Subscribe starts a feed after cursor (as returned by Cursor). An empty
// cursor means "live only". Backlog and C never overlap or leave a gap.
func (r *MetricsRing) Subscribe(cursor string) *Subscription {
	ch := make(chan MetricsSample, subscriberBuffer)
	sub := &Subscription{C: ch, ch: ch, ring: r}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		close(ch)
		return sub
	}
	r.subs[ch] = struct{}{}
	if cursor == "" {
		return sub
	}
	epoch, idStr, ok := strings.Cut(cursor, ".")
	since, err := strconv.ParseUint(idStr, 10, 64)
	if !ok || err != nil || epoch != r.epoch || since > r.lastID || r.lastID-since > maxReplay {
		sub.Reset = true
		return sub
	}
	if len(r.samples) > 0 && since+1 < r.samples[0].ID {
		sub.Reset = true
		return sub
	}
	for _, s := range r.samples {
		if s.ID > since {
			sub.Backlog = append(sub.Backlog, s)
		}
	}
	return sub
}

// HistoryPoint is one downsampled host chart point.
type HistoryPoint struct {
	T   int64   `json:"t"`   // unix milliseconds
	CPU float64 `json:"cpu"` // host CPU percent
	Mem float64 `json:"mem"` // host memory used, MiB
}

// History is the chart backfill a dashboard loads once before streaming.
type History struct {
	Cursor     string         `json:"cursor"`
	StepMS     int64          `json:"step_ms"`
	MemTotalMB float64        `json:"mem_total_mb"`
	Points     []HistoryPoint `json:"points"`
	Latest     *MetricsSample `json:"latest,omitempty"`
}

const (
	defaultHistoryPoints = 300
	maxHistoryPoints     = 900
)

// History returns at most maxPoints host points covering the last window
// (both clamped), averaging samples into equal buckets. Latest is the newest
// full sample with stream telemetry, and Cursor resumes a stream right after it.
func (r *MetricsRing) History(window time.Duration, maxPoints int) History {
	if maxPoints <= 0 {
		maxPoints = defaultHistoryPoints
	}
	if maxPoints > maxHistoryPoints {
		maxPoints = maxHistoryPoints
	}
	r.mu.RLock()
	samples := r.samples
	lastID := r.lastID
	r.mu.RUnlock()

	h := History{Cursor: r.Cursor(lastID), Points: []HistoryPoint{}}
	if len(samples) == 0 {
		return h
	}
	last := samples[len(samples)-1]
	if window > 0 {
		from := last.At.Add(-window)
		i := 0
		for i < len(samples) && samples[i].At.Before(from) {
			i++
		}
		samples = samples[i:]
	}
	bucket := (len(samples) + maxPoints - 1) / maxPoints
	if bucket < 1 {
		bucket = 1
	}
	for i := 0; i < len(samples); i += bucket {
		end := i + bucket
		if end > len(samples) {
			end = len(samples)
		}
		var cpu, mem float64
		for _, s := range samples[i:end] {
			cpu += s.Host.CPUPercent
			mem += s.Host.MemUsedMB
		}
		n := float64(end - i)
		h.Points = append(h.Points, HistoryPoint{
			T:   samples[end-1].At.UnixMilli(),
			CPU: round1(cpu / n),
			Mem: round1(mem / n),
		})
	}
	if len(samples) > 1 {
		h.StepMS = samples[1].At.Sub(samples[0].At).Milliseconds() * int64(bucket)
	}
	h.MemTotalMB = round1(last.Host.MemTotalMB)
	latest := last
	latest.Telemetry = r.streamTelemetry()
	h.Latest = &latest
	return h
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// streamTelemetry is per-app request telemetry without access-log lines.
func (r *MetricsRing) streamTelemetry() map[string]cockpit.Snapshot {
	tel := map[string]cockpit.Snapshot{}
	for name, dir := range r.appPaths {
		snap := r.loadCockpit(name, dir)
		snap.Recent = nil
		tel[name] = snap
	}
	return tel
}

func (r *MetricsRing) collect(at time.Time) MetricsSample {
	s := MetricsSample{At: at, Host: observe.SnapshotHost()}
	for _, a := range r.ws.Apps {
		dir := r.appPaths[a.Name]
		am := AppMetrics{Name: a.Name}
		pidPath := filepath.Join(dir, ".cogs", "run", "app.pid")
		if b, err := os.ReadFile(pidPath); err == nil {
			pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
			if pid > 0 && processAlive(pid) {
				am.Running = true
				am.PID = pid
				if p, err := process.NewProcess(int32(pid)); err == nil {
					if c, err := p.CPUPercent(); err == nil {
						am.CPUPercent = c
					}
					if mi, err := p.MemoryInfo(); err == nil {
						am.RSSMB = float64(mi.RSS) / (1024 * 1024)
					}
				}
			}
		}
		if !am.Running {
			if probeHealth(healthURLForApp(a.Name, dir)) {
				am.Running = true
			}
		}
		reg, _ := LoadRegistry(r.wsRoot)
		for _, db := range reg.Apps {
			if db.AppName == a.Name {
				if st, err := os.Stat(db.Path); err == nil {
					am.DBBytes = st.Size()
				}
				break
			}
		}
		am.BlobBytes = dirSize(filepath.Join(dir, "data", "blobs"))
		s.Apps = append(s.Apps, am)
	}
	return s
}

func processAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

func dirSize(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}
