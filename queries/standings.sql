-- Season standings (E6.4). Reads, games behind and leaders are E12.1.

-- name: GetStanding :one
SELECT * FROM standings WHERE season_id = ? AND team_id = ?;

-- name: UpsertStanding :exec
INSERT INTO standings (season_id, team_id, w, l, rs, ra, streak, last10, best_win_streak, worst_loss_streak, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
ON CONFLICT (season_id, team_id) DO UPDATE SET
    w = excluded.w, l = excluded.l, rs = excluded.rs, ra = excluded.ra,
    streak = excluded.streak, last10 = excluded.last10, best_win_streak = excluded.best_win_streak,
    worst_loss_streak = excluded.worst_loss_streak, updated_at = excluded.updated_at;

-- name: DeleteSeasonStandings :exec
DELETE FROM standings WHERE season_id = ?;

-- name: ListSeasonStandings :many
SELECT * FROM standings WHERE season_id = ? ORDER BY team_id;
