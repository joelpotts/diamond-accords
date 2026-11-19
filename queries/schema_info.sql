-- name: GetSchemaInfo :one
SELECT value FROM schema_info WHERE key = ?;

-- name: SetSchemaInfo :exec
INSERT INTO schema_info (key, value) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value;
