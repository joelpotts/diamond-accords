-- +goose Up
-- The close of a season (E18.2): final standings written once by
-- league.CloseSeasonTx and never updated, the champion's crowns, and the
-- sky the champion chose for the next season. seasons.closed_at is E16.4's
-- (migration 00010).
CREATE TABLE season_results (
    season_id  TEXT NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    team_id    TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
    final_rank INTEGER NOT NULL CHECK (final_rank >= 1),  -- 1 = champion, league-wide
    w          INTEGER NOT NULL CHECK (w >= 0),
    l          INTEGER NOT NULL CHECK (l >= 0),
    champion   INTEGER NOT NULL DEFAULT 0 CHECK (champion IN (0, 1)),
    runner_up  INTEGER NOT NULL DEFAULT 0 CHECK (runner_up IN (0, 1)),
    last_place INTEGER NOT NULL DEFAULT 0 CHECK (last_place IN (0, 1)),
    -- what set its place among teams with the same record; NULL when no
    -- other team had its record
    tiebreak   TEXT CHECK (tiebreak IS NULL OR tiebreak IN ('head_to_head', 'coin_flip')),
    crowns     INTEGER NOT NULL CHECK (crowns >= 0),      -- the team's crowns after this season
    PRIMARY KEY (season_id, team_id),
    UNIQUE (season_id, final_rank),
    CHECK (champion + runner_up + last_place <= 1)
) STRICT;
CREATE UNIQUE INDEX season_results_champion  ON season_results (season_id) WHERE champion = 1;
CREATE UNIQUE INDEX season_results_runner_up ON season_results (season_id) WHERE runner_up = 1;
CREATE UNIQUE INDEX season_results_last      ON season_results (season_id) WHERE last_place = 1;
CREATE INDEX season_results_team ON season_results (team_id);

ALTER TABLE seasons ADD COLUMN sky_name TEXT; -- next season's sky, chosen at this season's close
ALTER TABLE seasons ADD COLUMN sky_hex  TEXT CHECK (sky_hex IS NULL OR (length(sky_hex) = 7 AND substr(sky_hex, 1, 1) = '#'));

ALTER TABLE teams ADD COLUMN crowns INTEGER NOT NULL DEFAULT 0 CHECK (crowns >= 0); -- E22.1 resets it

-- +goose Down
ALTER TABLE teams DROP COLUMN crowns;
ALTER TABLE seasons DROP COLUMN sky_hex;
ALTER TABLE seasons DROP COLUMN sky_name;
DROP INDEX season_results_team;
DROP INDEX season_results_last;
DROP INDEX season_results_runner_up;
DROP INDEX season_results_champion;
DROP TABLE season_results;
