package bake

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/irgipaulius/cogs/pkg/r2"
)

// Export writes a GeoJSONSeq of indexed places and, if tippecanoe is installed,
// bakes PMTiles and uploads pins + manifest to R2. The live map Worker keeps serving that bucket.
func Export(ctx context.Context, db *sql.DB, dir string, r2c *r2.Client) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	seq := filepath.Join(dir, "pins.geojsonseq")
	f, err := os.Create(seq)
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `SELECT place_id, lng, lat, type FROM places`)
	if err != nil {
		f.Close()
		return err
	}
	n := 0
	for rows.Next() {
		var id, typ string
		var lng, lat float64
		if err := rows.Scan(&id, &lng, &lat, &typ); err != nil {
			rows.Close()
			f.Close()
			return err
		}
		fmt.Fprintf(f, `{"type":"Feature","geometry":{"type":"Point","coordinates":[%.6f,%.6f]},"properties":{"id":"%s","t":"%s"}}`+"\n", lng, lat, id, typ)
		n++
	}
	rows.Close()
	f.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	log.Printf("bake: exported %d places", n)
	tip, err := exec.LookPath("tippecanoe")
	if err != nil {
		log.Print("bake: tippecanoe not installed — geojsonseq only")
		return nil
	}
	ver := time.Now().UnixMilli()
	out := filepath.Join(dir, fmt.Sprintf("pins-v%d.pmtiles", ver))
	cmd := exec.CommandContext(ctx, tip,
		"-o", out, "--minimum-zoom=0", "--maximum-zoom=9", "-l", "pins", "-r1",
		"--cluster-densest-as-needed", "--cluster-distance=10", "--cluster-maxzoom=8",
		"--no-feature-limit", "--no-tile-size-limit", "--include=id", "--include=t", "--force", seq)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if r2c == nil {
		log.Printf("bake: %s (no R2 credentials, not uploaded)", out)
		return nil
	}
	body, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	key := filepath.Base(out)
	if err := r2c.PutBytes(ctx, key, body, "application/vnd.pmtiles"); err != nil {
		return err
	}
	manifest := fmt.Sprintf(`{"version":%d,"built_at":"%s","place_count":%d,"file":"%s","r2_key":"%s","max_zoom":9}`,
		ver, time.Now().UTC().Format(time.RFC3339), n, key, key)
	if err := r2c.PutBytes(ctx, "manifest.json", []byte(manifest), "application/json"); err != nil {
		return err
	}
	log.Printf("bake: uploaded %s", key)
	return nil
}
