-- The Great Hopper (E22.1): its pool, and the ledger rows of its resets.

-- name: InsertPoolPlayer :exec
INSERT INTO hopper_pool (player_id, left_team_id, position, entered_season, entered_at) VALUES (?, ?, ?, ?, ?);

-- name: DeletePoolPlayer :execrows
DELETE FROM hopper_pool WHERE player_id = ?;

-- name: ListPool :many
SELECT player_id, left_team_id, position, entered_season, entered_at FROM hopper_pool ORDER BY player_id;

-- name: CountPool :one
SELECT COUNT(*) FROM hopper_pool;

-- name: ResetCrowns :execrows
UPDATE teams SET crowns = 0 WHERE id = ?;

-- name: ListTeamCrowns :many
SELECT id, crowns FROM teams ORDER BY id;

-- name: GetTeamCrowns :one
SELECT crowns FROM teams WHERE id = ?;

-- name: ListHopperLedger :many
-- Every Hopper row of every Reveal, oldest first: the resets' history.
SELECT c.season_id, s.number AS season_number, c.seq, c.team_id, c.kind, c.player_id, c.before, c.after
FROM offseason_changes c JOIN seasons s ON s.id = c.season_id
WHERE c.kind IN ('hopper_reset', 'hopper_out', 'hopper_in')
ORDER BY s.number, c.seq;
