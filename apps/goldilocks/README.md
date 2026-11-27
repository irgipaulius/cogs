# Goldilocks (CoGS app)

World climate map backed by SQLite on your server: leveled cells, baked JSON tiles, MinIO cache, and a background TerraClimate scraper for native ~4.6 km data.

## Local (host)

```bash
cd apps/goldilocks
GOWORK=off go run ./cmd/app migrate -env .env.example
GOWORK=off go run ./cmd/app seed -env .env.example \
  -source /path/to/WIP_map/data/goldilocks.sqlite \
  -areas public/data/areas.json
GOWORK=off COGS_LISTEN=127.0.0.1:18788 COGS_DB_PATH=./data/goldilocks.db \
  go run ./cmd/app serve -env .env.example
```

Open http://127.0.0.1:18788/

## Docker (workspace stack)

From the CoGS repo root:

```bash
docker compose up --build -d goldilocks-api
```

API and UI: http://127.0.0.1:18788/health  
Seed mount: `WIP_map/data/goldilocks.sqlite` → `/seed/goldilocks.sqlite` (first boot imports automatically).

## API

| Route | Purpose |
|-------|---------|
| `GET /world/overview.json` | 2° cells (same shape as static Goldilocks) |
| `GET /world/t/{south}_{west}.json` | 0.5° cells in a 10° tile |
| `GET /api/tiles/{z}/{x}/{y}` | Map tile with level fallback |
| `GET /api/cells?country=&s=&w=&n=&e=` | Filtered cell rows |

## Scraper

`scripts/scrape_terraclimate.py` fills level 3 (1/24°, ~4.6 km) climate tiles from
TerraClimate 2016–2025. The app runs it every ~45 s; each run does one step:

1. download the next missing TerraClimate NetCDF (30 files, ~5 GB, resumable
   `.part`) into `COGS_TC_PATH` (default `data/terraclimate`), then
2. build one 1° latitude band per run (decade monthly means of (tmax+tmin)/2
   and precipitation) into `climate_tiles`. When all 180 bands are done the
   NetCDFs are deleted.

It needs Python 3 with sqlite3, numpy, netCDF4, certifi and zstandard. `cogs.app.toml`
declares them (`requires_*`, see `docs/requires.md`), so CoGS checks and installs
them during reconcile. `sh scripts/python.sh scripts/scrape_terraclimate.py --check`
checks by hand; `COGS_PYTHON` picks the interpreter.

A failing run exits non-zero without moving its cursor. The app reports each run
as job `scraper` in `/health` (`degraded: true` with the error), and CoGS shows the
app as **Unhealthy** in the dashboard. Failed runs back off up to 15 minutes.

Tests: `python3 -m unittest discover -s scripts` (needs the modules above).
