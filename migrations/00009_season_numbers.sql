-- +goose Up
-- Season numbers (E16.3): a persistent-league season has a number N (1, 2,
-- ...) and a link to season N-1. NULL for random-league seasons and the
-- exhibition season.
ALTER TABLE seasons ADD COLUMN number INTEGER CHECK (number IS NULL OR number >= 1);
ALTER TABLE seasons ADD COLUMN previous_season_id TEXT REFERENCES seasons (id) ON DELETE RESTRICT;
CREATE UNIQUE INDEX seasons_number ON seasons (number) WHERE number IS NOT NULL;

-- The roster snapshot: the player's attributes version and everything an
-- offseason item can change that isn't versioned, as they were when the
-- season was created. NULL: use the live rows (older seasons, exhibition).
ALTER TABLE roster_entries ADD COLUMN attributes_version INTEGER;
ALTER TABLE roster_entries ADD COLUMN snapshot TEXT CHECK (snapshot IS NULL OR json_valid(snapshot));

-- +goose Down
ALTER TABLE roster_entries DROP COLUMN snapshot;
ALTER TABLE roster_entries DROP COLUMN attributes_version;
DROP INDEX seasons_number;
ALTER TABLE seasons DROP COLUMN previous_season_id;
ALTER TABLE seasons DROP COLUMN number;
