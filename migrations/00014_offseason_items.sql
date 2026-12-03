-- +goose Up
-- The item registry and the offseason ledger (E19.1). Item factions and
-- origins are content only: never stored.

-- How and when each ability was gained: "forgets the oldest" and history.
ALTER TABLE player_abilities ADD COLUMN acquired_season INTEGER NOT NULL DEFAULT 0 CHECK (acquired_season >= 0);
ALTER TABLE player_abilities ADD COLUMN source TEXT NOT NULL DEFAULT 'generated';

-- Every item, data and code, upserted from the registry before each Audit
-- and Reveal (like abilities), so old ledger rows keep a name.
CREATE TABLE offseason_items (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL,
    kind        TEXT NOT NULL,
    impl        TEXT NOT NULL CHECK (impl IN ('data', 'code')),
    version     INTEGER NOT NULL CHECK (version >= 1)
) STRICT;

-- The ledger: one row per applied change, in Reveal order. before/after
-- hold hidden attribute values: never SELECT * from a public read.
-- source and kind are checked in Go (offseason.ChangeKinds), so later
-- stories add kinds without rebuilding the table.
CREATE TABLE offseason_changes (
    season_id     TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE, -- the season whose offseason it is
    seq           INTEGER NOT NULL CHECK (seq >= 1),
    reveal_order  INTEGER NOT NULL CHECK (reveal_order >= 1),
    team_id       TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    source        TEXT NOT NULL,
    item_id       TEXT,                   -- an item or team-ability ID; NULL for the Hopper
    kind          TEXT NOT NULL,
    player_id     TEXT REFERENCES players (id) ON DELETE RESTRICT,
    other_team_id TEXT REFERENCES teams (id) ON DELETE RESTRICT,
    targets       TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(targets)),
    before        TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(before)),
    after         TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(after)),
    revealed_at   TEXT NOT NULL,          -- RFC3339 UTC
    PRIMARY KEY (season_id, seq)
) STRICT;

CREATE INDEX offseason_changes_team ON offseason_changes (team_id, season_id);
CREATE INDEX offseason_changes_player ON offseason_changes (player_id) WHERE player_id IS NOT NULL;

-- +goose Down
DROP INDEX offseason_changes_player;
DROP INDEX offseason_changes_team;
DROP TABLE offseason_changes;
DROP TABLE offseason_items;
ALTER TABLE player_abilities DROP COLUMN source;
ALTER TABLE player_abilities DROP COLUMN acquired_season;
