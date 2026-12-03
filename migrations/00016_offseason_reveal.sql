-- +goose Up
-- Sunday's Reveal (E19.6). A row in offseason_reveals means the Reveal
-- ran and is published; it never runs again for that season.
CREATE TABLE offseason_reveals (
    season_id     TEXT PRIMARY KEY REFERENCES offseason_audits (season_id) ON DELETE CASCADE,
    revealed_at   TEXT NOT NULL,     -- RFC3339 UTC
    items_version TEXT NOT NULL      -- Registry.Version()
) STRICT;

-- One row per team: what was drawn and what applied.
CREATE TABLE offseason_draws (
    season_id       TEXT NOT NULL REFERENCES offseason_reveals (season_id) ON DELETE CASCADE,
    team_id         TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    reveal_order    INTEGER NOT NULL CHECK (reveal_order >= 1),
    final_rank      INTEGER NOT NULL CHECK (final_rank >= 1),
    slot            INTEGER CHECK (slot BETWEEN 1 AND 3),                    -- NULL when Hoppered
    item_id         TEXT REFERENCES offseason_items (id) ON DELETE RESTRICT, -- drawn; NULL when Hoppered
    applied_item_id TEXT REFERENCES offseason_items (id) ON DELETE RESTRICT, -- NULL when nothing applied
    hoppered        INTEGER NOT NULL DEFAULT 0 CHECK (hoppered IN (0, 1)),
    PRIMARY KEY (season_id, team_id),
    UNIQUE (season_id, reveal_order),
    CHECK ((hoppered = 1) = (slot IS NULL AND item_id IS NULL))
) STRICT;

-- +goose Down
DROP TABLE offseason_draws;
DROP TABLE offseason_reveals;
