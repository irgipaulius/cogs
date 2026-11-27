package state

import (
	"database/sql"
	"time"
)

// SetHealth records the running app's runtime health. It notifies watchers only
// when healthy or detail changes, since cogs up calls it every supervise tick.
func (s *Store) SetHealth(appID string, healthy bool, detail string) error {
	h := 0
	if healthy {
		h = 1
		detail = ""
	}
	var prevH int
	var prevD string
	err := s.db.QueryRow(`SELECT healthy, detail FROM app_health WHERE app_id=?`, appID).Scan(&prevH, &prevD)
	changed := err == sql.ErrNoRows || (err == nil && (prevH != h || prevD != detail))
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	_, err = s.db.Exec(`
INSERT INTO app_health(app_id, healthy, detail, checked_at) VALUES(?,?,?,?)
ON CONFLICT(app_id) DO UPDATE SET healthy=excluded.healthy, detail=excluded.detail, checked_at=excluded.checked_at`,
		appID, h, detail, time.Now().UTC().Format(time.RFC3339))
	if err == nil && changed {
		s.notify()
	}
	return err
}
