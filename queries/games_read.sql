-- Public reads for the game pages (E6.7). Columns are listed explicitly:
-- never SELECT * from games here, or setup_snapshot (hidden attributes)
-- would come along.

-- name: ListLiveGames :many
SELECT g.id, g.kind, g.season_id, g.game_day, g.status, g.scheduled_at, g.started_at, g.ended_at,
       g.engine_version, g.schema_version, g.failure_reason, g.final_state,
       g.away_score, g.home_score, g.innings, g.hooks,
       a.id AS away_id, a.abbrev AS away_abbrev, a.city AS away_city, a.name AS away_name, a.colors AS away_colors,
       h.id AS home_id, h.abbrev AS home_abbrev, h.city AS home_city, h.name AS home_name, h.colors AS home_colors
FROM games g
JOIN teams a ON a.id = g.away_team_id
JOIN teams h ON h.id = g.home_team_id
WHERE g.status = 'in_progress'
ORDER BY g.scheduled_at, g.id;

-- name: GetGameWithTeams :one
SELECT g.id, g.kind, g.season_id, g.game_day, g.status, g.scheduled_at, g.started_at, g.ended_at,
       g.engine_version, g.schema_version, g.failure_reason, g.final_state,
       g.away_score, g.home_score, g.innings, g.hooks,
       a.id AS away_id, a.abbrev AS away_abbrev, a.city AS away_city, a.name AS away_name, a.colors AS away_colors,
       h.id AS home_id, h.abbrev AS home_abbrev, h.city AS home_city, h.name AS home_name, h.colors AS home_colors
FROM games g
JOIN teams a ON a.id = g.away_team_id
JOIN teams h ON h.id = g.home_team_id
WHERE g.id = ?;

-- name: GetLatestEventState :one
-- The state after a game's latest stored event (the primary key serves it).
SELECT state FROM game_events WHERE game_id = ? ORDER BY seq DESC LIMIT 1;

-- name: ListPlayerNames :many
SELECT id, first_name, last_name, nickname FROM players WHERE id IN (sqlc.slice('ids')) ORDER BY id;

-- name: GetLineupsPayload :one
-- The game's lineups_announced payload (seq 2): batting orders, names,
-- positions and handedness, all public.
SELECT payload FROM game_events WHERE game_id = ? AND type = 'lineups_announced' ORDER BY seq LIMIT 1;

-- name: ListVisibleRatings :many
-- Each player's current visible ratings (never attrs: those are hidden).
SELECT pa.player_id, pa.visible FROM player_attributes pa
WHERE pa.player_id IN (sqlc.slice('ids'))
  AND pa.version = (SELECT max(version) FROM player_attributes WHERE player_id = pa.player_id);
