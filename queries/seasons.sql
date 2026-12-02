-- Seasons (E11.1). EnsureSeason (reference.sql) makes the bare draft season
-- the seed command uses; these make a configured one.

-- name: CreateSeason :exec
-- A new season starts as a draft; config is the fully resolved season
-- config (JSON), so it never depends on a file that changes later.
INSERT INTO seasons (id, name, config, status, starts_at, ends_at, stats_sealed, unseals_at)
VALUES (?, ?, ?, 'draft', ?, ?, ?, ?);

-- name: GetSeason :one
SELECT id, name, config, status, starts_at, ends_at, number, previous_season_id FROM seasons WHERE id = ?;

-- name: UpdateSeasonStatus :execrows
UPDATE seasons SET status = ? WHERE id = ?;

-- name: SeasonIDExists :one
SELECT count(*) FROM seasons WHERE id = ?;

-- name: CountSeasonsInYear :one
-- Seasons whose id starts with the prefix "2026-S".
SELECT count(*) FROM seasons WHERE substr(id, 1, 6) = ?;

-- name: ListDivisionsWithTeams :many
-- The stored league structure: one row per team, by league, division, team.
SELECT l.id AS league_id, l.name AS league_name, d.id AS division_id, d.name AS division_name, t.id AS team_id
FROM teams t
JOIN divisions d ON d.id = t.division_id
JOIN leagues l ON l.id = d.league_id
ORDER BY l.id, d.id, t.id;

-- name: CopyRoster :execrows
-- A team's nine players, as they are in the source season, into a new one.
INSERT INTO roster_entries (team_id, player_id, season_id, slot)
SELECT re.team_id, re.player_id, sqlc.arg(season_id), re.slot
FROM roster_entries re WHERE re.season_id = sqlc.arg(from_season) AND re.team_id = sqlc.arg(team_id);

-- name: CopyLineup :execrows
INSERT INTO lineups (team_id, season_id, slots)
SELECT l.team_id, sqlc.arg(season_id), l.slots
FROM lineups l WHERE l.season_id = sqlc.arg(from_season) AND l.team_id = sqlc.arg(team_id);

-- name: CreateNumberedSeason :exec
-- A persistent-league season (E16.3): numbered and linked to the one before.
INSERT INTO seasons (id, name, config, status, number, previous_season_id, starts_at, ends_at, stats_sealed, unseals_at)
VALUES (?, ?, ?, 'draft', ?, ?, ?, ?, ?, ?);

-- name: GetSeasonByNumber :one
SELECT id, name, config, status, starts_at, ends_at, number, previous_season_id FROM seasons WHERE number = ?;

-- name: MaxSeasonNumber :one
SELECT CAST(COALESCE(MAX(number), 0) AS INTEGER) FROM seasons;

-- name: InsertRosterSnapshot :exec
-- A roster entry pinned to the player as they were (E16.3).
INSERT INTO roster_entries (team_id, player_id, season_id, slot, attributes_version, snapshot)
VALUES (?, ?, ?, ?, ?, ?);

-- name: ListRosterEntries :many
-- A team's roster for a season, in slot order, with any snapshot (E16.3).
SELECT player_id, slot, attributes_version, snapshot FROM roster_entries
WHERE team_id = ? AND season_id = ? ORDER BY slot;

-- name: UnsealSeasonStats :execrows
-- The Audit (E18.4) lifts a season's seal (E17.1). Zero rows: already
-- unsealed, or no such season.
UPDATE seasons SET stats_sealed = 0 WHERE id = ? AND stats_sealed = 1;

-- name: SealSeasonStats :execrows
-- Seals a season's stats again: the admin's dev-only toggle, for checking
-- the sealed pages. Zero rows: already sealed, or no such season.
UPDATE seasons SET stats_sealed = 1 WHERE id = ? AND stats_sealed = 0;
