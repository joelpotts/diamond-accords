-- Saturday's Audit (E18.4): the drawn categories and awards, each team's
-- known-for categories and candidates. Candidates' targets are Saturday's
-- preview: stored for the Reveal (E19.6) and tools, never served.

-- name: GetOffseasonAudit :one
SELECT season_id, audited_at, categories_version, items_version FROM offseason_audits WHERE season_id = ?;

-- name: InsertOffseasonAudit :exec
INSERT INTO offseason_audits (season_id, audited_at, categories_version, items_version) VALUES (?, ?, ?, ?);

-- name: InsertOffseasonCategory :exec
INSERT INTO offseason_categories (season_id, category_id, draw_order, name, award, kind, scope, winner_team_id,
    winner_player_id, value, display, tied, ranks)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: InsertOffseasonKnownFor :exec
INSERT INTO offseason_known_for (season_id, team_id, slot, category_id, rank) VALUES (?, ?, ?, ?, ?);

-- name: InsertOffseasonCandidate :exec
INSERT INTO offseason_candidates (season_id, team_id, slot, item_id, targets) VALUES (?, ?, ?, ?, ?);

-- name: ListOffseasonCategories :many
SELECT season_id, category_id, draw_order, name, award, kind, scope, winner_team_id, winner_player_id, value, display, tied, ranks
FROM offseason_categories WHERE season_id = ? ORDER BY draw_order;

-- name: ListOffseasonKnownFor :many
SELECT k.team_id, k.slot, k.category_id, k.rank, c.name
FROM offseason_known_for k JOIN offseason_categories c ON c.season_id = k.season_id AND c.category_id = k.category_id
WHERE k.season_id = ? ORDER BY k.team_id, k.slot;

-- name: ListOffseasonCandidates :many
SELECT c.team_id, c.slot, c.item_id, c.targets, i.name, i.description, i.kind, k.category_id
FROM offseason_candidates c
JOIN offseason_items i ON i.id = c.item_id
JOIN offseason_known_for k ON k.season_id = c.season_id AND k.team_id = c.team_id AND k.slot = c.slot
WHERE c.season_id = ? ORDER BY c.team_id, c.slot;

-- name: ListPreviousCategoryIDs :many
-- The categories drawn in the season before season (E16.3's link): none
-- for a league's first season.
SELECT oc.category_id FROM offseason_categories oc
JOIN seasons s ON s.previous_season_id = oc.season_id
WHERE s.id = ? ORDER BY oc.draw_order;
