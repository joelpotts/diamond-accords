-- +goose Up
-- Reference data (E1.6): leagues, teams, players and their versioned
-- attributes, plus seasons so rosters and lineups have something to key on.
-- JSON lives in TEXT columns checked with json_valid; timestamps are RFC3339
-- UTC text. The slot columns keep list order (repertoire, abilities, roster)
-- so a saved league loads back exactly as generated.

CREATE TABLE leagues (
    id   TEXT PRIMARY KEY,
    name TEXT NOT NULL
) STRICT;

CREATE TABLE divisions (
    id        TEXT PRIMARY KEY,
    league_id TEXT NOT NULL REFERENCES leagues (id) ON DELETE RESTRICT,
    name      TEXT NOT NULL
) STRICT;

CREATE TABLE teams (
    id          TEXT PRIMARY KEY,
    city        TEXT NOT NULL,
    name        TEXT NOT NULL,
    abbrev      TEXT NOT NULL UNIQUE,
    colors      TEXT NOT NULL CHECK (json_valid(colors)),
    division_id TEXT NOT NULL REFERENCES divisions (id) ON DELETE RESTRICT,
    park        TEXT NOT NULL CHECK (json_valid(park))
) STRICT;

CREATE TABLE players (
    id         TEXT PRIMARY KEY,
    first_name TEXT NOT NULL,
    last_name  TEXT NOT NULL,
    nickname   TEXT,
    bats       TEXT NOT NULL CHECK (bats IN ('L', 'R', 'S')),
    throws     TEXT NOT NULL CHECK (throws IN ('L', 'R')),
    positions  TEXT NOT NULL CHECK (json_valid(positions)),
    traits     TEXT NOT NULL CHECK (json_valid(traits)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
) STRICT;

-- One row per version; the current version is the highest. The primary key
-- index already serves "latest version for a player" (SQLite scans it
-- backwards), so there is no separate (player_id, version DESC) index.
CREATE TABLE player_attributes (
    player_id  TEXT NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    version    INTEGER NOT NULL CHECK (version >= 1),
    attrs      TEXT NOT NULL CHECK (json_valid(attrs)),
    visible    TEXT NOT NULL CHECK (json_valid(visible)),
    valid_from TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (player_id, version)
) STRICT;

CREATE TABLE player_pitches (
    player_id TEXT NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    slot      INTEGER NOT NULL CHECK (slot >= 0),
    kind      TEXT NOT NULL CHECK (kind IN
                  ('FourSeam', 'Sinker', 'Cutter', 'Slider', 'Curve', 'Changeup', 'Splitter', 'Knuckle')),
    grade     INTEGER NOT NULL CHECK (grade BETWEEN 1 AND 100),
    usage     REAL NOT NULL CHECK (usage > 0),
    velo_off  REAL NOT NULL,
    PRIMARY KEY (player_id, kind),
    UNIQUE (player_id, slot)
) STRICT;

CREATE TABLE abilities (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('data', 'code')),
    definition  TEXT NOT NULL CHECK (json_valid(definition)),
    version     INTEGER NOT NULL
) STRICT;

CREATE TABLE player_abilities (
    player_id  TEXT NOT NULL REFERENCES players (id) ON DELETE CASCADE,
    ability_id TEXT NOT NULL REFERENCES abilities (id) ON DELETE RESTRICT,
    slot       INTEGER NOT NULL CHECK (slot >= 0),
    params     TEXT NOT NULL CHECK (json_valid(params)),
    PRIMARY KEY (player_id, ability_id),
    UNIQUE (player_id, slot)
) STRICT;

-- Created here (not in E6.1) so rosters and lineups can reference it.
CREATE TABLE seasons (
    id        TEXT PRIMARY KEY,
    name      TEXT NOT NULL,
    config    TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(config)),
    status    TEXT NOT NULL CHECK (status IN ('draft', 'scheduled', 'running', 'paused', 'completed')),
    starts_at TEXT,
    ends_at   TEXT
) STRICT;

-- Exactly nine per team and season; slot keeps Team.Roster order.
CREATE TABLE roster_entries (
    team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    player_id TEXT NOT NULL REFERENCES players (id) ON DELETE RESTRICT,
    season_id TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    slot      INTEGER NOT NULL CHECK (slot BETWEEN 0 AND 8),
    PRIMARY KEY (team_id, player_id, season_id),
    UNIQUE (team_id, season_id, slot),
    UNIQUE (player_id, season_id) -- a player is on one team per season
) STRICT;

CREATE INDEX roster_entries_season_team ON roster_entries (season_id, team_id);

-- One fixed batting order per team and season: 9 x {player_id, position}.
CREATE TABLE lineups (
    team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    season_id TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    slots     TEXT NOT NULL CHECK (json_valid(slots) AND json_array_length(slots) = 9),
    PRIMARY KEY (team_id, season_id)
) STRICT;

-- +goose Down
DROP TABLE lineups;
DROP INDEX roster_entries_season_team;
DROP TABLE roster_entries;
DROP TABLE seasons;
DROP TABLE player_abilities;
DROP TABLE abilities;
DROP TABLE player_pitches;
DROP TABLE player_attributes;
DROP TABLE players;
DROP TABLE teams;
DROP TABLE divisions;
DROP TABLE leagues;
