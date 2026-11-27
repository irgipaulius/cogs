-- +goose Up
CREATE TABLE meta (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- Indexed place row. Heavy JSON lives in place_details.
CREATE TABLE places (
  place_id TEXT PRIMARY KEY,
  lat REAL NOT NULL,
  lng REAL NOT NULL,
  geohash6 TEXT NOT NULL,
  type TEXT NOT NULL DEFAULT '3',
  rating REAL,
  review_count INTEGER NOT NULL DEFAULT 0,
  name TEXT,
  city TEXT,
  country TEXT,
  updated_at TEXT NOT NULL
);

CREATE INDEX idx_places_lat_lng ON places(lat, lng);
CREATE INDEX idx_places_geohash6 ON places(geohash6);
CREATE INDEX idx_places_type ON places(type);
CREATE INDEX idx_places_country ON places(country);

CREATE TABLE place_details (
  place_id TEXT PRIMARY KEY,
  payload_json TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

-- Spiral cursor. Policy edits must never reset r_km / theta.
CREATE TABLE scrape_cursor (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  r_km REAL NOT NULL DEFAULT 0,
  theta REAL NOT NULL DEFAULT 0,
  step_km REAL NOT NULL DEFAULT 28,
  lap INTEGER NOT NULL DEFAULT 1,
  updated_at TEXT NOT NULL
);

INSERT INTO scrape_cursor (id, updated_at) VALUES (1, datetime('now'));

-- Tunables. Changing these does not rewind the cursor.
CREATE TABLE scrape_policy (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  enabled INTEGER NOT NULL DEFAULT 0,
  delay_ms INTEGER NOT NULL DEFAULT 400,
  step_min_km REAL NOT NULL DEFAULT 10,
  step_max_km REAL NOT NULL DEFAULT 130,
  merge_km REAL NOT NULL DEFAULT 22,
  filter_cap INTEGER NOT NULL DEFAULT 100,
  origin_lat REAL NOT NULL DEFAULT 51,
  origin_lng REAL NOT NULL DEFAULT 10,
  r_max_km REAL NOT NULL DEFAULT 22000
);

INSERT INTO scrape_policy (id) VALUES (1);

CREATE TABLE probes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  lat REAL NOT NULL,
  lng REAL NOT NULL,
  wire_count INTEGER NOT NULL,
  new_count INTEGER NOT NULL,
  step_km REAL NOT NULL,
  queried_at TEXT NOT NULL
);

CREATE INDEX idx_probes_lat_lng ON probes(lat, lng);

-- +goose Down
DROP TABLE probes;
DROP TABLE scrape_policy;
DROP TABLE scrape_cursor;
DROP TABLE place_details;
DROP TABLE places;
DROP TABLE meta;
