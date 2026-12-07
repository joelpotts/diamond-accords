-- Team legacy (E23.4): what narration knows about a team's history,
-- frozen into a season game's setup when it is built.

-- name: GetTeamLegacy :one
-- The team's crowns now, whether it was the previous season's champion,
-- and whether the previous season's Reveal sent it into the Hopper.
SELECT t.crowns,
       CAST(EXISTS (SELECT 1 FROM season_results r
                    WHERE r.season_id = sqlc.arg(previous_season_id) AND r.team_id = t.id AND r.champion = 1) AS INTEGER) AS defending,
       CAST(EXISTS (SELECT 1 FROM offseason_changes c
                    WHERE c.season_id = sqlc.arg(previous_season_id) AND c.team_id = t.id AND c.kind = 'hopper_reset') AS INTEGER) AS hoppered
FROM teams t WHERE t.id = sqlc.arg(team_id);

-- name: ListHopperReturns :many
-- The players the previous season's Reveal brought back to the team from
-- the Hopper pool (E22.1's hopper_in rows with source pool), by ID.
SELECT player_id FROM offseason_changes
WHERE season_id = ? AND team_id = ? AND kind = 'hopper_in' AND player_id IS NOT NULL
  AND json_extract(after, '$.extra.source') = 'pool'
ORDER BY player_id;
