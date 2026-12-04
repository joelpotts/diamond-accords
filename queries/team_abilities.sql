-- Team ability grants (E21.3).

-- name: InsertTeamAbilityGrant :execrows
-- Idempotent: awarding twice, or from the Reveal and then the next-season
-- step, gives the same rows.
INSERT OR IGNORE INTO team_ability_grants (season_number, team_id, ability_id, params, source) VALUES (?, ?, ?, ?, ?);

-- name: ListTeamAbilityGrants :many
SELECT season_number, team_id, ability_id, params, source FROM team_ability_grants
WHERE season_number = ? ORDER BY team_id, ability_id;
