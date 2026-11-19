-- The season scheduler (E11.4). Times are RFC3339 UTC text, so comparing
-- strings compares times.

-- name: ListSeasonsByStatus :many
SELECT id, config FROM seasons WHERE status = ? ORDER BY id;

-- name: ListStartableGames :many
-- A season's scheduled games due by now, in game-day order, whose teams
-- have no earlier game still scheduled or in progress: a team never plays
-- two games at once, and its games run in schedule order.
SELECT g.id, g.game_day, g.away_team_id, g.home_team_id, g.scheduled_at, g.seed
FROM games g
WHERE g.season_id = sqlc.arg(season_id) AND g.status = 'scheduled' AND g.scheduled_at <= sqlc.arg(now)
  AND NOT EXISTS (
    SELECT 1 FROM games e
    WHERE e.season_id = g.season_id AND e.game_day < g.game_day AND e.status IN ('scheduled', 'in_progress')
      AND (e.away_team_id IN (g.away_team_id, g.home_team_id) OR e.home_team_id IN (g.away_team_id, g.home_team_id))
  )
ORDER BY g.game_day, g.scheduled_at, g.id;

-- name: NextScheduledAt :one
-- The next start time after now among running seasons' scheduled games.
SELECT g.scheduled_at FROM games g JOIN seasons s ON s.id = g.season_id
WHERE s.status = 'running' AND g.status = 'scheduled' AND g.scheduled_at > ?
ORDER BY g.scheduled_at LIMIT 1;

-- name: CountDueGames :one
-- Running seasons' games that are due (scheduled_at <= now) but not started.
SELECT count(*) FROM games g JOIN seasons s ON s.id = g.season_id
WHERE s.status = 'running' AND g.status = 'scheduled' AND g.scheduled_at <= ?;

-- name: GetSeasonGame :one
SELECT id, season_id, game_day, away_team_id, home_team_id, scheduled_at, status, seed
FROM games WHERE id = ?;

-- name: CountOpenGames :one
-- A season's games not yet over (scheduled or in progress), on one
-- game-day when game_day is given, else in the whole season.
SELECT count(*) FROM games
WHERE season_id = sqlc.arg(season_id) AND status IN ('scheduled', 'in_progress')
  AND (sqlc.narg(game_day) IS NULL OR game_day = sqlc.narg(game_day));

-- name: ListGameDayGames :many
-- One game-day's games with the teams the slot message shows.
SELECT g.id, g.scheduled_at, a.id AS away_id, a.abbrev AS away_abbrev, a.colors AS away_colors,
       h.id AS home_id, h.abbrev AS home_abbrev, h.colors AS home_colors
FROM games g
JOIN teams a ON a.id = g.away_team_id
JOIN teams h ON h.id = g.home_team_id
WHERE g.season_id = ? AND g.game_day = ?
ORDER BY g.id;

-- name: ListInProgressSeasonGames :many
-- Season games left in progress (a crash or shutdown), for recovery.
SELECT g.id, g.season_id, g.scheduled_at FROM games g
WHERE g.status = 'in_progress' AND g.season_id IS NOT NULL
ORDER BY g.scheduled_at, g.id;

-- name: UpdateSeasonConfig :execrows
UPDATE seasons SET config = ? WHERE id = ?;

-- name: CountOpenGamesThrough :one
-- A season's games through a game-day that are not over yet.
SELECT count(*) FROM games
WHERE season_id = ? AND game_day <= ? AND status IN ('scheduled', 'in_progress');

-- name: CountDueSeasonGames :one
-- One season's games due by now but not started.
SELECT count(*) FROM games
WHERE season_id = ? AND status = 'scheduled' AND scheduled_at <= ?;

-- name: SeasonProgress :one
-- A season's games by status, the latest game-day that has started, and
-- the next start time of a scheduled game ('' when none).
SELECT
  CAST(coalesce(sum(CASE WHEN status = 'scheduled' THEN 1 ELSE 0 END), 0) AS INTEGER) AS scheduled,
  CAST(coalesce(sum(CASE WHEN status = 'in_progress' THEN 1 ELSE 0 END), 0) AS INTEGER) AS in_progress,
  CAST(coalesce(sum(CASE WHEN status = 'final' THEN 1 ELSE 0 END), 0) AS INTEGER) AS final,
  CAST(coalesce(sum(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0) AS INTEGER) AS failed,
  CAST(coalesce(max(CASE WHEN status <> 'scheduled' THEN game_day END), 0) AS INTEGER) AS current_game_day,
  CAST(coalesce(min(CASE WHEN status = 'scheduled' THEN scheduled_at END), '') AS TEXT) AS next_scheduled_at
FROM games WHERE season_id = ?;

-- name: ListFailedGames :many
-- Failed games, newest first, of one season or (season_id NULL) all.
SELECT g.id, g.season_id, g.game_day, g.failure_reason, g.ended_at,
       a.id AS away_id, a.abbrev AS away_abbrev, h.id AS home_id, h.abbrev AS home_abbrev
FROM games g
JOIN teams a ON a.id = g.away_team_id
JOIN teams h ON h.id = g.home_team_id
WHERE g.status = 'failed' AND (sqlc.narg(season_id) IS NULL OR g.season_id = sqlc.narg(season_id))
ORDER BY g.ended_at DESC, g.id;
