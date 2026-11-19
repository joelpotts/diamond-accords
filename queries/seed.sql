-- League generation metadata (E1.5).

-- name: GetLeagueMeta :one
SELECT seed, options, created_at FROM league_meta WHERE id = 1;

-- name: UpsertLeagueMeta :exec
INSERT INTO league_meta (id, seed, options) VALUES (1, ?, ?)
ON CONFLICT (id) DO UPDATE SET seed = excluded.seed, options = excluded.options;

-- name: CountTeams :one
SELECT count(*) FROM teams;
