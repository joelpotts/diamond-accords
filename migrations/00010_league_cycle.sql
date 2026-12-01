-- +goose Up
-- The weekly cycle (E16.4): where the persistent league is in its week.
ALTER TABLE league_meta ADD COLUMN cycle_state TEXT
    CHECK (cycle_state IS NULL OR cycle_state IN ('running', 'closed', 'audited', 'revealed'));
ALTER TABLE league_meta ADD COLUMN cycle_season_id TEXT REFERENCES seasons (id) ON DELETE RESTRICT;
ALTER TABLE league_meta ADD COLUMN cycle_updated_at TEXT;

-- Set by the close step: the season's standings are final.
ALTER TABLE seasons ADD COLUMN closed_at TEXT;

-- One row per season and step: done (in the step's own transaction) or
-- failed (written after the step's transaction rolled back). season_id has
-- no foreign key: a failed first_season names the season S1 that its
-- rolled-back transaction would have created.
CREATE TABLE cycle_steps (
    season_id       TEXT NOT NULL,
    step            TEXT NOT NULL CHECK (step IN ('first_season', 'close', 'audit', 'reveal', 'next_season')),
    status          TEXT NOT NULL CHECK (status IN ('done', 'failed')),
    due_at          TEXT NOT NULL,
    attempts        INTEGER NOT NULL CHECK (attempts >= 1),
    last_error      TEXT,
    last_attempt_at TEXT NOT NULL,
    done_at         TEXT,
    PRIMARY KEY (season_id, step)
) STRICT;

-- +goose Down
DROP TABLE cycle_steps;
ALTER TABLE seasons DROP COLUMN closed_at;
ALTER TABLE league_meta DROP COLUMN cycle_updated_at;
ALTER TABLE league_meta DROP COLUMN cycle_season_id;
ALTER TABLE league_meta DROP COLUMN cycle_state;
