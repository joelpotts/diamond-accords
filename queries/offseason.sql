-- The offseason (E19.1): the item registry and the ledger of applied
-- changes. before/after hold hidden attribute values: public reads select
-- explicit columns and serve deltas, never the values.

-- name: UpsertOffseasonItem :exec
-- No faction or origin: they're content only.
INSERT INTO offseason_items (id, name, description, kind, impl, version) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, description = excluded.description, kind = excluded.kind,
    impl = excluded.impl, version = excluded.version;

-- name: InsertOffseasonChange :exec
INSERT INTO offseason_changes (season_id, seq, reveal_order, team_id, source, item_id, kind, player_id, other_team_id,
    targets, before, after, revealed_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListOffseasonChangesBySeason :many
SELECT season_id, seq, reveal_order, team_id, source, item_id, kind, player_id, other_team_id, targets, before, after, revealed_at
FROM offseason_changes WHERE season_id = ? ORDER BY seq;

-- name: ListOffseasonChangesByPlayer :many
SELECT season_id, seq, reveal_order, team_id, source, item_id, kind, player_id, other_team_id, targets, before, after, revealed_at
FROM offseason_changes WHERE player_id = ? ORDER BY season_id, seq;

-- name: ListOffseasonChangesByTeam :many
SELECT season_id, seq, reveal_order, team_id, source, item_id, kind, player_id, other_team_id, targets, before, after, revealed_at
FROM offseason_changes WHERE team_id = ? ORDER BY season_id, seq;

-- name: ListOffseasonItems :many
SELECT id, name, description, kind, impl, version FROM offseason_items ORDER BY id;

-- name: ListPitchPolishChanges :many
-- Every Pitch Polish change (E19.4): its growth cap counts what earlier
-- offseasons added.
SELECT player_id, targets, before, after FROM offseason_changes
WHERE item_id = 'pitch_polish' AND kind = 'pitch' AND player_id IS NOT NULL
ORDER BY season_id, seq;
