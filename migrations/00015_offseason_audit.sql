-- +goose Up
-- Saturday's Audit (E18.4). A season with an offseason_audits row is
-- audited: its stats are unsealed (E17.1) and the Audit never runs again.
CREATE TABLE offseason_audits (
    season_id          TEXT PRIMARY KEY REFERENCES seasons (id) ON DELETE CASCADE,
    audited_at         TEXT NOT NULL,          -- RFC3339 UTC
    categories_version TEXT NOT NULL,          -- CategoryPool.Version()
    items_version      TEXT NOT NULL           -- Registry.Version()
) STRICT;

-- The week's drawn categories and their awards. Names are copied so an
-- old award reads the same after the content changes.
CREATE TABLE offseason_categories (
    season_id        TEXT NOT NULL REFERENCES offseason_audits (season_id) ON DELETE CASCADE,
    category_id      TEXT NOT NULL,
    draw_order       INTEGER NOT NULL CHECK (draw_order BETWEEN 1 AND 8),
    name             TEXT NOT NULL,
    award            TEXT NOT NULL,
    kind             TEXT NOT NULL CHECK (kind IN ('serious', 'goofy')),
    scope            TEXT NOT NULL CHECK (scope IN ('team', 'player')),
    winner_team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    winner_player_id TEXT REFERENCES players (id) ON DELETE RESTRICT, -- player scope only
    value            REAL NOT NULL,
    display          TEXT NOT NULL,            -- Metric.Display(value): "41", ".287", "463 ft"
    tied             INTEGER NOT NULL DEFAULT 0 CHECK (tied IN (0, 1)),
    ranks            TEXT NOT NULL CHECK (json_valid(ranks)), -- []Ranked, every team
    PRIMARY KEY (season_id, category_id),
    UNIQUE (season_id, draw_order)
) STRICT;

-- Each team's three known-for categories, best first. Every team has
-- them, a Hoppered one too.
CREATE TABLE offseason_known_for (
    season_id   TEXT NOT NULL REFERENCES offseason_audits (season_id) ON DELETE CASCADE,
    team_id     TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    slot        INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 3),
    category_id TEXT NOT NULL,
    rank        INTEGER NOT NULL CHECK (rank >= 1),
    PRIMARY KEY (season_id, team_id, slot),
    UNIQUE (season_id, team_id, category_id),
    FOREIGN KEY (season_id, category_id) REFERENCES offseason_categories (season_id, category_id)
) STRICT;

-- One candidate per known-for slot; none for a Hoppered team, and fewer
-- than three while the item pool is small (before E19.2).
CREATE TABLE offseason_candidates (
    season_id TEXT NOT NULL,
    team_id   TEXT NOT NULL,
    slot      INTEGER NOT NULL,
    item_id   TEXT NOT NULL REFERENCES offseason_items (id) ON DELETE RESTRICT,
    targets   TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(targets)), -- Saturday's preview (offseason.Targets)
    PRIMARY KEY (season_id, team_id, slot),
    UNIQUE (season_id, team_id, item_id),
    FOREIGN KEY (season_id, team_id, slot) REFERENCES offseason_known_for (season_id, team_id, slot) ON DELETE CASCADE
) STRICT;

-- +goose Down
DROP TABLE offseason_candidates;
DROP TABLE offseason_known_for;
DROP TABLE offseason_categories;
DROP TABLE offseason_audits;
