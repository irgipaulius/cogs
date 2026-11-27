"""Tests for scrape_terraclimate.py: python3 -m unittest discover -s scripts"""

import json
import sqlite3
import struct
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import scrape_terraclimate as sc  # noqa: E402

SCHEMA = """
CREATE TABLE cells(level INT, lat_i INT, lon_i INT, temp_c BLOB, precip_mm BLOB, cloud_pct BLOB,
  sunny_days INT, year_count INT, PRIMARY KEY(level, lat_i, lon_i));
CREATE TABLE climate_tiles(level INT, sy INT, sx INT, cells INT, bytes BLOB, PRIMARY KEY(level, sy, sx));
CREATE TABLE scrape_cursor(source TEXT, cursor_key TEXT, payload TEXT, updated_at TEXT,
  PRIMARY KEY(source, cursor_key));
"""


def make_db(d: Path) -> Path:
    p = d / "g.db"
    db = sqlite3.connect(p)
    db.executescript(SCHEMA)
    db.commit()
    db.close()
    return p


def cursor(p: Path):
    db = sqlite3.connect(p)
    row = db.execute("SELECT payload FROM scrape_cursor").fetchone()
    db.close()
    return json.loads(row[0]) if row else None


def write_netcdf(tc: Path, south: float):
    import netCDF4 as nc
    import numpy as np

    tc.mkdir(parents=True, exist_ok=True)
    lats = 90 - (np.arange(int((90 - south) * 24) - 24, int((90 - south) * 24)) + 0.5) / 24  # one band
    lons = -180 + (np.arange(24 * 180, 24 * 181) + 0.5) / 24  # lon 0..1
    values = {"tmax": 20.0, "tmin": 10.0, "ppt": 50.0}
    for p in sc.netcdf_paths(tc):
        var = p.name.split("_")[1]
        with nc.Dataset(p, "w") as ds:
            ds.createDimension("time", 12)
            ds.createDimension("lat", lats.size)
            ds.createDimension("lon", lons.size)
            ds.createVariable("lat", "f8", ("lat",))[:] = lats
            ds.createVariable("lon", "f8", ("lon",))[:] = lons
            v = ds.createVariable(var, "f4", ("time", "lat", "lon"), fill_value=-9999.0)
            data = np.full((12, lats.size, lons.size), values[var], dtype="f4")
            data[:, :, 0] = -9999.0  # one ocean column
            v[:] = data


class ScrapeTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.dir = Path(self.tmp.name)
        self.db = make_db(self.dir)

    def tearDown(self):
        self.tmp.cleanup()

    # Regression: a missing NetCDF (or module) used to print "advance" and move the
    # cursor past that data for good, so the job "succeeded" while filling nothing.
    def test_failed_download_fails_without_advancing(self):
        rc = sc.main(["--db", str(self.db), "--tc", str(self.dir / "tc"), "--sources", "http://127.0.0.1:9/"])
        self.assertEqual(rc, 1)
        self.assertIsNone(cursor(self.db))

    def test_missing_db_fails(self):
        rc = sc.main(["--db", str(self.dir / "nope.db"), "--tc", str(self.dir / "tc")])
        self.assertEqual(rc, 1)
        self.assertFalse((self.dir / "nope.db").exists())

    def test_band_builds_decade_mean_tiles(self):
        import zstandard as zstd

        tc = self.dir / "tc"
        write_netcdf(tc, -90.0)
        self.assertEqual(sc.main(["--db", str(self.db), "--tc", str(tc)]), 0)
        self.assertEqual(cursor(self.db), {"sy": -89})
        db = sqlite3.connect(self.db)
        n, blob = db.execute("SELECT cells, bytes FROM climate_tiles WHERE level=3 AND sy=-90 AND sx=0").fetchone()
        db.close()
        self.assertEqual(n, 24 * 23)
        raw = zstd.ZstdDecompressor().decompress(blob)
        self.assertEqual(raw[:4], b"GLK1")
        first = 20
        temp = struct.unpack_from("<12h", raw, first + 8)
        rain = struct.unpack_from("<12H", raw, first + 8 + 24)
        self.assertEqual(temp[0], 150)  # (20+10)/2 C in tenths
        self.assertEqual(rain[0], 50)


if __name__ == "__main__":
    unittest.main()
