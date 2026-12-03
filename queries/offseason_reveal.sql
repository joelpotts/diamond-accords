-- Sunday's Reveal (E19.6): the published marker, each team's draw, and
-- the public read of the ledger. offseason_changes.before/after hold
-- hidden attribute values: the API turns them into deltas, never serves
-- them as they are.

-- name: GetOffseasonReveal :one
SELECT season_id, revealed_at, items_version FROM offseason_reveals WHERE season_id = ?;

-- name: InsertOffseasonReveal :exec
INSERT INTO offseason_reveals (season_id, revealed_at, items_version) VALUES (?, ?, ?);

-- name: InsertOffseasonDraw :exec
INSERT INTO offseason_draws (season_id, team_id, reveal_order, final_rank, slot, item_id, applied_item_id, hoppered)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListOffseasonDraws :many
-- In reveal order, with the drawn and applied items' public names.
SELECT d.team_id, d.reveal_order, d.final_rank, d.slot, d.item_id, d.applied_item_id, d.hoppered,
       di.name AS drawn_name, di.description AS drawn_description, ai.name AS applied_name, ai.description AS applied_description
FROM offseason_draws d
LEFT JOIN offseason_items di ON di.id = d.item_id
LEFT JOIN offseason_items ai ON ai.id = d.applied_item_id
WHERE d.season_id = ? ORDER BY d.reveal_order;

-- name: ListOffseasonCandidatesForReveal :many
-- Saturday's candidates with their preview targets, for the Reveal itself.
SELECT team_id, slot, item_id, targets FROM offseason_candidates WHERE season_id = ? ORDER BY team_id, slot;

-- name: ListOffseasonCandidateNames :many
-- Each team's candidates' names in slot order (the Reveal's drawnFrom).
SELECT c.team_id, c.slot, i.name
FROM offseason_candidates c JOIN offseason_items i ON i.id = c.item_id
WHERE c.season_id = ? ORDER BY c.team_id, c.slot;

-- name: ListOffseasonLedger :many
-- The ledger for the public Reveal: explicit columns; before/after are
-- turned into deltas by the API and never served as they are.
SELECT seq, reveal_order, team_id, source, item_id, kind, player_id, other_team_id, targets, before, after
FROM offseason_changes WHERE season_id = ? ORDER BY seq;

-- name: ListAbilityNames :many
-- Every ability's public name (the Reveal's ability changes).
SELECT id, name FROM abilities ORDER BY id;
