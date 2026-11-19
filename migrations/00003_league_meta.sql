-- +goose Up
-- How the stored league was generated (E1.5), so cmd/seed can tell a re-run
-- of the same league (idempotent) from a different one (needs --reset).
-- A single row: the database holds one league in v1.
CREATE TABLE league_meta (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    -- The uint64 seed bit-cast to SQLite's signed 64-bit INTEGER: store
    -- int64(seed), read back with uint64(v). Seeds >= 2^63 come back negative
    -- in a raw SQL shell, which is expected.
    seed       INTEGER NOT NULL,
    options    TEXT NOT NULL CHECK (json_valid(options)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
) STRICT;

-- +goose Down
DROP TABLE league_meta;
