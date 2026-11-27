package store

import (
	"context"
	"database/sql"
	"fmt"
)

// ImportLegacy copies places (and the spiral cursor, if present) from an old p5n sqlite.
// INSERT OR IGNORE so a second run does not duplicate or rewind work.
func ImportLegacy(ctx context.Context, dst *sql.DB, path string) (int, error) {
	if _, err := dst.ExecContext(ctx, `ATTACH DATABASE ? AS legacy`, path); err != nil {
		return 0, fmt.Errorf("attach: %w", err)
	}
	defer dst.ExecContext(ctx, `DETACH DATABASE legacy`)

	res, err := dst.ExecContext(ctx, `
		INSERT OR IGNORE INTO places (place_id, lat, lng, geohash6, type, rating, review_count, name, city, country, updated_at)
		SELECT place_id, lat, lng,
		       COALESCE(NULLIF(geohash6, ''), printf('%.5f,%.5f', lat, lng)),
		       COALESCE(type, '3'), rating, COALESCE(review_count, 0),
		       name, city, country, COALESCE(updated_at, datetime('now'))
		FROM legacy.places
		WHERE lat IS NOT NULL AND lng IS NOT NULL`)
	if err != nil {
		return 0, fmt.Errorf("copy places: %w", err)
	}
	n, _ := res.RowsAffected()

	// Resume the old spiral when those columns exist. Ignore if the legacy file is places-only.
	_, _ = dst.ExecContext(ctx, `
		UPDATE scrape_cursor SET
		  r_km = (SELECT sweep_r_km FROM legacy.crawler_state WHERE id = 1),
		  theta = (SELECT sweep_theta FROM legacy.crawler_state WHERE id = 1),
		  step_km = CASE
		    WHEN (SELECT sweep_step_km FROM legacy.crawler_state WHERE id = 1) > 0
		    THEN (SELECT sweep_step_km FROM legacy.crawler_state WHERE id = 1)
		    ELSE step_km END
		WHERE EXISTS (
		  SELECT 1 FROM pragma_table_info('crawler_state', 'legacy') WHERE name = 'sweep_r_km'
		)`)

	_, err = dst.ExecContext(ctx, `
		INSERT INTO meta (key, value) VALUES ('legacy_import', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, path)
	return int(n), err
}

func NeedsImport(ctx context.Context, db *sql.DB) (bool, error) {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM places`).Scan(&n); err != nil {
		return false, err
	}
	return n == 0, nil
}
