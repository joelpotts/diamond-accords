-- +goose Up
-- Where the stored league came from (E16.2): 'random' (cmd/seed --teams) or
-- 'file' (config/league.yaml). config_hash is the SHA-256 of the league file
-- the database was last checked against; the file itself isn't stored (its
-- sponsors stay behind the scenes).
ALTER TABLE league_meta ADD COLUMN source TEXT NOT NULL DEFAULT 'random'
    CHECK (source IN ('random', 'file'));
ALTER TABLE league_meta ADD COLUMN config_hash TEXT;

-- +goose Down
ALTER TABLE league_meta DROP COLUMN config_hash;
ALTER TABLE league_meta DROP COLUMN source;
