-- Season stat totals (E12.1): summary tables kept in step with the stat
-- lines by the end-of-game transaction and rebuilt from them on demand.

-- name: AddSeasonBatting :exec
-- One game's batting line added to the player's season total.
INSERT INTO season_batting (season_id, player_id, team_id, g, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf,
    sh, lob, pitches_seen, fouls, bunts, wt_flyouts, hr_long_ft, ability_triggers)
VALUES (?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (season_id, player_id, team_id) DO UPDATE SET
    g = g + 1, pa = pa + excluded.pa, ab = ab + excluded.ab, r = r + excluded.r, h = h + excluded.h,
    d2b = d2b + excluded.d2b, d3b = d3b + excluded.d3b, hr = hr + excluded.hr, rbi = rbi + excluded.rbi,
    bb = bb + excluded.bb, so = so + excluded.so, hbp = hbp + excluded.hbp, sb = sb + excluded.sb,
    cs = cs + excluded.cs, sf = sf + excluded.sf, sh = sh + excluded.sh, lob = lob + excluded.lob,
    pitches_seen = pitches_seen + excluded.pitches_seen, fouls = fouls + excluded.fouls,
    bunts = bunts + excluded.bunts, wt_flyouts = wt_flyouts + excluded.wt_flyouts,
    hr_long_ft = max(hr_long_ft, excluded.hr_long_ft), -- the season's longest, not a sum
    ability_triggers = ability_triggers + excluded.ability_triggers;

-- name: AddSeasonPitching :exec
-- One game's pitching line added to the pitcher's season total.
INSERT INTO season_pitching (season_id, player_id, team_id, g, outs, bf, h, r, er, bb, so, hbp, hr, w, l, pitches, wp)
VALUES (?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (season_id, player_id, team_id) DO UPDATE SET
    g = g + 1, outs = outs + excluded.outs, bf = bf + excluded.bf, h = h + excluded.h, r = r + excluded.r,
    er = er + excluded.er, bb = bb + excluded.bb, so = so + excluded.so, hbp = hbp + excluded.hbp,
    hr = hr + excluded.hr, w = w + excluded.w, l = l + excluded.l, pitches = pitches + excluded.pitches,
    wp = wp + excluded.wp;

-- name: DeleteSeasonBatting :exec
DELETE FROM season_batting WHERE season_id = ?;

-- name: DeleteSeasonPitching :exec
DELETE FROM season_pitching WHERE season_id = ?;

-- name: RebuildSeasonBatting :exec
-- A season's batting totals from its final games' lines (exhibitions have
-- no season, so they never count).
INSERT INTO season_batting (season_id, player_id, team_id, g, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf,
    sh, lob, pitches_seen, fouls, bunts, wt_flyouts, hr_long_ft, ability_triggers)
SELECT g.season_id, bl.player_id, bl.team_id, count(*), sum(bl.pa), sum(bl.ab), sum(bl.r), sum(bl.h), sum(bl.d2b),
       sum(bl.d3b), sum(bl.hr), sum(bl.rbi), sum(bl.bb), sum(bl.so), sum(bl.hbp), sum(bl.sb), sum(bl.cs), sum(bl.sf),
       sum(bl.sh), sum(bl.lob), sum(bl.pitches_seen), sum(bl.fouls), sum(bl.bunts), sum(bl.wt_flyouts),
       max(bl.hr_long_ft), sum(bl.ability_triggers)
FROM batting_lines bl JOIN games g ON g.id = bl.game_id
WHERE g.season_id = ? AND g.status = 'final'
GROUP BY g.season_id, bl.player_id, bl.team_id;

-- name: RebuildSeasonPitching :exec
INSERT INTO season_pitching (season_id, player_id, team_id, g, outs, bf, h, r, er, bb, so, hbp, hr, w, l, pitches, wp)
SELECT g.season_id, pl.player_id, pl.team_id, count(*), sum(pl.outs), sum(pl.bf), sum(pl.h), sum(pl.r), sum(pl.er),
       sum(pl.bb), sum(pl.so), sum(pl.hbp), sum(pl.hr), sum(pl.decision = 'W'), sum(pl.decision = 'L'), sum(pl.pitches),
       sum(pl.wp)
FROM pitching_lines pl JOIN games g ON g.id = pl.game_id
WHERE g.season_id = ? AND g.status = 'final'
GROUP BY g.season_id, pl.player_id, pl.team_id;

-- name: ListSeasonBatting :many
-- A season's batting totals by player and team (tests and tools compare
-- incremental and rebuilt totals with it). The rates are in the views
-- v_season_batting/v_season_pitching, read by hand-written SQL: sqlc
-- types their nullable REAL columns as float64, so never select them here.
SELECT * FROM season_batting WHERE season_id = ? ORDER BY player_id, team_id;

-- name: ListSeasonPitching :many
SELECT * FROM season_pitching WHERE season_id = ? ORDER BY player_id, team_id;
