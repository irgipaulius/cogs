# p5n

Host SQLite, rate-limited spiral scrape, and PMTiles bake. The website stays at `park5night.hyperreader.eu` (the existing map Worker and R2 tiles). This CoGS app is the API.

Scraper is off until `POST /api/scrape {"enabled":true}`. Changing delay or step bounds does not reset the spiral cursor.

## Import the old database once

The sqlite file is not in git. On the dev machine it is `park5night/exports/p5n.sqlite`. Copy it to the server, then:

```bash
cd apps/p5n
cp .env.example .env
go run ./cmd/app import -env .env -source /path/to/p5n.sqlite
```

`serve` imports automatically when the new database is empty and `COGS_SEED_SQLITE` is set.

## Run

```bash
go run ./cmd/app serve -env .env
```

| Route | |
|---|---|
| `GET /api/places/{id}` | one place |
| `GET /api/places?west&south&east&north&type&limit` | viewport |
| `GET /api/stats` | count, cursor, policy |
| `POST /api/scrape` | enable or retune without rewinding |
| `POST /api/tiles/bake` | geojsonseq, tippecanoe, R2 manifest |

Bake needs `tippecanoe` on PATH and `COGS_R2_*` in `.env` (bucket `p5n-tiles`).

## Deploy

Port **18790**. API: `p5n-api.hyperreader.eu`. `p5n.hyperreader.eu` is only a status page. Do not point this app at `park5night.hyperreader.eu`.

```bash
cogs launch p5n -y
cogs redeploy p5n
```
