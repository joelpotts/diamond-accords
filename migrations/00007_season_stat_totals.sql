-- +goose Up
-- Season stat totals (E12.1): one row per player and team per season,
-- the sum of the player's batting or pitching lines over the season's
-- final games. SQLite has no materialized views, so these are summary
-- tables kept in step by the end-of-game transaction (store.FinishGame
-- adds each game's lines) and rebuilt from the lines by
-- store.RecomputeSeasonTotals. Rates are computed at read time by the
-- views below, so leaders are always current.

CREATE TABLE season_batting (
    season_id TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    player_id TEXT NOT NULL REFERENCES players (id) ON DELETE RESTRICT,
    team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    g   INTEGER NOT NULL DEFAULT 0, pa  INTEGER NOT NULL DEFAULT 0, ab  INTEGER NOT NULL DEFAULT 0,
    r   INTEGER NOT NULL DEFAULT 0, h   INTEGER NOT NULL DEFAULT 0, d2b INTEGER NOT NULL DEFAULT 0,
    d3b INTEGER NOT NULL DEFAULT 0, hr  INTEGER NOT NULL DEFAULT 0, rbi INTEGER NOT NULL DEFAULT 0,
    bb  INTEGER NOT NULL DEFAULT 0, so  INTEGER NOT NULL DEFAULT 0, hbp INTEGER NOT NULL DEFAULT 0,
    sb  INTEGER NOT NULL DEFAULT 0, cs  INTEGER NOT NULL DEFAULT 0, sf  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (season_id, player_id, team_id)
) STRICT;

CREATE INDEX season_batting_team ON season_batting (season_id, team_id);

CREATE TABLE season_pitching (
    season_id TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    player_id TEXT NOT NULL REFERENCES players (id) ON DELETE RESTRICT,
    team_id   TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    g    INTEGER NOT NULL DEFAULT 0, outs INTEGER NOT NULL DEFAULT 0, bf  INTEGER NOT NULL DEFAULT 0,
    h    INTEGER NOT NULL DEFAULT 0, r    INTEGER NOT NULL DEFAULT 0, er  INTEGER NOT NULL DEFAULT 0,
    bb   INTEGER NOT NULL DEFAULT 0, so   INTEGER NOT NULL DEFAULT 0, hbp INTEGER NOT NULL DEFAULT 0,
    hr   INTEGER NOT NULL DEFAULT 0, w    INTEGER NOT NULL DEFAULT 0, l   INTEGER NOT NULL DEFAULT 0,
    pitches INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (season_id, player_id, team_id)
) STRICT;

CREATE INDEX season_pitching_team ON season_pitching (season_id, team_id);

-- Rates. Every division is guarded with NULLIF and done in REAL, so a
-- player with no at-bats or outs has NULL rates, never an error or a
-- truncated integer.
CREATE VIEW v_season_batting AS
SELECT b.*,
    CAST(1.0 * h / NULLIF(ab, 0) AS REAL) AS avg,
    CAST(1.0 * (h + bb + hbp) / NULLIF(ab + bb + hbp + sf, 0) AS REAL) AS obp,
    CAST(1.0 * (h + d2b + 2 * d3b + 3 * hr) / NULLIF(ab, 0) AS REAL) AS slg,
    CAST(1.0 * (h + bb + hbp) / NULLIF(ab + bb + hbp + sf, 0) + 1.0 * (h + d2b + 2 * d3b + 3 * hr) / NULLIF(ab, 0) AS REAL) AS ops
FROM season_batting b;

CREATE VIEW v_season_pitching AS
SELECT p.*,
    CAST((outs / 3) || '.' || (outs % 3) AS TEXT) AS ip,
    CAST(27.0 * er / NULLIF(outs, 0) AS REAL) AS era,
    CAST(3.0 * (bb + h) / NULLIF(outs, 0) AS REAL) AS whip,
    CAST(27.0 * so / NULLIF(outs, 0) AS REAL) AS k9
FROM season_pitching p;

-- Existing seasons: total their final games' lines once.
INSERT INTO season_batting (season_id, player_id, team_id, g, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf)
SELECT g.season_id, bl.player_id, bl.team_id, count(*), sum(bl.pa), sum(bl.ab), sum(bl.r), sum(bl.h), sum(bl.d2b),
       sum(bl.d3b), sum(bl.hr), sum(bl.rbi), sum(bl.bb), sum(bl.so), sum(bl.hbp), sum(bl.sb), sum(bl.cs), sum(bl.sf)
FROM batting_lines bl JOIN games g ON g.id = bl.game_id
WHERE g.season_id IS NOT NULL AND g.status = 'final'
GROUP BY g.season_id, bl.player_id, bl.team_id;

INSERT INTO season_pitching (season_id, player_id, team_id, g, outs, bf, h, r, er, bb, so, hbp, hr, w, l, pitches)
SELECT g.season_id, pl.player_id, pl.team_id, count(*), sum(pl.outs), sum(pl.bf), sum(pl.h), sum(pl.r), sum(pl.er),
       sum(pl.bb), sum(pl.so), sum(pl.hbp), sum(pl.hr), sum(pl.decision = 'W'), sum(pl.decision = 'L'), sum(pl.pitches)
FROM pitching_lines pl JOIN games g ON g.id = pl.game_id
WHERE g.season_id IS NOT NULL AND g.status = 'final'
GROUP BY g.season_id, pl.player_id, pl.team_id;

-- +goose Down
DROP VIEW v_season_pitching;
DROP VIEW v_season_batting;
DROP INDEX season_pitching_team;
DROP TABLE season_pitching;
DROP INDEX season_batting_team;
DROP TABLE season_batting;
