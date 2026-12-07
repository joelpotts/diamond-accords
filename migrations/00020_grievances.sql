-- +goose Up
-- Grievances (E21.1): every team files one against a division rival when a
-- season is created. The stakes text is copied in, so editing
-- content/grievances/stakes.txt never changes an old season. The verdict
-- is decided by the Audit (E21.2).
CREATE TABLE grievances (
    season_id    TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    plaintiff_id TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    defendant_id TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    stakes       TEXT NOT NULL,
    stakes_index INTEGER NOT NULL CHECK (stakes_index >= 0),
    verdict      TEXT CHECK (verdict IN ('upheld', 'dismissed')), -- E21.2, Saturday
    decided_at   TEXT,
    PRIMARY KEY (season_id, plaintiff_id),
    UNIQUE (season_id, defendant_id),
    CHECK (plaintiff_id <> defendant_id)
) STRICT;

-- +goose Down
DROP TABLE grievances;
