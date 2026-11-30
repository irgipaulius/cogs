package api

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/irgipaulius/cogs/pkg/adminstore"
	"github.com/irgipaulius/cogs/pkg/cockpit"
	"github.com/irgipaulius/cogs/pkg/reconcile"
	"github.com/irgipaulius/cogs/pkg/state"
)

func (s *Server) ensureState() (*state.Store, *reconcile.Manager, error) {
	if s.WorkspaceRoot == "" {
		return nil, nil, fmt.Errorf("workspace root not configured")
	}
	if s.StateDB == nil {
		st, err := state.Open(s.WorkspaceRoot)
		if err != nil {
			return nil, nil, err
		}
		s.StateDB = st
		s.Reconciler = reconcile.NewManager(st)
	}
	return s.StateDB, s.Reconciler, nil
}

func (s *Server) handleReconcileStream(w http.ResponseWriter, r *http.Request, user *adminstore.EffectiveUser) {
	if !user.IsRoot {
		writeAPIError(w, http.StatusForbidden, "denied")
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unsupported", http.StatusInternalServerError)
		return
	}
	st, _, err := s.ensureState()
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	startSSE(w)
	done := s.streamsContext().Done()
	write := func() {
		b, _ := st.ExportAppsJSON()
		fmt.Fprintf(w, "event: apps\ndata: %s\n\n", b)
		fl.Flush()
	}
	write()
	ch := st.Subscribe()
	defer st.Unsubscribe(ch)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case <-ch:
			write()
		case <-tick.C:
			write()
		}
	}
}

func (s *Server) handleAppReconcile(w http.ResponseWriter, r *http.Request, user *adminstore.EffectiveUser) {
	if !user.IsRoot {
		writeAPIError(w, http.StatusForbidden, "denied")
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	_, mgr, err := s.ensureState()
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	mgr.RetryNow(name, reconcile.Options{FollowBranch: true, ForceRebuild: true})
	writeJSON(w, map[string]string{"status": "queued", "app": name})
}

func (s *Server) handleAppRemoveReconcile(w http.ResponseWriter, r *http.Request, user *adminstore.EffectiveUser) {
	if !user.IsRoot {
		writeAPIError(w, http.StatusForbidden, "denied")
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	st, mgr, err := s.ensureState()
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	app, err := st.GetApp(name)
	if errors.Is(err, sql.ErrNoRows) {
		// Already removed: deleting is idempotent, so a stale card's Delete
		// succeeds instead of failing with "not found", and clears what an
		// older removal left behind.
		_ = cockpit.ForgetApp(s.WorkspaceRoot, name)
		writeJSON(w, map[string]string{"status": "already removed"})
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	d := app.AppDesired
	d.Present = false
	if err := st.SetDesired(d); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	// RetryNow: a failed app is usually backing off, and Enqueue would drop
	// the removal until the backoff expired.
	mgr.RetryNow(name, reconcile.Options{})
	writeJSON(w, map[string]string{"status": "remove queued"})
}

func (s *Server) handleReconcileLog(w http.ResponseWriter, r *http.Request, user *adminstore.EffectiveUser) {
	if !user.IsRoot {
		writeAPIError(w, http.StatusForbidden, "denied")
		return
	}
	name := r.PathValue("name")
	st, _, err := s.ensureState()
	if err != nil {
		writeAPIError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	app, err := st.GetApp(name)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "not found")
		return
	}
	if app.LogPath == "" {
		writeAPIError(w, http.StatusNotFound, "no log")
		return
	}
	p := app.LogPath
	if !filepath.IsAbs(p) {
		p = filepath.Join(s.WorkspaceRoot, app.LogPath)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, map[string]string{"log": string(b)})
}
