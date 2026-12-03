-- A season's stats for the Audit (E18.3): store.OffseasonStats builds
-- offseason.SeasonStats from these. Final season games only: the summary
-- tables and v_season_team count nothing else. The CASTs give sqlc (and
-- the view's sums) concrete integer types.

-- name: OffseasonPlayers :many
-- Every batting row of the season (all nine bat, so pitchers too), with
-- the player's pitching row for the same team merged in.
SELECT b.player_id, b.team_id, b.g, b.pa, b.ab, b.r, b.h, b.d2b, b.d3b, b.hr, b.rbi, b.bb, b.so, b.hbp, b.sb, b.cs, b.sf,
       b.sh, b.lob, b.pitches_seen, b.fouls, b.bunts, b.wt_flyouts, b.hr_long_ft, b.ability_triggers,
       CAST(COALESCE(p.outs, 0) AS INTEGER)    AS outs,
       CAST(COALESCE(p.so, 0) AS INTEGER)      AS pitch_so,
       CAST(COALESCE(p.bb, 0) AS INTEGER)      AS pitch_bb,
       CAST(COALESCE(p.hr, 0) AS INTEGER)      AS pitch_hr,
       CAST(COALESCE(p.hbp, 0) AS INTEGER)     AS pitch_hbp,
       CAST(COALESCE(p.wp, 0) AS INTEGER)      AS wp,
       CAST(COALESCE(p.pitches, 0) AS INTEGER) AS pitches
FROM season_batting b
LEFT JOIN season_pitching p ON p.season_id = b.season_id AND p.player_id = b.player_id AND p.team_id = b.team_id
WHERE b.season_id = ?
ORDER BY b.player_id, b.team_id;

-- name: OffseasonPlayerErrors :many
-- e is errors; chances are putouts plus assists (E19.3's Glove Relic tie-break).
SELECT fl.player_id, fl.team_id, CAST(sum(fl.e) AS INTEGER) AS e, CAST(sum(fl.po + fl.a) AS INTEGER) AS chances
FROM fielding_lines fl JOIN games g ON g.id = fl.game_id
WHERE g.season_id = ? AND g.status = 'final'
GROUP BY fl.player_id, fl.team_id;

-- name: OffseasonRBIOneRun :many
-- RBI in final games decided by exactly one run (E19.3's Clutch Inheritance).
SELECT bl.player_id, bl.team_id, CAST(sum(bl.rbi) AS INTEGER) AS rbi
FROM batting_lines bl JOIN games g ON g.id = bl.game_id
WHERE g.season_id = ? AND g.status = 'final' AND abs(g.away_score - g.home_score) = 1
GROUP BY bl.player_id, bl.team_id;

-- name: OffseasonTeams :many
-- Every team with a standings row (a final game), its team-line sums
-- (v_season_team) and its longest streaks. tl_g is the games team_lines
-- has: fewer than w + l means games played before E18.1 that
-- `recompute-stats --all` hasn't filled in.
SELECT s.team_id, s.w, s.l, s.rs, s.ra, s.best_win_streak, s.worst_loss_streak,
       CAST(COALESCE(t.g, 0) AS INTEGER)                 AS tl_g,
       CAST(COALESCE(t.e, 0) AS INTEGER)                 AS e,
       CAST(COALESCE(t.dp_turned, 0) AS INTEGER)         AS dp_turned,
       CAST(COALESCE(t.one_run_w, 0) AS INTEGER)         AS one_run_w,
       CAST(COALESCE(t.one_run_g, 0) AS INTEGER)         AS one_run_g,
       CAST(COALESCE(t.comeback_w, 0) AS INTEGER)        AS comeback_w,
       CAST(COALESCE(t.walk_off_l, 0) AS INTEGER)        AS walk_off_l,
       CAST(COALESCE(t.extra_inning_g, 0) AS INTEGER)    AS extra_inning_g,
       CAST(COALESCE(t.worst_loss_margin, 0) AS INTEGER) AS worst_loss_margin
FROM standings s
LEFT JOIN v_season_team t ON t.season_id = s.season_id AND t.team_id = s.team_id
WHERE s.season_id = ?
ORDER BY s.team_id;
