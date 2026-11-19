-- The game log (E6.1). Append-only: there is deliberately no UPDATE or
-- DELETE here. Bulk writes are E6.2.

-- name: InsertGameEvent :exec
INSERT INTO game_events (
    game_id, seq, type, category, source, importance, inning, half, pitch_of_pa,
    payload, state, narration, display_ms, tags
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetLastSeq :one
-- 0 when the game has no events yet (recovery, E3.4).
SELECT CAST(coalesce(max(seq), 0) AS INTEGER) AS last_seq FROM game_events WHERE game_id = ?;

-- name: ListEventsAfter :many
-- One page of the log: seq > after, in order (E6.5, E5.4). after = 0 starts
-- at game_start. Served by the primary key.
SELECT * FROM game_events
WHERE game_id = sqlc.arg(game_id) AND seq > sqlc.arg(after)
ORDER BY seq
LIMIT sqlc.arg(limit);

-- name: ListAllEvents :many
SELECT * FROM game_events WHERE game_id = ? ORDER BY seq;

-- name: CountEvents :one
SELECT count(*) FROM game_events WHERE game_id = ?;

-- name: FirstSeqOfInning :one
-- The first event of an inning (either half), 0 when it has none: the
-- event log's ?inning= cursor (E6.5).
SELECT CAST(coalesce(min(seq), 0) AS INTEGER) AS first_seq FROM game_events WHERE game_id = ? AND inning = ?;
