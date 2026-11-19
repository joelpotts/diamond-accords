-- +goose Up
-- Games and their event logs (E6.1). Games are event-sourced (D3): a game's
-- game_events rows, in seq order, are the whole game; every other view
-- (box score, standings, live state) is derived from them. Each game keeps
-- what is needed to replay it exactly: seed, engine version and the setup
-- snapshot (D10).
--
-- No partitioning: SQLite has none, and ~2M events a season is fine in one
-- table behind the (game_id, seq) primary key.

CREATE TABLE games (
    id             TEXT PRIMARY KEY,                -- 2026-S1-G0457; exhibitions EX-<ulid>
    season_id      TEXT REFERENCES seasons (id) ON DELETE RESTRICT, -- NULL for exhibitions
    kind           TEXT NOT NULL DEFAULT 'season' CHECK (kind IN ('season', 'exhibition')),
    game_day       INTEGER,
    away_team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    home_team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    scheduled_at   TEXT,                            -- RFC3339 UTC
    -- failed: broke (engine error, panic, replay mismatch), needs a human.
    -- aborted: deliberately stopped by an admin. Neither is recovered (E3.4)
    -- or counted in standings.
    status         TEXT NOT NULL DEFAULT 'scheduled'
                   CHECK (status IN ('scheduled', 'in_progress', 'final', 'failed', 'aborted')),
    -- The uint64 seed bit-cast to a signed INTEGER: store int64(seed), read
    -- back uint64(v). Seeds >= 2^63 look negative in a SQL shell.
    seed           INTEGER NOT NULL,
    engine_version TEXT NOT NULL,
    schema_version INTEGER NOT NULL,                -- events.SchemaVersion
    hooks          TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(hooks)),
    -- Full rosters, attributes and park as played. Holds hidden attributes:
    -- never return it from a public endpoint.
    setup_snapshot TEXT NOT NULL CHECK (json_valid(setup_snapshot)),
    final_state    TEXT CHECK (final_state IS NULL OR json_valid(final_state)), -- NULL for failed games
    failure_reason TEXT,                            -- set only when status = 'failed'
    away_score     INTEGER,
    home_score     INTEGER,
    innings        INTEGER,
    started_at     TEXT,
    ended_at       TEXT,
    created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    CHECK (away_team_id <> home_team_id),
    CHECK (season_id IS NOT NULL OR kind = 'exhibition')
) STRICT;

CREATE INDEX games_season_scheduled ON games (season_id, scheduled_at);
CREATE INDEX games_status ON games (status);

-- The game log: append-only, one row per envelope (§7.1). It holds every
-- envelope field, so a row rebuilds the identical envelope (E5.4 fallback,
-- E7.8 replay). Only ON DELETE CASCADE (dev resets) ever removes rows.
CREATE TABLE game_events (
    game_id     TEXT NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    seq         INTEGER NOT NULL CHECK (seq >= 1),  -- 1 = game_start, contiguous
    type        TEXT NOT NULL,
    category    TEXT NOT NULL,
    source      TEXT NOT NULL,
    importance  INTEGER NOT NULL,
    inning      INTEGER NOT NULL,
    half        TEXT NOT NULL CHECK (half IN ('T', 'B')),
    pitch_of_pa INTEGER,
    payload     TEXT NOT NULL CHECK (json_valid(payload)),
    state       TEXT NOT NULL CHECK (json_valid(state)),
    narration   TEXT,
    display_ms  INTEGER NOT NULL,
    tags        TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(tags)),
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    PRIMARY KEY (game_id, seq)
) STRICT;

-- Analysis queries over the big plays ("every home run this season").
CREATE INDEX game_events_type ON game_events (type)
    WHERE type IN ('home_run', 'strikeout', 'walk', 'hit', 'out', 'error');

-- +goose Down
DROP INDEX game_events_type;
DROP TABLE game_events;
DROP INDEX games_status;
DROP INDEX games_season_scheduled;
DROP TABLE games;
