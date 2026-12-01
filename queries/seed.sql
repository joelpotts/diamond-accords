-- League generation metadata (E1.5).

-- name: GetLeagueMeta :one
SELECT seed, options, created_at, source, config_hash FROM league_meta WHERE id = 1;

-- name: UpsertLeagueMeta :exec
INSERT INTO league_meta (id, seed, options) VALUES (1, ?, ?)
ON CONFLICT (id) DO UPDATE SET seed = excluded.seed, options = excluded.options;

-- name: CountTeams :one
SELECT count(*) FROM teams;

-- name: UpsertFileLeagueMeta :exec
INSERT INTO league_meta (id, seed, options, source, config_hash) VALUES (1, ?, ?, 'file', ?)
ON CONFLICT (id) DO UPDATE SET seed = excluded.seed, options = excluded.options,
    source = 'file', config_hash = excluded.config_hash;

-- name: SetLeagueConfigHash :execrows
UPDATE league_meta SET config_hash = ? WHERE id = 1 AND source = 'file';
