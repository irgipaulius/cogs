#!/usr/bin/env python3
"""Fill Goldilocks level 3 (1/24 deg) climate tiles from TerraClimate.

Each run does one step and exits:
  * download the next missing TerraClimate NetCDF (resumable, into --tc), or
  * build the next 1 deg latitude band: 2016-2025 monthly means of
    (tmax+tmin)/2 and ppt, packed as zstd GLK1 tiles in climate_tiles.

Any problem exits non-zero with a one-line message and leaves the cursor where
it was, so the job reports failing instead of skipping data.
"""

from __future__ import annotations

import argparse
import json
import math
import os
import struct
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

try:
    import sqlite3
except ImportError:  # FreeBSD ships the sqlite3 module as a separate package
    sqlite3 = None

MONTHS = 12
LEVEL = 3
LEVEL_PARENT = 2
STEP = 1.0 / 24.0
STEP_PARENT = 0.125
YEARS = list(range(2016, 2026))
VARS = ("tmax", "tmin", "ppt")
SOURCES = (
    "https://thredds.northwestknowledge.net/thredds/fileServer/TERRACLIMATE_ALL/data/",
    "https://climate.northwestknowledge.net/TERRACLIMATE-DATA/",
)
CURSOR_SOURCE = "terraclimate"
CURSOR_KEY = "band_v1"
GLK_MAGIC = b"GLK1"


class ScrapeError(Exception):
    pass


def import_deps():
    if sqlite3 is None:
        raise ScrapeError("missing Python module: sqlite3 (install the app's requires_* packages)")
    try:
        import numpy  # noqa: F401
        # netCDF4 imports certifi, but some OS packages (FreeBSD py311-netCDF4)
        # do not depend on it; check it by name so the error names it.
        import certifi  # noqa: F401
        import netCDF4  # noqa: F401
        import zstandard  # noqa: F401
    except ImportError as e:
        raise ScrapeError(f"missing Python module: {e.name} (install the app's requires_* packages)")


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--db")
    ap.add_argument("--tc", default="data/terraclimate")
    ap.add_argument("--check", action="store_true", help="exit 0 when sqlite3, numpy, netCDF4 and zstandard import")
    ap.add_argument("--sources", default=os.environ.get("COGS_TC_SOURCES", ""), help="comma-separated base URLs")
    args = ap.parse_args(argv)
    try:
        import_deps()
        if args.check:
            print("scrape: dependencies ok")
            return 0
        if not args.db:
            raise ScrapeError("--db is required")
        sources = [s.strip() for s in args.sources.split(",") if s.strip()] or list(SOURCES)
        print(run(Path(args.db), Path(args.tc), sources))
        return 0
    except ScrapeError as e:
        print(f"scrape: {e}", file=sys.stderr)
        return 1


def run(db_path: Path, tc: Path, sources: list[str]) -> str:
    if not db_path.exists():
        raise ScrapeError(f"database {db_path} does not exist")
    db = sqlite3.connect(db_path, timeout=60)
    try:
        db.execute("PRAGMA busy_timeout=60000")
        sy = read_cursor(db)
        if sy >= 90:
            removed = remove_netcdf(tc)
            return "scrape: level 3 complete" + (f", removed {removed} NetCDF files" if removed else "")
        missing = [p for p in netcdf_paths(tc) if not p.exists()]
        if missing:
            return download(missing[0], sources, len(missing))
        t0 = time.time()
        tiles, cells = build_band(db, tc, sy)
        write_cursor(db, sy + 1)
        db.commit()
        return f"scrape: band {sy}..{sy + 1} tiles={tiles} cells={cells} in {time.time() - t0:.1f}s"
    finally:
        db.close()


def netcdf_paths(tc: Path) -> list[Path]:
    return [tc / f"TerraClimate_{var}_{year}.nc" for year in YEARS for var in VARS]


def remove_netcdf(tc: Path) -> int:
    n = 0
    for p in netcdf_paths(tc):
        if p.exists():
            p.unlink()
            n += 1
    return n


def download(dest: Path, sources: list[str], remaining: int) -> str:
    dest.parent.mkdir(parents=True, exist_ok=True)
    part = dest.with_name(dest.name + ".part")
    errors = []
    for base in sources:
        try:
            t0 = time.time()
            size = fetch_resumable(base + dest.name, part)
            part.rename(dest)
            return f"scrape: downloaded {dest.name} ({size / 1e6:.0f} MB in {time.time() - t0:.0f}s, {remaining - 1} left)"
        except (OSError, urllib.error.URLError, ScrapeError) as e:
            errors.append(f"{base}: {e}")
    raise ScrapeError(f"download {dest.name} failed: " + "; ".join(errors))


def fetch_resumable(url: str, part: Path) -> int:
    have = part.stat().st_size if part.exists() else 0
    req = urllib.request.Request(url, headers={"User-Agent": "goldilocks-scraper"})
    if have:
        req.add_header("Range", f"bytes={have}-")
    with urllib.request.urlopen(req, timeout=60) as resp:
        if have and resp.status != 206:
            have = 0  # server ignored Range; start over
        length = resp.headers.get("Content-Length")
        total = have + int(length) if length else None
        with open(part, "ab" if have else "wb") as f:
            while True:
                chunk = resp.read(1 << 20)
                if not chunk:
                    break
                f.write(chunk)
    size = part.stat().st_size
    if total is not None and size != total:
        raise ScrapeError(f"short download ({size} of {total} bytes), will resume")
    return size


def read_cursor(db: sqlite3.Connection) -> int:
    row = db.execute(
        "SELECT payload FROM scrape_cursor WHERE source=? AND cursor_key=?", (CURSOR_SOURCE, CURSOR_KEY)
    ).fetchone()
    return int(json.loads(row[0])["sy"]) if row and row[0] else -90


def write_cursor(db: sqlite3.Connection, sy: int) -> None:
    db.execute(
        """
        INSERT INTO scrape_cursor(source, cursor_key, payload, updated_at)
        VALUES(?, ?, ?, datetime('now'))
        ON CONFLICT(source, cursor_key) DO UPDATE SET payload=excluded.payload, updated_at=excluded.updated_at
        """,
        (CURSOR_SOURCE, CURSOR_KEY, json.dumps({"sy": sy})),
    )


def cell_index(step: float, lat: float, lon: float) -> tuple[int, int]:
    li = int(math.floor((90.0 - lat) / step))
    lj = int(math.floor((lon + 180.0) / step))
    return min(max(li, 0), int(180 / step) - 1), min(max(lj, 0), int(360 / step) - 1)


def parent_cells(db: sqlite3.Connection, south: float, north: float) -> dict:
    lo, _ = cell_index(STEP_PARENT, north - 1e-9, 0)
    hi, _ = cell_index(STEP_PARENT, south + 1e-9, 0)
    out = {}
    for li, lj, cloud_b, sunny in db.execute(
        "SELECT lat_i, lon_i, cloud_pct, sunny_days FROM cells WHERE level=? AND lat_i BETWEEN ? AND ?",
        (LEVEL_PARENT, lo, hi),
    ):
        cloud = list(cloud_b[:MONTHS]) if cloud_b and len(cloud_b) >= MONTHS else None
        out[(li, lj)] = (cloud, int(sunny) if sunny is not None else None)
    return out


def build_band(db: sqlite3.Connection, tc: Path, sy: int) -> tuple[int, int]:
    import netCDF4 as nc
    import numpy as np
    import zstandard as zstd

    south, north = float(sy), float(sy + 1)
    with nc.Dataset(tc / f"TerraClimate_tmax_{YEARS[0]}.nc") as sample:
        lats = np.asarray(sample.variables["lat"][:])
        lons = np.asarray(sample.variables["lon"][:])
    rows = np.where((lats >= south) & (lats < north))[0]
    if rows.size == 0:
        return 0, 0
    lat_sl = slice(int(rows[0]), int(rows[-1]) + 1)
    band_lats = lats[lat_sl]

    shape = (MONTHS, band_lats.size, lons.size)
    t_acc, p_acc = np.zeros(shape), np.zeros(shape)
    t_cnt, p_cnt = np.zeros(shape), np.zeros(shape)
    for year in YEARS:
        vals = {}
        for var in VARS:
            path = tc / f"TerraClimate_{var}_{year}.nc"
            try:
                with nc.Dataset(path) as ds:
                    vals[var] = np.ma.filled(ds.variables[var][:, lat_sl, :].astype(np.float64), np.nan)
            except (OSError, KeyError) as e:
                raise ScrapeError(f"read {path.name}: {e}")
        tmean = (vals["tmax"] + vals["tmin"]) / 2.0
        ok_t, ok_p = np.isfinite(tmean), np.isfinite(vals["ppt"])
        t_acc += np.where(ok_t, tmean, 0.0)
        p_acc += np.where(ok_p, vals["ppt"], 0.0)
        t_cnt += ok_t
        p_cnt += ok_p

    with np.errstate(invalid="ignore", divide="ignore"):
        temp = np.where(t_cnt > 0, np.rint(t_acc / t_cnt * 10), 0).astype(np.int16)
        rain = np.where(p_cnt > 0, np.rint(p_acc / p_cnt), 0).clip(0, 65535).astype(np.uint16)
    land = (t_cnt > 0).any(axis=0)
    parents = parent_cells(db, south, north)
    comp = zstd.ZstdCompressor(level=3)

    tiles = cells_total = 0
    for sx in range(-180, 180):
        cols = np.where((lons >= sx) & (lons < sx + 1))[0]
        cells = []
        for i in range(band_lats.size - 1, -1, -1):  # south to north
            for j in cols:
                if not land[i, j]:
                    continue
                lat, lon = float(band_lats[i]), float(lons[j])
                cloud, sunny = parents.get(cell_index(STEP_PARENT, lat, lon), (None, None))
                cells.append((lat, lon, temp[:, i, j], rain[:, i, j], cloud, sunny))
        if not cells:
            continue
        cells.sort(key=lambda c: (c[0], c[1]))
        db.execute(
            """
            INSERT INTO climate_tiles(level, sy, sx, cells, bytes) VALUES(?,?,?,?,?)
            ON CONFLICT(level, sy, sx) DO UPDATE SET cells=excluded.cells, bytes=excluded.bytes
            """,
            (LEVEL, sy, sx, len(cells), comp.compress(encode_glk1(STEP, float(sy), float(sx), cells))),
        )
        tiles += 1
        cells_total += len(cells)
    return tiles, cells_total


def encode_glk1(step: float, sy: float, sx: float, cells: list) -> bytes:
    buf = bytearray(GLK_MAGIC)
    buf += struct.pack("<fffI", step, sy, sx, len(cells))
    for lat, lon, temp, rain, cloud, sunny in cells:
        buf += struct.pack("<ii", int(round(lat * 1e6)), int(round(lon * 1e6)))
        buf += struct.pack("<12h", *(int(v) for v in temp))
        buf += struct.pack("<12H", *(int(v) for v in rain))
        buf += bytes(min(254, int(cloud[m])) if cloud else 255 for m in range(MONTHS))
        buf += struct.pack("<H", 0xFFFF if sunny is None else int(sunny))
    return bytes(buf)


if __name__ == "__main__":
    raise SystemExit(main())
