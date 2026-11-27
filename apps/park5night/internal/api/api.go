package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/irgipaulius/cogs/apps/park5night/internal/store"
)

type API struct {
	Store *store.Store
	Bake  func()
}

func (a *API) Register(m *http.ServeMux) {
	m.HandleFunc("GET /api/places/{id}", a.place)
	m.HandleFunc("GET /api/places", a.bbox)
	m.HandleFunc("GET /api/stats", a.stats)
	m.HandleFunc("GET /api/scrape", a.scrapeGet)
	m.HandleFunc("POST /api/scrape", a.scrapePost)
	m.HandleFunc("POST /api/tiles/bake", a.bake)
}

func (a *API) place(w http.ResponseWriter, r *http.Request) {
	p, ok, err := a.Store.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if !ok {
		write(w, 404, map[string]any{"error": "not found"})
		return
	}
	write(w, 200, p)
}

func (a *API) bbox(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	west, e1 := strconv.ParseFloat(q.Get("west"), 64)
	south, e2 := strconv.ParseFloat(q.Get("south"), 64)
	east, e3 := strconv.ParseFloat(q.Get("east"), 64)
	north, e4 := strconv.ParseFloat(q.Get("north"), 64)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
		write(w, 400, map[string]string{"error": "bbox required"})
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := a.Store.BBox(r.Context(), west, south, east, north, q.Get("type"), limit)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	write(w, 200, map[string]any{"places": rows, "n": len(rows)})
}

func (a *API) stats(w http.ResponseWriter, r *http.Request) {
	n, err := a.Store.Count(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cur, _ := a.Store.Cursor(r.Context())
	pol, _ := a.Store.Policy(r.Context())
	write(w, 200, map[string]any{
		"places": n,
		"cursor": cur,
		"policy": pol,
	})
}

func (a *API) scrapeGet(w http.ResponseWriter, r *http.Request) {
	pol, err := a.Store.Policy(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cur, _ := a.Store.Cursor(r.Context())
	write(w, 200, map[string]any{"policy": pol, "cursor": cur})
}

func (a *API) scrapePost(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool    `json:"enabled"`
		DelayMs *int     `json:"delay_ms"`
		StepMin *float64 `json:"step_min_km"`
		StepMax *float64 `json:"step_max_km"`
		MergeKm *float64 `json:"merge_km"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		write(w, 400, map[string]string{"error": "json"})
		return
	}
	pol, err := a.Store.Policy(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if body.Enabled != nil {
		pol.Enabled = *body.Enabled
	}
	if body.DelayMs != nil && *body.DelayMs >= 150 {
		pol.DelayMs = *body.DelayMs
	}
	if body.StepMin != nil {
		pol.StepMin = *body.StepMin
	}
	if body.StepMax != nil {
		pol.StepMax = *body.StepMax
	}
	if body.MergeKm != nil {
		pol.MergeKm = *body.MergeKm
	}
	if err := a.Store.SavePolicy(r.Context(), pol); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	write(w, 200, map[string]any{"policy": pol, "cursor_unchanged": true})
}

func (a *API) bake(w http.ResponseWriter, r *http.Request) {
	if a.Bake != nil {
		go a.Bake()
	}
	write(w, 202, map[string]string{"status": "started"})
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
