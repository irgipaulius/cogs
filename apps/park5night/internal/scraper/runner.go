package scraper

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/irgipaulius/cogs/apps/park5night/internal/spiral"
	"github.com/irgipaulius/cogs/apps/park5night/internal/store"
)

const filterURL = "https://guest.park4night.com/services/V4.1/lieuxGetFilter.php"

type Runner struct {
	Store    *store.Store
	Client   *http.Client
	Interval time.Duration
}

func (r *Runner) Start(ctx context.Context) {
	if r.Client == nil {
		r.Client = &http.Client{Timeout: 25 * time.Second}
	}
	if r.Interval <= 0 {
		r.Interval = 2 * time.Second
	}
	go func() {
		time.Sleep(3 * time.Second)
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			wait, err := r.tick(ctx)
			if err != nil {
				log.Printf("scraper: %v", err)
				wait = 30 * time.Second
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
	}()
}

func (r *Runner) tick(ctx context.Context) (time.Duration, error) {
	pol, err := r.Store.Policy(ctx)
	if err != nil {
		return 0, err
	}
	if !pol.Enabled {
		return 15 * time.Second, nil
	}
	cur, err := r.Store.Cursor(ctx)
	if err != nil {
		return 0, err
	}
	sp := spiral.Policy{StepMin: pol.StepMin, StepMax: pol.StepMax, RMax: pol.RMax, Cap: pol.Cap}
	point, next, ok := spiral.Advance(spiral.State{RKm: cur.RKm, Theta: cur.Theta, StepKm: cur.StepKm}, spiral.Point{Lat: pol.OriginLat, Lng: pol.OriginLng}, sp)
	if !ok {
		cur.Lap++
		cur.RKm, cur.Theta = 0, 0
		return time.Duration(pol.DelayMs) * time.Millisecond, r.Store.SaveCursor(ctx, cur)
	}
	dry, err := r.Store.DryNearby(ctx, point.Lat, point.Lng, pol.MergeKm)
	if err != nil {
		return 0, err
	}
	if dry {
		cur.RKm, cur.Theta, cur.StepKm = next.RKm, next.Theta, next.StepKm
		return 50 * time.Millisecond, r.Store.SaveCursor(ctx, cur)
	}
	wire, fresh, err := r.probe(ctx, point, pol.Cap, cur.StepKm)
	if err != nil {
		return 0, err
	}
	observed := spiral.StepKmFromResult(fresh, pol.Cap, pol.StepMin, pol.StepMax)
	cur.StepKm = spiral.MergeStep(cur.StepKm, observed, fresh >= pol.Cap, pol.StepMin, pol.StepMax)
	cur.RKm, cur.Theta = next.RKm, next.Theta
	if err := r.Store.AddProbe(ctx, point.Lat, point.Lng, wire, fresh, cur.StepKm); err != nil {
		return 0, err
	}
	if err := r.Store.SaveCursor(ctx, cur); err != nil {
		return 0, err
	}
	log.Printf("scraper: %.4f,%.4f wire=%d new=%d step=%.0fkm r=%.0f", point.Lat, point.Lng, wire, fresh, cur.StepKm, cur.RKm)
	return time.Duration(pol.DelayMs) * time.Millisecond, nil
}

func (r *Runner) probe(ctx context.Context, p spiral.Point, cap int, step float64) (int, int, error) {
	u := fmt.Sprintf("%s?latitude=%.6f&longitude=%.6f", filterURL, p.Lat, p.Lng)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("User-Agent", "p5n-cogs/0.1")
	resp, err := r.Client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, 0, err
	}
	if resp.StatusCode != 200 {
		return 0, 0, fmt.Errorf("park4night %s", resp.Status)
	}
	var parsed struct {
		Lieux []map[string]any `json:"lieux"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return 0, 0, err
	}
	fresh := 0
	for _, row := range parsed.Lieux {
		place, raw := mapPlace(row)
		if place.ID == "" {
			continue
		}
		isNew, err := r.Store.Upsert(ctx, place, raw)
		if err != nil {
			return len(parsed.Lieux), fresh, err
		}
		if isNew {
			fresh++
		}
	}
	_ = step
	_ = cap
	return len(parsed.Lieux), fresh, nil
}

func mapPlace(row map[string]any) (store.Place, string) {
	raw, _ := json.Marshal(row)
	id := fmt.Sprint(row["id"])
	if id == "" || id == "<nil>" {
		return store.Place{}, ""
	}
	lat := num(row["latitude"])
	lng := num(row["longitude"])
	name, _ := row["name"].(string)
	if name == "" {
		name, _ = row["titre"].(string)
	}
	city, _ := row["ville"].(string)
	country, _ := row["pays"].(string)
	typ := "3"
	if c, ok := row["code"].(string); ok && c != "" {
		typ = c
	}
	var rating *float64
	if v := num(row["note_moyenne"]); v > 0 {
		rating = &v
	}
	return store.Place{
		ID: id, Lat: lat, Lng: lng, Type: typ, Rating: rating,
		Reviews: int(num(row["nb_commentaires"])),
		Name:    name, City: city, Country: country,
	}, string(raw)
}

func num(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	default:
		return 0
	}
}
