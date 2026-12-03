-- Reference data (E1.6). Writes are upserts so re-seeding is idempotent;
-- list-valued children (pitches, abilities, roster) are replaced wholesale.

-- name: UpsertLeague :exec
INSERT INTO leagues (id, name) VALUES (?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name;

-- name: UpsertDivision :exec
INSERT INTO divisions (id, league_id, name) VALUES (?, ?, ?)
ON CONFLICT (id) DO UPDATE SET league_id = excluded.league_id, name = excluded.name;

-- name: UpsertTeam :exec
INSERT INTO teams (id, city, name, abbrev, colors, division_id, park)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    city = excluded.city, name = excluded.name, abbrev = excluded.abbrev,
    colors = excluded.colors, division_id = excluded.division_id, park = excluded.park;

-- name: EnsureSeason :exec
-- Creates the season if missing; never touches an existing one (its status
-- belongs to the season lifecycle, E11).
INSERT INTO seasons (id, name, status) VALUES (?, ?, ?)
ON CONFLICT (id) DO NOTHING;

-- name: UpsertPlayer :exec
INSERT INTO players (id, first_name, last_name, nickname, bats, throws, positions, traits)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    first_name = excluded.first_name, last_name = excluded.last_name,
    nickname = excluded.nickname, bats = excluded.bats, throws = excluded.throws,
    positions = excluded.positions, traits = excluded.traits;

-- name: InsertPlayerAttributesVersion :exec
INSERT INTO player_attributes (player_id, version, attrs, visible) VALUES (?, ?, ?, ?);

-- name: DeletePlayerPitches :exec
DELETE FROM player_pitches WHERE player_id = ?;

-- name: InsertPlayerPitch :exec
INSERT INTO player_pitches (player_id, slot, kind, grade, usage, velo_off)
VALUES (?, ?, ?, ?, ?, ?);

-- name: DeletePlayerAbilities :exec
DELETE FROM player_abilities WHERE player_id = ?;

-- name: InsertPlayerAbility :exec
-- acquired_season and source (E19.1): 0 and 'generated' for seeded
-- abilities, the season number and item ID for offseason ones.
INSERT INTO player_abilities (player_id, ability_id, slot, params, acquired_season, source) VALUES (?, ?, ?, ?, ?, ?);

-- name: DeleteRoster :exec
DELETE FROM roster_entries WHERE team_id = ? AND season_id = ?;

-- name: InsertRosterEntry :exec
INSERT INTO roster_entries (team_id, player_id, season_id, slot) VALUES (?, ?, ?, ?);

-- name: UpsertLineup :exec
INSERT INTO lineups (team_id, season_id, slots) VALUES (?, ?, ?)
ON CONFLICT (team_id, season_id) DO UPDATE SET slots = excluded.slots;

-- name: GetPlayer :one
SELECT id, first_name, last_name, nickname, bats, throws, positions, traits
FROM players WHERE id = ?;

-- name: GetCurrentAttributes :one
SELECT version, attrs, visible, valid_from
FROM player_attributes WHERE player_id = ?
ORDER BY version DESC LIMIT 1;

-- name: ListAttributeVersions :many
SELECT version, attrs, visible, valid_from
FROM player_attributes WHERE player_id = ?
ORDER BY version;

-- name: ListPlayerPitches :many
SELECT kind, grade, usage, velo_off FROM player_pitches
WHERE player_id = ? ORDER BY slot;

-- name: ListPlayerAbilities :many
SELECT ability_id, params, acquired_season, source FROM player_abilities
WHERE player_id = ? ORDER BY slot;

-- name: GetGeneratedAttributes :one
-- A player's first attributes version: as generated, the base of the
-- offseason growth cap (E19.1).
SELECT version, attrs, visible, valid_from
FROM player_attributes WHERE player_id = ?
ORDER BY version LIMIT 1;

-- name: GetTeam :one
SELECT t.id, t.city, t.name, t.abbrev, t.colors, t.division_id, d.league_id, t.park
FROM teams t JOIN divisions d ON d.id = t.division_id
WHERE t.id = ?;

-- name: ListTeams :many
SELECT t.id, t.city, t.name, t.abbrev, t.colors, t.division_id, d.league_id, t.park
FROM teams t JOIN divisions d ON d.id = t.division_id
ORDER BY d.league_id, t.division_id, t.id;

-- name: ListRoster :many
SELECT player_id FROM roster_entries
WHERE team_id = ? AND season_id = ? ORDER BY slot;

-- name: ListPlayersByTeam :many
SELECT p.id, p.first_name, p.last_name, p.nickname, p.bats, p.throws, p.positions, p.traits
FROM roster_entries r JOIN players p ON p.id = r.player_id
WHERE r.team_id = ? AND r.season_id = ?
ORDER BY r.slot;

-- name: GetLineup :one
SELECT slots FROM lineups WHERE team_id = ? AND season_id = ?;

-- name: UpsertAbility :exec
-- The ability catalog (E9.1): written by cmd/seed from content/abilities.
INSERT INTO abilities (id, name, description, kind, definition, version)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name, description = excluded.description, kind = excluded.kind,
    definition = excluded.definition, version = excluded.version;

-- name: CountAbilities :one
SELECT count(*) FROM abilities;

-- name: UpdateTeamCosmetics :execrows
-- E16.2: the cosmetic edits of a league file. The park's physics stay;
-- only its name changes.
UPDATE teams SET city = sqlc.arg(city), name = sqlc.arg(name), abbrev = sqlc.arg(abbrev),
    colors = sqlc.arg(colors), park = json_set(park, '$.name', CAST(sqlc.arg(park_name) AS TEXT))
WHERE id = sqlc.arg(id);

-- name: SetTeamAbbrev :execrows
UPDATE teams SET abbrev = ? WHERE id = ?;

-- name: UpdateLeagueName :execrows
UPDATE leagues SET name = ? WHERE id = ?;

-- name: UpdateDivisionName :execrows
UPDATE divisions SET name = ? WHERE id = ?;

-- name: ListTeamIdentities :many
-- E16.2: what the boot check compares with the league file.
SELECT t.id, t.city, t.name, t.abbrev, t.colors, t.park, t.division_id, d.league_id, d.name AS division_name, l.name AS league_name
FROM teams t
JOIN divisions d ON d.id = t.division_id
JOIN leagues l ON l.id = d.league_id
ORDER BY t.id;

-- name: ListDivisionsAll :many
SELECT d.id, d.league_id, d.name, l.name AS league_name FROM divisions d JOIN leagues l ON l.id = d.league_id ORDER BY d.id;

-- name: GetAttributesVersion :one
-- One attributes version of a player (E16.3: a season's pinned version).
SELECT version, attrs, visible, valid_from FROM player_attributes WHERE player_id = ? AND version = ?;
