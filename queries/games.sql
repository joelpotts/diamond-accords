-- Games (E6.1). Setting final results and failures is E6.4.

-- name: CreateGame :exec
INSERT INTO games (
    id, season_id, kind, game_day, away_team_id, home_team_id, scheduled_at,
    seed, engine_version, schema_version, hooks, setup_snapshot
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetGame :one
SELECT * FROM games WHERE id = ?;

-- name: UpdateGameStatus :execrows
-- started_at is kept when the argument is NULL.
UPDATE games
SET status = sqlc.arg(status),
    started_at = coalesce(sqlc.narg(started_at), started_at)
WHERE id = sqlc.arg(id);

-- name: ListGamesByStatus :many
SELECT * FROM games WHERE status = ? ORDER BY scheduled_at, id;

-- name: ListInProgressGames :many
-- Games to recover after a restart (E3.4).
SELECT * FROM games WHERE status = 'in_progress' ORDER BY started_at, id;

-- name: MarkGameInProgress :execrows
-- scheduled -> in_progress. 0 rows: not scheduled (a double click, or
-- already running).
UPDATE games SET status = 'in_progress', started_at = sqlc.arg(started_at)
WHERE id = sqlc.arg(id) AND status = 'scheduled';

-- name: FinishGameRow :execrows
-- in_progress -> final (E6.4), inside FinishGame's transaction.
UPDATE games
SET status = 'final', final_state = sqlc.arg(final_state), away_score = sqlc.arg(away_score),
    home_score = sqlc.arg(home_score), innings = sqlc.arg(innings),
    ended_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
WHERE id = sqlc.arg(id) AND status = 'in_progress';

-- name: MarkGameFailed :execrows
UPDATE games
SET status = 'failed', failure_reason = sqlc.arg(reason), ended_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
WHERE id = sqlc.arg(id) AND status = 'in_progress';

-- name: MarkGameAborted :execrows
UPDATE games SET status = 'aborted', ended_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
WHERE id = ? AND status = 'in_progress';

-- name: ResetFailedGameRow :execrows
-- failed -> scheduled for a replay (E3.5), with the running engine's version.
-- Its hooks are cleared too: the replay plans them again (E8.5).
UPDATE games
SET status = 'scheduled', failure_reason = NULL, ended_at = NULL, final_state = NULL,
    started_at = NULL, away_score = NULL, home_score = NULL, innings = NULL,
    hooks = '[]', engine_version = sqlc.arg(engine_version)
WHERE id = sqlc.arg(id) AND status = 'failed';

-- name: DeleteGameEventsForReplay :exec
-- The one exception to append-only game_events: a failed game replayed
-- from the start (ResetFailedGame) discards its broken log.
DELETE FROM game_events WHERE game_id = ?;

-- name: ListFinalSeasonGames :many
-- A season's final games in schedule order: the order standings are
-- rebuilt in (RecomputeStandings).
SELECT id, away_team_id, home_team_id, away_score, home_score FROM games
WHERE season_id = ? AND status = 'final'
ORDER BY game_day, scheduled_at, id;

-- name: UpdateGameResult :exec
-- A final game's scores rewritten from its log (cmd/recompute-stats).
UPDATE games
SET final_state = sqlc.arg(final_state), away_score = sqlc.arg(away_score),
    home_score = sqlc.arg(home_score), innings = sqlc.arg(innings)
WHERE id = sqlc.arg(id) AND status = 'final';

-- name: DeleteScheduledGame :exec
-- Removes a game that was created but couldn't start (E3.5: the manager was
-- at capacity), so no orphan is left behind.
DELETE FROM games WHERE id = ? AND status = 'scheduled';

-- name: SetGameSetup :execrows
-- Records the setup and hooks a scheduled game will run with (E3.5
-- run/replay, E8.5).
UPDATE games SET setup_snapshot = sqlc.arg(setup_snapshot), engine_version = sqlc.arg(engine_version),
  hooks = sqlc.arg(hooks)
WHERE id = sqlc.arg(id) AND status = 'scheduled';

-- name: InsertScheduledGame :exec
-- A season game as the schedule creates it (E11.3): when it starts and its
-- seed. The engine version, hooks and setup are filled in when it starts
-- (E11.4, SetGameSetup); until then they are placeholders.
INSERT INTO games (
    id, season_id, kind, game_day, away_team_id, home_team_id, scheduled_at,
    status, seed, engine_version, schema_version, hooks, setup_snapshot
) VALUES (
    sqlc.arg(id), sqlc.arg(season_id), 'season', sqlc.arg(game_day), sqlc.arg(away_team_id),
    sqlc.arg(home_team_id), sqlc.arg(scheduled_at), 'scheduled', sqlc.arg(seed), '', sqlc.arg(schema_version),
    '[]', '{}'
);

-- name: ListSeasonGames :many
-- A season's games in schedule order, without the setup (it holds hidden
-- attributes).
SELECT id, game_day, away_team_id, home_team_id, scheduled_at, status, seed
FROM games WHERE season_id = ? ORDER BY game_day, id;
