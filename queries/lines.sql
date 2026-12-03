-- Per-game stat lines (E6.4), written by FinishGame and rebuilt by
-- cmd/recompute-stats.

-- name: InsertBattingLine :exec
INSERT INTO batting_lines (game_id, player_id, team_id, batting_order, position,
    pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf, sh, lob,
    pitches_seen, fouls, bunts, wt_flyouts, hr_long_ft, ability_triggers)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: InsertPitchingLine :exec
INSERT INTO pitching_lines (game_id, player_id, team_id, outs, bf, h, r, er, bb, so, hbp, hr,
    pitches, strikes, decision, wp)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: InsertFieldingLine :exec
INSERT INTO fielding_lines (game_id, player_id, team_id, position, po, a, e, dp)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: InsertTeamLine :exec
-- A team's facts for one game (E18.1), for the Audit's team categories.
INSERT INTO team_lines (game_id, team_id, home, won, rs, ra, innings, e, lob, dp_turned, max_deficit, walk_off_loss)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: DeleteTeamLines :exec
DELETE FROM team_lines WHERE game_id = ?;

-- name: DeleteBattingLines :exec
DELETE FROM batting_lines WHERE game_id = ?;

-- name: DeletePitchingLines :exec
DELETE FROM pitching_lines WHERE game_id = ?;

-- name: DeleteFieldingLines :exec
DELETE FROM fielding_lines WHERE game_id = ?;

-- name: ListBattingLines :many
SELECT * FROM batting_lines WHERE game_id = ? ORDER BY team_id, batting_order;

-- name: ListPitchingLines :many
SELECT * FROM pitching_lines WHERE game_id = ? ORDER BY player_id;

-- name: ListTeamLines :many
SELECT * FROM team_lines WHERE game_id = ? ORDER BY home;

-- name: ListFieldingLines :many
SELECT * FROM fielding_lines WHERE game_id = ? ORDER BY player_id, position;
