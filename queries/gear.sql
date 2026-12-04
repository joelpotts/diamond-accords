-- Gear (E20.1, docs/gear.md). gear_types carries no faction or origin:
-- they're content only.

-- name: UpsertGearType :exec
INSERT INTO gear_types (id, name, description, slot, rarity, definition) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, description = excluded.description, slot = excluded.slot,
    rarity = excluded.rarity, definition = excluded.definition;

-- name: InsertGear :exec
INSERT INTO gear (serial, type_id, number, name, slot, rarity, bonuses, ability_id, holder_player_id,
    made_for_player_id, acquired_season, source, retired_into, created_season)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: NextGearNumber :one
SELECT CAST(COALESCE(MAX(number), 0) + 1 AS INTEGER) AS next FROM gear WHERE type_id = ?;

-- name: ListGearByHolders :many
SELECT serial, type_id, number, name, slot, rarity, bonuses, ability_id, holder_player_id, made_for_player_id,
    acquired_season, source, retired_into, created_season
FROM gear WHERE holder_player_id IN (sqlc.slice('ids')) AND retired_into IS NULL
ORDER BY holder_player_id, serial;

-- name: GetGear :one
SELECT serial, type_id, number, name, slot, rarity, bonuses, ability_id, holder_player_id, made_for_player_id,
    acquired_season, source, retired_into, created_season
FROM gear WHERE serial = ?;

-- name: ListLostAndFound :many
SELECT serial, type_id, number, name, slot, rarity, bonuses, ability_id, holder_player_id, made_for_player_id,
    acquired_season, source, retired_into, created_season
FROM gear WHERE holder_player_id IS NULL AND retired_into IS NULL ORDER BY serial;

-- name: InsertGearEvent :exec
INSERT INTO gear_events (serial, seq, season_number, kind, from_player_id, to_player_id, from_team_id, to_team_id,
    source, change_id)
VALUES (sqlc.arg(serial), (SELECT COALESCE(MAX(seq), 0) + 1 FROM gear_events WHERE serial = sqlc.arg(serial)),
    sqlc.arg(season_number), sqlc.arg(kind), sqlc.arg(from_player_id), sqlc.arg(to_player_id), sqlc.arg(from_team_id),
    sqlc.arg(to_team_id), sqlc.arg(source), sqlc.arg(change_id));

-- name: ListGearEvents :many
SELECT serial, seq, season_number, kind, from_player_id, to_player_id, from_team_id, to_team_id, source, change_id
FROM gear_events WHERE serial = ? ORDER BY seq;

-- name: ListGearTypes :many
SELECT id, name, description, slot, rarity, definition FROM gear_types ORDER BY id;

-- name: ListActiveGear :many
-- Every piece not melted (E20.2: the offseason's gear state).
SELECT serial, type_id, number, name, slot, rarity, bonuses, ability_id, holder_player_id, made_for_player_id,
    acquired_season, source, retired_into, created_season
FROM gear WHERE retired_into IS NULL ORDER BY serial;

-- name: ListGearMaxNumbers :many
SELECT type_id, CAST(MAX(number) AS INTEGER) AS max_number FROM gear GROUP BY type_id ORDER BY type_id;

-- name: ClearGearHolder :exec
-- First step of saving moves: NULL holders never collide on (holder, slot).
UPDATE gear SET holder_player_id = NULL WHERE serial = ?;

-- name: UpdateGear :exec
UPDATE gear SET name = ?, rarity = ?, bonuses = ?, ability_id = ?, holder_player_id = ?, made_for_player_id = ?,
    acquired_season = ?, source = ?, retired_into = ?
WHERE serial = ?;

-- name: ListLostAndFoundPage :many
SELECT serial, type_id, number, name, slot, rarity, bonuses, ability_id, holder_player_id, made_for_player_id,
    acquired_season, source, retired_into, created_season
FROM gear WHERE holder_player_id IS NULL AND retired_into IS NULL ORDER BY serial LIMIT ? OFFSET ?;

-- name: CountLostAndFound :one
SELECT COUNT(*) FROM gear WHERE holder_player_id IS NULL AND retired_into IS NULL;

-- name: ListGearEventsBySerials :many
SELECT serial, seq, season_number, kind, from_player_id, to_player_id, from_team_id, to_team_id, source, change_id
FROM gear_events WHERE serial IN (sqlc.slice('serials')) ORDER BY serial, seq;

-- name: ListAbilitiesByIDs :many
-- Gear abilities' public entries (E20.3): the definition gives polarity and owner.
SELECT id, name, description, definition FROM abilities WHERE id IN (sqlc.slice('ids')) ORDER BY id;
