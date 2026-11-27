-- +goose Up
CREATE TABLE app_meta (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

INSERT INTO app_meta (key, value) VALUES ('schema', 'sweet-spot-v1');

-- +goose Down
DROP TABLE IF EXISTS app_meta;