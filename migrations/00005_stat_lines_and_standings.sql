-- +goose Up
-- Per-game stat lines and season standings (E6.4), written in the
-- end-of-game transaction (store.FinishGame). The lines are derived from
-- the event log by stats.FromEvents and can be rebuilt at any time
-- (cmd/recompute-stats); standings are derived from final games
-- (store.RecomputeStandings).

CREATE TABLE batting_lines (
    game_id       TEXT NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    player_id     TEXT NOT NULL REFERENCES players (id) ON DELETE RESTRICT,
    team_id       TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    batting_order INTEGER NOT NULL CHECK (batting_order BETWEEN 1 AND 9),
    position      TEXT NOT NULL,
    pa  INTEGER NOT NULL, ab  INTEGER NOT NULL, r   INTEGER NOT NULL, h   INTEGER NOT NULL,
    d2b INTEGER NOT NULL, d3b INTEGER NOT NULL, hr  INTEGER NOT NULL, rbi INTEGER NOT NULL,
    bb  INTEGER NOT NULL, so  INTEGER NOT NULL, hbp INTEGER NOT NULL, sb  INTEGER NOT NULL,
    cs  INTEGER NOT NULL, sf  INTEGER NOT NULL, sh  INTEGER NOT NULL, lob INTEGER NOT NULL,
    PRIMARY KEY (game_id, player_id)
) STRICT;

CREATE INDEX batting_lines_player ON batting_lines (player_id);
CREATE INDEX batting_lines_team ON batting_lines (team_id);

-- Exactly one per team per game: each team's one pitcher pitches it all.
CREATE TABLE pitching_lines (
    game_id   TEXT NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    player_id TEXT NOT NULL REFERENCES players (id) ON DELETE RESTRICT,
    team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    outs    INTEGER NOT NULL, bf  INTEGER NOT NULL, h  INTEGER NOT NULL, r   INTEGER NOT NULL,
    er      INTEGER NOT NULL, bb  INTEGER NOT NULL, so INTEGER NOT NULL, hbp INTEGER NOT NULL,
    hr      INTEGER NOT NULL, pitches INTEGER NOT NULL, strikes INTEGER NOT NULL,
    decision TEXT CHECK (decision IN ('W', 'L')),
    PRIMARY KEY (game_id, player_id),
    UNIQUE (game_id, team_id)
) STRICT;

CREATE INDEX pitching_lines_player ON pitching_lines (player_id);
CREATE INDEX pitching_lines_team ON pitching_lines (team_id);

CREATE TABLE fielding_lines (
    game_id   TEXT NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    player_id TEXT NOT NULL REFERENCES players (id) ON DELETE RESTRICT,
    team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    position  TEXT NOT NULL,
    po INTEGER NOT NULL, a INTEGER NOT NULL, e INTEGER NOT NULL, dp INTEGER NOT NULL,
    PRIMARY KEY (game_id, player_id, position)
) STRICT;

CREATE INDEX fielding_lines_player ON fielding_lines (player_id);
CREATE INDEX fielding_lines_team ON fielding_lines (team_id);

-- One row per team per season. streak is signed (+3 = won 3, -2 = lost 2);
-- last10 is a JSON array of "W"/"L", newest first, at most 10.
CREATE TABLE standings (
    season_id  TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    team_id    TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    w          INTEGER NOT NULL DEFAULT 0,
    l          INTEGER NOT NULL DEFAULT 0,
    rs         INTEGER NOT NULL DEFAULT 0,
    ra         INTEGER NOT NULL DEFAULT 0,
    streak     INTEGER NOT NULL DEFAULT 0,
    last10     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(last10) AND json_array_length(last10) <= 10),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (season_id, team_id)
) STRICT;

-- +goose Down
DROP TABLE standings;
DROP INDEX fielding_lines_team;
DROP INDEX fielding_lines_player;
DROP TABLE fielding_lines;
DROP INDEX pitching_lines_team;
DROP INDEX pitching_lines_player;
DROP TABLE pitching_lines;
DROP INDEX batting_lines_team;
DROP INDEX batting_lines_player;
DROP TABLE batting_lines;
