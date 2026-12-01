-- The weekly cycle (E16.4).

-- name: GetCycle :one
SELECT seed, source, cycle_state, cycle_season_id, cycle_updated_at FROM league_meta WHERE id = 1;

-- name: MoveCycle :execrows
-- The claim: move the cycle on only if it is still where the caller saw it.
-- Zero rows: someone else moved it first.
UPDATE league_meta SET cycle_state = sqlc.arg(to_state), cycle_season_id = sqlc.arg(to_season),
    cycle_updated_at = sqlc.arg(updated_at)
WHERE id = 1 AND cycle_state IS sqlc.narg(from_state) AND cycle_season_id IS sqlc.narg(from_season);

-- name: SetCycleSeason :exec
UPDATE league_meta SET cycle_season_id = ? WHERE id = 1;

-- name: SetSeasonClosed :execrows
UPDATE seasons SET closed_at = ? WHERE id = ? AND closed_at IS NULL;

-- name: GetSeasonClosedAt :one
SELECT closed_at FROM seasons WHERE id = ?;

-- name: UpsertStepDone :exec
INSERT INTO cycle_steps (season_id, step, status, due_at, attempts, last_attempt_at, done_at)
VALUES (sqlc.arg(season_id), sqlc.arg(step), 'done', sqlc.arg(due_at), 1, sqlc.arg(at), sqlc.arg(at))
ON CONFLICT (season_id, step) DO UPDATE SET status = 'done', due_at = excluded.due_at,
    attempts = cycle_steps.attempts + 1, last_attempt_at = excluded.last_attempt_at, done_at = excluded.done_at;

-- name: UpsertStepFailed :exec
INSERT INTO cycle_steps (season_id, step, status, due_at, attempts, last_error, last_attempt_at)
VALUES (sqlc.arg(season_id), sqlc.arg(step), 'failed', sqlc.arg(due_at), 1, sqlc.arg(last_error), sqlc.arg(at))
ON CONFLICT (season_id, step) DO UPDATE SET status = 'failed', due_at = excluded.due_at,
    attempts = cycle_steps.attempts + 1, last_error = excluded.last_error, last_attempt_at = excluded.last_attempt_at;

-- name: GetStep :one
SELECT season_id, step, status, due_at, attempts, last_error, last_attempt_at, done_at
FROM cycle_steps WHERE season_id = ? AND step = ?;

-- name: ListSteps :many
SELECT season_id, step, status, due_at, attempts, last_error, last_attempt_at, done_at
FROM cycle_steps ORDER BY last_attempt_at DESC, season_id DESC, step DESC LIMIT ?;
