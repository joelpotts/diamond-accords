-- +goose Up
-- Players in the Great Hopper's pool (E22.1). A row exists only while the
-- player is in the pool; entering and leaving are in offseason_changes
-- (hopper_out, hopper_in), so a player's history survives a return.
CREATE TABLE hopper_pool (
    player_id      TEXT PRIMARY KEY REFERENCES players (id) ON DELETE RESTRICT,
    left_team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    position       TEXT NOT NULL,          -- their lineup position when they left: 'P' makes them a former pitcher
    entered_season INTEGER NOT NULL CHECK (entered_season >= 1), -- the season number whose Reveal sent them
    entered_at     TEXT NOT NULL           -- RFC3339 UTC, the Reveal's time
) STRICT;

CREATE INDEX hopper_pool_eligible ON hopper_pool (position, entered_season);

-- +goose Down
DROP INDEX hopper_pool_eligible;
DROP TABLE hopper_pool;
