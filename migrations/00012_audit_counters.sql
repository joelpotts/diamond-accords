-- +goose Up
-- Counters for the Audit's categories (E18.1). Derived from the event log
-- by stats.FromEvents like every other line; recompute-stats fills them
-- for games played before this migration.
ALTER TABLE batting_lines ADD COLUMN pitches_seen     INTEGER NOT NULL DEFAULT 0;
ALTER TABLE batting_lines ADD COLUMN fouls            INTEGER NOT NULL DEFAULT 0;
ALTER TABLE batting_lines ADD COLUMN bunts            INTEGER NOT NULL DEFAULT 0;
ALTER TABLE batting_lines ADD COLUMN wt_flyouts       INTEGER NOT NULL DEFAULT 0;
ALTER TABLE batting_lines ADD COLUMN hr_long_ft       INTEGER NOT NULL DEFAULT 0; -- longest HR of the game, feet; 0 = none
ALTER TABLE batting_lines ADD COLUMN ability_triggers INTEGER NOT NULL DEFAULT 0;
ALTER TABLE pitching_lines ADD COLUMN wp INTEGER NOT NULL DEFAULT 0;

ALTER TABLE season_batting ADD COLUMN sh               INTEGER NOT NULL DEFAULT 0;
ALTER TABLE season_batting ADD COLUMN lob              INTEGER NOT NULL DEFAULT 0;
ALTER TABLE season_batting ADD COLUMN pitches_seen     INTEGER NOT NULL DEFAULT 0;
ALTER TABLE season_batting ADD COLUMN fouls            INTEGER NOT NULL DEFAULT 0;
ALTER TABLE season_batting ADD COLUMN bunts            INTEGER NOT NULL DEFAULT 0;
ALTER TABLE season_batting ADD COLUMN wt_flyouts       INTEGER NOT NULL DEFAULT 0;
ALTER TABLE season_batting ADD COLUMN hr_long_ft       INTEGER NOT NULL DEFAULT 0; -- the season's longest, not a sum
ALTER TABLE season_batting ADD COLUMN ability_triggers INTEGER NOT NULL DEFAULT 0;
ALTER TABLE season_pitching ADD COLUMN wp INTEGER NOT NULL DEFAULT 0;

ALTER TABLE standings ADD COLUMN best_win_streak   INTEGER NOT NULL DEFAULT 0;
ALTER TABLE standings ADD COLUMN worst_loss_streak INTEGER NOT NULL DEFAULT 0; -- a count: 7 = lost 7 in a row

-- The rate views select b.*/p.*: recreated with the same text so they
-- (and sqlc's catalog, which expands * when it reads CREATE VIEW) see
-- the new columns.
DROP VIEW v_season_batting;
CREATE VIEW v_season_batting AS
SELECT b.*,
    CAST(1.0 * h / NULLIF(ab, 0) AS REAL) AS avg,
    CAST(1.0 * (h + bb + hbp) / NULLIF(ab + bb + hbp + sf, 0) AS REAL) AS obp,
    CAST(1.0 * (h + d2b + 2 * d3b + 3 * hr) / NULLIF(ab, 0) AS REAL) AS slg,
    CAST(1.0 * (h + bb + hbp) / NULLIF(ab + bb + hbp + sf, 0) + 1.0 * (h + d2b + 2 * d3b + 3 * hr) / NULLIF(ab, 0) AS REAL) AS ops
FROM season_batting b;

DROP VIEW v_season_pitching;
CREATE VIEW v_season_pitching AS
SELECT p.*,
    CAST((outs / 3) || '.' || (outs % 3) AS TEXT) AS ip,
    CAST(27.0 * er / NULLIF(outs, 0) AS REAL) AS era,
    CAST(3.0 * (bb + h) / NULLIF(outs, 0) AS REAL) AS whip,
    CAST(27.0 * so / NULLIF(outs, 0) AS REAL) AS k9
FROM season_pitching p;

-- One row per team per game: team facts the box score knows and the
-- player lines don't. Exhibitions get rows too, like the other lines.
CREATE TABLE team_lines (
    game_id       TEXT NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    team_id       TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    home          INTEGER NOT NULL CHECK (home IN (0, 1)),
    won           INTEGER NOT NULL CHECK (won IN (0, 1)),
    rs            INTEGER NOT NULL,
    ra            INTEGER NOT NULL,
    innings       INTEGER NOT NULL,
    e             INTEGER NOT NULL, -- errors the team committed
    lob           INTEGER NOT NULL, -- per half-inning, as games.final_state
    dp_turned     INTEGER NOT NULL,
    max_deficit   INTEGER NOT NULL,
    walk_off_loss INTEGER NOT NULL CHECK (walk_off_loss IN (0, 1)),
    PRIMARY KEY (game_id, team_id)
) STRICT;
CREATE INDEX team_lines_team ON team_lines (team_id);

-- A team's season, for the Audit's team categories. No summary table:
-- 2 rows per game, about 2,300 a season, summed on read.
CREATE VIEW v_season_team AS
SELECT g.season_id, tl.team_id,
       count(*)                                              AS g,
       sum(tl.won)                                           AS w,
       sum(1 - tl.won)                                       AS l,
       sum(tl.rs)                                            AS rs,
       sum(tl.ra)                                            AS ra,
       sum(tl.e)                                             AS e,
       sum(tl.lob)                                           AS lob,
       sum(tl.dp_turned)                                     AS dp_turned,
       sum(tl.won AND abs(tl.rs - tl.ra) = 1)                AS one_run_w,
       sum(abs(tl.rs - tl.ra) = 1)                           AS one_run_g,
       sum(tl.won AND tl.max_deficit >= 3)                   AS comeback_w,
       sum(tl.walk_off_loss)                                 AS walk_off_l,
       sum(tl.innings > COALESCE(json_extract(s.config, '$.ruleset.innings'), 9)) AS extra_inning_g,
       COALESCE(max(CASE WHEN tl.won = 0 THEN tl.ra - tl.rs END), 0) AS worst_loss_margin
FROM team_lines tl
JOIN games g ON g.id = tl.game_id
JOIN seasons s ON s.id = g.season_id
WHERE g.status = 'final'
GROUP BY g.season_id, tl.team_id;

-- Existing seasons: the two columns the per-game lines already have.
UPDATE season_batting SET
    sh  = (SELECT COALESCE(sum(bl.sh), 0)  FROM batting_lines bl JOIN games g ON g.id = bl.game_id
           WHERE g.season_id = season_batting.season_id AND g.status = 'final'
             AND bl.player_id = season_batting.player_id AND bl.team_id = season_batting.team_id),
    lob = (SELECT COALESCE(sum(bl.lob), 0) FROM batting_lines bl JOIN games g ON g.id = bl.game_id
           WHERE g.season_id = season_batting.season_id AND g.status = 'final'
             AND bl.player_id = season_batting.player_id AND bl.team_id = season_batting.team_id);

-- +goose Down
DROP VIEW v_season_team;
DROP INDEX team_lines_team;
DROP TABLE team_lines;

-- The views go first: SQLite won't drop a column a view selects.
DROP VIEW v_season_pitching;
DROP VIEW v_season_batting;

ALTER TABLE standings DROP COLUMN worst_loss_streak;
ALTER TABLE standings DROP COLUMN best_win_streak;

ALTER TABLE season_pitching DROP COLUMN wp;
ALTER TABLE season_batting DROP COLUMN ability_triggers;
ALTER TABLE season_batting DROP COLUMN hr_long_ft;
ALTER TABLE season_batting DROP COLUMN wt_flyouts;
ALTER TABLE season_batting DROP COLUMN bunts;
ALTER TABLE season_batting DROP COLUMN fouls;
ALTER TABLE season_batting DROP COLUMN pitches_seen;
ALTER TABLE season_batting DROP COLUMN lob;
ALTER TABLE season_batting DROP COLUMN sh;

ALTER TABLE pitching_lines DROP COLUMN wp;
ALTER TABLE batting_lines DROP COLUMN ability_triggers;
ALTER TABLE batting_lines DROP COLUMN hr_long_ft;
ALTER TABLE batting_lines DROP COLUMN wt_flyouts;
ALTER TABLE batting_lines DROP COLUMN bunts;
ALTER TABLE batting_lines DROP COLUMN fouls;
ALTER TABLE batting_lines DROP COLUMN pitches_seen;

-- The views as migration 00007 made them.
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
