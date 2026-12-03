-- The close of a season (E18.2): its final results, crowns and the sky.

-- name: CloseSeasonTeams :many
-- Every team on the season's rosters with its record (0-0 if it never
-- finished a game) and its colours, for the close.
SELECT t.id, t.colors, t.crowns,
       CAST(COALESCE(st.w, 0) AS INTEGER) AS w,
       CAST(COALESCE(st.l, 0) AS INTEGER) AS l
FROM teams t
LEFT JOIN standings st ON st.team_id = t.id AND st.season_id = sqlc.arg(season_id)
WHERE t.id IN (SELECT team_id FROM roster_entries WHERE season_id = sqlc.arg(season_id))
ORDER BY t.id;

-- name: CloseHeadToHead :many
-- Wins by the away and the home team, per away/home pair, in final
-- season games (store.HeadToHead's query, on the caller's transaction).
SELECT away_team_id, home_team_id,
       CAST(COALESCE(sum(away_score > home_score), 0) AS INTEGER) AS away_w,
       CAST(COALESCE(sum(home_score > away_score), 0) AS INTEGER) AS home_w
FROM games
WHERE season_id = ? AND kind = 'season' AND status = 'final'
GROUP BY away_team_id, home_team_id
ORDER BY away_team_id, home_team_id;

-- name: CountUncountedGames :one
-- Failed or aborted games of a season: they never count.
SELECT count(*) FROM games WHERE season_id = ? AND status IN ('failed', 'aborted');

-- name: CountSeasonResults :one
SELECT count(*) FROM season_results WHERE season_id = ?;

-- name: InsertSeasonResult :exec
INSERT INTO season_results (season_id, team_id, final_rank, w, l, champion, runner_up, last_place, tiebreak, crowns)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListSeasonResults :many
SELECT * FROM season_results WHERE season_id = ? ORDER BY final_rank;

-- name: IncrementCrowns :execrows
UPDATE teams SET crowns = crowns + 1 WHERE id = ?;

-- name: CloseSeasonRow :execrows
-- Sets the sky once; closed_at is kept if the cycle already set it.
UPDATE seasons SET closed_at = COALESCE(closed_at, ?), sky_name = ?, sky_hex = ?
WHERE id = ? AND sky_name IS NULL;

-- name: GetSeasonClose :one
SELECT closed_at, sky_name, sky_hex FROM seasons WHERE id = ?;

-- name: ListTeamHonours :many
-- Every team's crowns and all-time titles (champion rows).
SELECT t.id, t.crowns,
       CAST((SELECT count(*) FROM season_results r WHERE r.team_id = t.id AND r.champion = 1) AS INTEGER) AS titles
FROM teams t ORDER BY t.id;
