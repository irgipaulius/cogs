# park5night (CoGS)

SQLite on the host is the source of truth. The live map at `park5night.hyperreader.eu` keeps serving PMTiles from R2. This app scrapes, stores, and bakes.

Scraper is **off** until `POST /api/scrape {"enabled":true}`. Turning knobs (delay, step bounds) does not reset `r_km` / `theta`.

## Import the old database once

The sqlite file is not in git. On the dev machine it is `park5night/exports/p5n.sqlite`. Copy that file onto the server, then:

```bash
cd apps/park5night
cp .env.example .env
go run ./cmd/app import -env .env -source /path/to/p5n.sqlite
```

If `crawler_state.sweep_r_km` exists, the spiral cursor is copied. Places use `INSERT OR IGNORE`.

`serve` also imports automatically when the new DB is empty and `COGS_SEED_SQLITE` is set.

## Run

```bash
go run ./cmd/app serve -env .env
```

| Route | |
|---|---|
| `GET /api/places/{id}` | one place |
| `GET /api/places?west&south&east&north&type&limit` | viewport |
| `GET /api/stats` | count + cursor + policy |
| `POST /api/scrape` | enable / retune without rewinding |
| `POST /api/tiles/bake` | geojsonseq + tippecanoe + R2 manifest |

Bake needs `tippecanoe` on PATH and R2 keys in `.env` (`COGS_R2_*`, bucket `p5n-tiles`).

## Deploy

Registered in `cogs.workspace.json` on port **18790**. UI host is `park5night-ops.hyperreader.eu` so launch does not replace the current map Worker. API host is `park5night-api.hyperreader.eu`.

```bash
cogs launch park5night -y    # first time, from repo root — DevOps agent on the server
cogs redeploy park5night     # later ships
```
