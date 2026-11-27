package scraper

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/irgipaulius/cogs/apps/goldilocks/internal/store"
	"github.com/irgipaulius/cogs/pkg/jobs"
)

// JobName is how the scraper appears in /health jobs.
const JobName = "scraper"

// DefaultScript and DefaultTCDir are relative to the app directory.
const (
	DefaultScript = "scripts/scrape_terraclimate.py"
	DefaultTCDir  = "data/terraclimate"
)

// Runner invokes the TerraClimate scraper on an interval and reports each run
// to job health, so a broken scraper shows as unhealthy instead of only in logs.
type Runner struct {
	Store      *store.Store
	ScriptPath string
	TCPath     string
	DBPath     string
	Interval   time.Duration
	// RunTimeout bounds one run (a download or one latitude band).
	RunTimeout time.Duration
	Health     *jobs.Health
	// AppRoot resolves relative paths; defaults to the working directory.
	AppRoot string
}

func resolvePython() (string, error) {
	if v := strings.TrimSpace(os.Getenv("COGS_PYTHON")); v != "" {
		return v, nil
	}
	for _, name := range []string{"python3", "python3.13", "python3.12", "python3.11", "python3.10"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no python3 on PATH (install the app's requires_* packages or set COGS_PYTHON)")
}

func (r *Runner) defaults() {
	if r.Interval <= 0 {
		r.Interval = 45 * time.Second
	}
	if r.RunTimeout <= 0 {
		r.RunTimeout = 20 * time.Minute
	}
	if r.Health == nil {
		r.Health = jobs.DefaultHealth
	}
	if r.AppRoot == "" {
		r.AppRoot, _ = os.Getwd()
	}
	r.ScriptPath = ResolveScriptPath(r.AppRoot, r.ScriptPath)
	if r.TCPath == "" {
		r.TCPath = DefaultTCDir
	}
	r.TCPath = absUnder(r.AppRoot, r.TCPath)
	r.DBPath = absUnder(r.AppRoot, r.DBPath)
}

// absUnder makes p absolute against root: the script runs in its own
// directory, so a relative ./data/... would point somewhere else.
func absUnder(root, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, p)
}

func (r *Runner) Start(ctx context.Context) {
	r.defaults()
	// Stale when no run finished for 3× the longest a run may take.
	r.Health.Expect(JobName, r.Interval+r.RunTimeout)
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		failures := 0
		lastErr := ""
		for {
			err := r.RunOnce(ctx)
			if ctx.Err() != nil {
				return
			}
			r.Health.Report(JobName, err)
			wait := r.Interval
			if err != nil {
				failures++
				// Log a changed error at once, a repeated one now and then.
				if msg := err.Error(); msg != lastErr || failures%20 == 0 {
					log.Printf("scraper: failed (%d in a row): %v", failures, err)
					lastErr = msg
				}
				wait = backoff(r.Interval, failures)
			} else {
				if failures > 0 {
					log.Printf("scraper: recovered after %d failed runs", failures)
				}
				failures, lastErr = 0, ""
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
	}()
}

func backoff(base time.Duration, failures int) time.Duration {
	d := base
	for i := 1; i < failures && d < 15*time.Minute; i++ {
		d *= 2
	}
	if d > 15*time.Minute {
		d = 15 * time.Minute
	}
	return d
}

// RunOnce runs the scraper script once.
func (r *Runner) RunOnce(ctx context.Context) error {
	if _, err := os.Stat(r.ScriptPath); err != nil {
		return fmt.Errorf("scraper script: %w", err)
	}
	py, err := resolvePython()
	if err != nil {
		return err
	}
	args := []string{r.ScriptPath, "--db", r.DBPath, "--tc", r.TCPath}
	rctx, cancel := context.WithTimeout(ctx, r.RunTimeout)
	defer cancel()
	cmd := exec.CommandContext(rctx, py, args...)
	cmd.Dir = filepath.Dir(r.ScriptPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if rctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("run exceeded %s", r.RunTimeout)
		}
		return fmt.Errorf("%v: %s", err, lastLines(out, 2))
	}
	if msg := lastLines(out, 1); msg != "" && !strings.Contains(msg, "complete") {
		log.Printf("scraper: %s", strings.TrimPrefix(msg, "scrape: "))
	}
	if r.Store != nil && strings.Contains(string(out), "tiles=") {
		return r.Store.BumpTileCacheRev(ctx)
	}
	return nil
}

func lastLines(b []byte, n int) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, " | "))
}
