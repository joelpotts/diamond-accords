-- Grievances (E21.1, E21.2).

-- name: InsertGrievance :exec
INSERT INTO grievances (season_id, plaintiff_id, defendant_id, stakes, stakes_index) VALUES (?, ?, ?, ?, ?);

-- name: ListSeasonGrievances :many
-- A season's Grievances with both teams, in division order (league,
-- division), plaintiff by name. remaining: the pair's season games still to
-- play (scheduled or in progress; never failed or aborted ones).
SELECT g.plaintiff_id, g.defendant_id, g.stakes, g.verdict,
       p.abbrev AS p_abbrev, p.city AS p_city, p.name AS p_name, p.colors AS p_colors,
       d.abbrev AS d_abbrev, d.city AS d_city, d.name AS d_name, d.colors AS d_colors,
       (SELECT count(*) FROM games gm
        WHERE gm.season_id = g.season_id AND gm.kind = 'season' AND gm.status IN ('scheduled', 'in_progress')
          AND ((gm.away_team_id = g.plaintiff_id AND gm.home_team_id = g.defendant_id)
            OR (gm.away_team_id = g.defendant_id AND gm.home_team_id = g.plaintiff_id))) AS remaining
FROM grievances g
JOIN teams p ON p.id = g.plaintiff_id
JOIN teams d ON d.id = g.defendant_id
JOIN divisions dv ON dv.id = p.division_id
WHERE g.season_id = ?
ORDER BY dv.league_id, dv.id, p.city, p.name, p.id;
