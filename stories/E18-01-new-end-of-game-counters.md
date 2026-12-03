# E18.1 — New end-of-game counters

| Field | Value |
|---|---|
| **Epic** | E18 — The Audit |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | — |
| **Blocks** | E18.3 |
| **Plan refs** | M5 plan §5 (Computation), §7, §8.1 |
| **Area** | backend |
| **Status** | Done |

## User story

As the Audit (E18.3, E18.4), I need every number the category pool ranks teams and players by to be counted at the end of each game and summed per season, so that drawing "Most Foul Balls" or "The Lazarus Cup" is a lookup, not a replay of every event log on Saturday.

## Context

**Revised 2026-12-03 (implemented):** differences from the text below.
- **Built as specified:** the fields, rules, migration (`00012_audit_counters.sql`), queries, store changes and docs below. `v_season_team`'s columns and names are exactly the ones in the migration text, which is what E18.3 expects.
- **A `pitch` for a batter not in the lineups is now a malformed log** (`stats.ErrMalformed`), like every other event naming a player; before, `pitch` events were only counted for the pitcher and never looked up. The engine always pitches to a lineup batter.
- **WP goes on the fielding team's pitching line** (the scorer's `pit`), not a lookup of `wild_pitch.pitcherId`: each team has one pitcher, so they're the same line.
- **`MaxDeficit` uses `Totals.R`**, which already is the running score, instead of a second running score.
- **The existing hand-scored fixtures** (`TestHandScoredErrorsSacFlyDPWalkOff`, `TestHandScoredWalkOffGroundOut`) compare whole box scores, so they now also state each batter's pitches seen, one foul, and `Team` (a DP turned, a max deficit of 1 each side, the away walk-off loss). The new fixture is `TestHandScoredAuditCounters`: one game that covers every acceptance item (and a bad `ability_triggered` payload that doesn't parse).
- **`team_lines` are written inside `writeLines`**, so the fault-injection steps `standings` and `totals` (added to `TestFinishGameIsAtomic`) fail after they're written and must roll them back.
- **`linesDiffer` treats missing `team_lines` as a difference**, so `recompute-stats --all` fills them for old games; `ReplaceLines` and `ResetFailedGame` share one `lineDeleters` list.
- **The Down migration** drops the views before the columns (SQLite refuses to drop a column a view selects) and recreates them as 00007 made them. `TestAuditMigrationBackfillsShAndLOB` migrates down to 11 and up again to check the `sh`/`lob` backfill.
- **Tests on real games:** `TestSeasonTotalsMatchARebuild` (50 games) now also checks standings (streaks included) against a rebuild, `StoredBoxScore` equals `FromEvents` for every game, the streaks against the results, and `v_season_team` against a brute-force count from the event logs. Those 50 games had 26 one-run games, 4 walk-off losses, 3 comeback wins, 62 double plays and no extra innings, so `extra_inning_g` is checked against hand-written `team_lines` rows in `TestStandingsOfAMiniSeason`, with the streaks of its six games.
- **Recompute:** `TestRecomputeFillsAuditCounters` zeroes the new columns and deletes `team_lines` (a database from before the migration); one `--all` run restores them exactly and a second reports `0 recomputed`.
- **No API change:** the DTOs aren't touched; the existing exact-key API tests pass unchanged.
- **Two other readers of `stats.BoxScore` changed:** the web replay fixture `web/src/test/fixtures/game-boxscore.json` is `stats.BoxScore` JSON, so it was regenerated (`TestWebFixture -update`); the diff only adds the new keys and `team`, `game.ndjson` is unchanged and the web replay tests pass. `TestAnnouncementPayload` (`internal/abilities`) asserted that ability announcements never change a box score; it now checks they change only the owner's `AbilityTriggers` (by exactly the number of announcements).
- **Play is unchanged:** `make calibrate-smoke` output is identical to `main`'s apart from the wall-clock line.
- **An existing database** needs `go run ./cmd/recompute-stats --all` once after it's migrated (`docs/schema.md`, `docs/ops/backup-restore.md`).

**Product decisions (already made):**
- The Audit ranks teams in about 36 **categories** (M5 plan §7), each by a season stat. `†` marks the ones that "need a new counter in the end-of-game summaries"; the rest "come from existing tables" (§7).
- Stats keep being computed as today, in the end-of-game transaction (E6.4) and the season summary tables (E12.1). Only the API seals them (§5, E17.1).
- The event log is the source of truth (D3): every new counter is derived from it by the pure `stats.FromEvents` and can be rebuilt by `cmd/recompute-stats`.
- Some items pick targets by these counters too: "the player with the most runners left on base" (Laugh-Track Confidence), "the batter with the most warning-track flyouts" (Deep Core Sample), "the player hit by the most pitches" (Premium Coverage) (§8.1).

**How it works today:**
- `stats.FromEvents` (`internal/stats/boxscore.go:119-133`) scores a log with the rules in `internal/stats/rules.go`; `scorer.observe` (:70-299) switches on the payload type. It counts per batter PA, AB, R, H, 2B, 3B, HR, RBI, BB, SO, HBP, SB, CS, SF, SH, LOB (`BattingLine`, `boxscore.go:47-68`); per pitcher Outs, BF, H, R, ER, BB, SO, HBP, HR, Pitches, Strikes, Decision (`PitchingLine`, :81-96); per fielder PO, A, E, DP (`FieldingLine`, :99-107); per team R, H, E, LOB (`TeamTotals`, :39-44). It **ignores**: `pitch` results other than counting them for the pitcher (:118-122), `ball_in_play`'s `zone` and `bunt` (:124-127), `home_run.distance` (:214-225), `wild_pitch`, `game_end.walkOff`, the running score, and every `custom` event (`ability_triggered`).
- The end-of-game transaction `store.FinishGame` (`internal/store/finish.go:87-156`): `writeLines` (:192-228) inserts `batting_lines`, `pitching_lines`, `fielding_lines`; `applyResult`/`addResult` (:233-284) update `standings` (W, L, RS, RA, a signed current `streak`, `last10`); `applySeasonTotals` (`internal/store/season_totals.go:15-44`) adds to `season_batting`/`season_pitching`.
- Tables: `migrations/00005_stat_lines_and_standings.sql` (lines and `standings`), `migrations/00007_season_stat_totals.sql` (`season_batting` without `sh` and `lob`; `season_pitching` with `pitches`; the views `v_season_batting`, `v_season_pitching`). Queries: `queries/lines.sql`, `queries/stats.sql`, `queries/standings.sql`.
- Rebuilds: `store.ReplaceLines` (`finish.go:400-449`, compares with `linesDiffer` :452-503), `store.RecomputeStandings` (:291-312, schedule order from `ListFinalSeasonGames`, `queries/games.sql:63-68`), `store.RecomputeSeasonTotals` (`season_totals.go:50-67`). `cmd/recompute-stats/main.go` runs `ReplaceLines` per game, then both recomputes per season. `store.ResetFailedGame` (`finish.go:370-395`) deletes a failed game's lines.
- Other readers of the line tables: `store.StoredBoxScore` (`internal/store/games_read.go:213-274`, rebuilds a box score from the lines for `GET /games/{id}/boxscore`), `internal/export/export.go:466-570` (Parquet, explicit column lists), `internal/store/league.go:513-544` (season sums with explicit columns). `dto.NewBoxScore` (`internal/api/dto/games.go:422`) converts field by field, so new `stats` fields don't reach the box score API.
- Event payloads used below (`internal/engine/events/payloads.go`): `Pitch{BatterID, PitcherID, Result, Bunt}` (:164-177, `ResultFoul` :145); `BallInPlay{BatterID, Zone, Bunt, HitType}` (:205-216); `Out{BatterID, Kind, OutsOnPlay, Zone}` (:348-358, kinds :337-345); `Sacrifice{BatterID, Kind}` (:371-376); `HomeRun{BatterID, Distance}` (:326-331); `WildPitch{PitcherID}` (:420-423); `RunScored` (:448-453); `GameEnd{Away, Home, WalkOff}` (:122-128). `ability_triggered` is a `custom` event read with `events.ParseAbilityTriggered` (`internal/engine/events/custom.go:142-187`), owner in `PlayerID`.
- Zones: a ball in play landing within `zones.warningTrackFt` (15 ft, `config/sim.yaml:145`) of the fence, or off it, has `zone: "warning_track"` (`internal/engine/bip/flight.go:107-108`). **No payload carries a fly ball's distance**: only `home_run` has `distance` (E12.5's Revised note).

**The category check.** Every M5 plan §7 category against what the summary tables (`season_batting`, `season_pitching`, `standings`) hold today:

| # | Category | Source today | Needs |
|---|---|---|---|
| 1 | Most home runs | `season_batting.hr` | — |
| 2 | Highest team batting average | `season_batting.h / ab` | — |
| 3 | Most doubles | `season_batting.d2b` | — |
| 4 | Most triples | `season_batting.d3b` | — |
| 5 | Most stolen bases | `season_batting.sb` | — |
| 6 | Most walks drawn | `season_batting.bb` | — |
| 7 | Fewest batter strikeouts | `season_batting.so` | — |
| 8 | Most runs scored | `standings.rs` | — |
| 9 | Most strikeouts thrown | `season_pitching.so` | — |
| 10 | Fewest walks allowed | `season_pitching.bb` | — |
| 11 | Fewest runs allowed | `standings.ra` | — |
| 12 | Fewest errors | per game only (`fielding_lines.e`) | **team `e`** in `team_lines` |
| 13 | Most double plays turned | `fielding_lines.dp` counts each fielder in the play, so a sum overcounts | **team `dp_turned`** |
| 14 | Most one-run wins | only `games` scores | **`team_lines` (`won`, `rs`, `ra`)** |
| 15 | Longest win streak | `standings.streak` is only the current streak | **`standings.best_win_streak`** |
| 16 | Longest single home run | only the `home_run` payload | **`hr_long_ft`** (batting line, season max) |
| 17 | Most errors | as 12 | as 12 |
| 18 | Most batter strikeouts | `season_batting.so` | — |
| 19 | Most runners left on base | `batting_lines.lob` exists but `season_batting` lacks it; team LOB only in `games.final_state` JSON | **`season_batting.lob`, team `lob`** |
| 20 | Most hit-by-pitches taken | `season_batting.hbp` | — |
| 21 | Most wild pitches / HBP thrown | HBP: `season_pitching.hbp`; WP: nowhere | **`wp`** (pitching line, season) |
| 22 | Most home runs allowed | `season_pitching.hr` | — |
| 23 | Most times caught stealing | `season_batting.cs` | — |
| 24 | Longest losing streak | as 15 | **`standings.worst_loss_streak`** |
| 25 | Most extra-inning games | only `games.innings` | **`team_lines.innings`** |
| 26 | Most walk-off losses | only the `game_end` payload | **team `walk_off_loss`** |
| 27 | Biggest blowout loss | only `games` scores | **`team_lines` (`rs`, `ra`)** |
| 28 | Most comeback wins (trailing by 3+) | nowhere | **team `max_deficit`** |
| 29 | Most foul balls † | nowhere | **`fouls`** (batting line, season) |
| 30 | Most pitches seen † | nowhere (`pitches` is the pitcher's) | **`pitches_seen`** (batting line, season) |
| 31 | Most flyouts to the warning track † | nowhere | **`wt_flyouts`** (batting line, season) |
| 32 | Most bunts | `sh` counts sacrifice bunts only | **`bunts`** (batting line, season) |
| 33 | Most sacrifice flies | `season_batting.sf` | — |
| 34 | Most games decided by exactly 1 run | only `games` scores | **`team_lines` (`rs`, `ra`)** |
| 35 | Fewest home runs | `season_batting.hr` | — |
| 36 | Most ability triggers | only `custom` events | **`ability_triggers`** (batting line, season) |

**Decision: warning-track flyouts by zone, not distance.** The backlog note says "370+ ft caught", but no payload has a fly ball's distance, and adding one changes every event golden and the web fixture. The engine already names the zone near the fence `warning_track` (within 15 ft of the park's fence, so about 315 to 385 ft). A warning-track flyout is **a ball in play in the `warning_track` zone that is caught in the air**: the plate appearance ends with an `out` of kind `fly` or `line`, or a `sacrifice` of kind `fly`. That is the plan's category name ("flyouts to the warning track") and needs no engine change.

**Decision: team counters in a new table, player counters as columns.** Player counters go on the existing line tables and season summaries (additive columns). Team-level facts per game (errors, double plays, deficit, walk-off) go in a new `team_lines` table (one row per team per game), and the season view `v_season_team` sums them. The two streaks go on `standings`, because `addResult` already walks the games in order there.

**Decision: `ability_triggers` on the batting line.** Every player has exactly one batting line per game (the pitcher bats), so it's the per-player-per-game row. Team abilities (E21.3) announce with `team_ability_active`, not `ability_triggered`, so they don't count; a Prototype gear piece's ability (E20.1) fires as its holder's `ability_triggered` and does.

## Scope

- [x] **`internal/stats`** (pure; `boxscore.go`, `rules.go`):
  - `BattingLine` gains `PitchesSeen`, `Fouls`, `Bunts`, `WTFlyouts`, `HRLongFt`, `AbilityTriggers int` (JSON `pitchesSeen`, `fouls`, `bunts`, `wtFlyouts`, `hrLongFt`, `abilityTriggers`).
  - `PitchingLine` gains `WP int` (`wp`).
  - `BoxScore` gains `Team [2]TeamGame` (`team`) with `type TeamGame struct { DPTurned, MaxDeficit int; WalkOffLoss bool }` (`dpTurned`, `maxDeficit`, `walkOffLoss`).
  - Rules (add to `scorer.observe`):

    | Counter | Event | Rule |
    |---|---|---|
    | `PitchesSeen` | `pitch` | +1 for `BatterID`, every result (in play and HBP included). Pitches of a plate appearance cut short by the third out still count: the batter saw them. |
    | `Fouls` | `pitch` | +1 for `BatterID` when `Result == foul` (foul bunts included). |
    | `Bunts` | `ball_in_play` | +1 for `BatterID` when `Bunt` (bunted into play; foul bunts don't count). |
    | `WTFlyouts` | `ball_in_play`, then `out` / `sacrifice` | Remember the ball in play's `Zone` (reset at `plate_appearance_start`). On an `out` of kind `fly` or `line`, or a `sacrifice` of kind `fly`, with that zone `warning_track`: +1 for the batter. A ball dropped for an error, or a hit off the wall, doesn't count. |
    | `HRLongFt` | `home_run` | `max(HRLongFt, round(Distance))` for `BatterID`. |
    | `AbilityTriggers` | `custom` | +1 for `PlayerID` of an `ability_triggered` payload. A payload that doesn't parse, or names a player not in the lineups, is skipped (hooks write custom events; a bad one must not break a final game's stats). |
    | `WP` | `wild_pitch` | +1 for the fielding team's pitcher (`PitcherID`). |
    | `DPTurned` | `out` | +1 for the fielding team when `OutsOnPlay >= 2` (a triple play counts once). A strike-'em-out-throw-'em-out (strikeout then caught stealing) isn't counted, as in `FieldingLine.DP` today. |
    | `MaxDeficit` | `run_scored` | Keep the running score. After each run, the fielding team trails by `score[bat] − score[fld]`; `MaxDeficit[fld] = max(MaxDeficit[fld], that)`. A team never behind has 0. |
    | `WalkOffLoss` | `game_end` | `WalkOff` true: the away team (the loser) gets `true`. |
- [x] **Migration** (`make migrate-new name=audit_counters`, the next free number):
  ```sql
  -- +goose Up
  -- Counters for the Audit's categories (E18.1). Derived from the event log
  -- by stats.FromEvents like every other line; recompute-stats fills them
  -- for games played before this migration.
  ALTER TABLE batting_lines ADD COLUMN pitches_seen     INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE batting_lines ADD COLUMN fouls            INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE batting_lines ADD COLUMN bunts            INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE batting_lines ADD COLUMN wt_flyouts       INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE batting_lines ADD COLUMN hr_long_ft       INTEGER NOT NULL DEFAULT 0; -- longest HR of the game, feet; 0 = none
  ALTER TABLE batting_lines ADD COLUMN ability_triggers INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE pitching_lines ADD COLUMN wp INTEGER NOT NULL DEFAULT 0;

  ALTER TABLE season_batting ADD COLUMN sh               INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE season_batting ADD COLUMN lob              INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE season_batting ADD COLUMN pitches_seen     INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE season_batting ADD COLUMN fouls            INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE season_batting ADD COLUMN bunts            INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE season_batting ADD COLUMN wt_flyouts       INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE season_batting ADD COLUMN hr_long_ft       INTEGER NOT NULL DEFAULT 0; -- the season's longest, not a sum
  ALTER TABLE season_batting ADD COLUMN ability_triggers INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE season_pitching ADD COLUMN wp INTEGER NOT NULL DEFAULT 0;

  ALTER TABLE standings ADD COLUMN best_win_streak   INTEGER NOT NULL DEFAULT 0;
  ALTER TABLE standings ADD COLUMN worst_loss_streak INTEGER NOT NULL DEFAULT 0; -- a count: 7 = lost 7 in a row

  -- One row per team per game: team facts the box score knows and the
  -- player lines don't. Exhibitions get rows too, like the other lines.
  CREATE TABLE team_lines (
      game_id       TEXT NOT NULL REFERENCES games (id) ON DELETE CASCADE,
      team_id       TEXT NOT NULL REFERENCES teams (id) ON DELETE RESTRICT,
      home          INTEGER NOT NULL CHECK (home IN (0, 1)),
      won           INTEGER NOT NULL CHECK (won IN (0, 1)),
      rs            INTEGER NOT NULL,
      ra            INTEGER NOT NULL,
      innings       INTEGER NOT NULL,
      e             INTEGER NOT NULL, -- errors the team committed
      lob           INTEGER NOT NULL, -- per half-inning, as games.final_state
      dp_turned     INTEGER NOT NULL,
      max_deficit   INTEGER NOT NULL,
      walk_off_loss INTEGER NOT NULL CHECK (walk_off_loss IN (0, 1)),
      PRIMARY KEY (game_id, team_id)
  ) STRICT;
  CREATE INDEX team_lines_team ON team_lines (team_id);

  -- A team's season, for the Audit's team categories. No summary table:
  -- 2 rows per game, about 2,300 a season, summed on read.
  CREATE VIEW v_season_team AS
  SELECT g.season_id, tl.team_id,
         count(*)                                              AS g,
         sum(tl.won)                                           AS w,
         sum(1 - tl.won)                                       AS l,
         sum(tl.rs)                                            AS rs,
         sum(tl.ra)                                            AS ra,
         sum(tl.e)                                             AS e,
         sum(tl.lob)                                           AS lob,
         sum(tl.dp_turned)                                     AS dp_turned,
         sum(tl.won AND abs(tl.rs - tl.ra) = 1)                AS one_run_w,
         sum(abs(tl.rs - tl.ra) = 1)                           AS one_run_g,
         sum(tl.won AND tl.max_deficit >= 3)                   AS comeback_w,
         sum(tl.walk_off_loss)                                 AS walk_off_l,
         sum(tl.innings > COALESCE(json_extract(s.config, '$.ruleset.innings'), 9)) AS extra_inning_g,
         COALESCE(max(CASE WHEN tl.won = 0 THEN tl.ra - tl.rs END), 0) AS worst_loss_margin
  FROM team_lines tl
  JOIN games g ON g.id = tl.game_id
  JOIN seasons s ON s.id = g.season_id
  WHERE g.status = 'final'
  GROUP BY g.season_id, tl.team_id;

  -- Existing seasons: the two columns the per-game lines already have.
  UPDATE season_batting SET
      sh  = (SELECT COALESCE(sum(bl.sh), 0)  FROM batting_lines bl JOIN games g ON g.id = bl.game_id
             WHERE g.season_id = season_batting.season_id AND g.status = 'final'
               AND bl.player_id = season_batting.player_id AND bl.team_id = season_batting.team_id),
      lob = (SELECT COALESCE(sum(bl.lob), 0) FROM batting_lines bl JOIN games g ON g.id = bl.game_id
             WHERE g.season_id = season_batting.season_id AND g.status = 'final'
               AND bl.player_id = season_batting.player_id AND bl.team_id = season_batting.team_id);

  -- +goose Down
  DROP VIEW v_season_team;
  DROP INDEX team_lines_team;
  DROP TABLE team_lines;
  -- then one ALTER TABLE ... DROP COLUMN per added column, in reverse order
  ```
  `v_season_batting` and `v_season_pitching` select `b.*`/`p.*`: drop and recreate them in the migration with the same text, so sqlc's catalog (which expands `*` when it reads the `CREATE VIEW`) sees the new columns.
- [x] **Queries:** `queries/lines.sql` (`InsertBattingLine`, `InsertPitchingLine` with the new columns; new `InsertTeamLine`, `DeleteTeamLines`, `ListTeamLines`); `queries/stats.sql` (`AddSeasonBatting` adds every new column, with `hr_long_ft = max(hr_long_ft, excluded.hr_long_ft)`; `AddSeasonPitching` adds `wp`; `RebuildSeasonBatting`/`RebuildSeasonPitching` sum them, `max(bl.hr_long_ft)` for the longest); `queries/standings.sql` (`UpsertStanding` writes the two streak columns). `make sqlc`.
- [x] **Store** (`internal/store`):
  - `writeLines` inserts the new columns and the two `team_lines` rows (`home` from the side, `won` from `Totals[side].R > Totals[other].R`, `rs`/`ra`, `innings` = `box.Innings`, `e`/`lob` from `Totals[side]`, the rest from `box.Team[side]`).
  - `addResult`: after updating `Streak`, `BestWinStreak = max(BestWinStreak, Streak)` and `WorstLossStreak = max(WorstLossStreak, −Streak)`. `applyResult` passes them to `UpsertStanding`. `recomputeStandings` rebuilds them in schedule order, as it does the rest.
  - `applySeasonTotals` adds the new batting and pitching columns.
  - `linesDiffer` compares the new columns and the `team_lines` rows (missing rows are a difference, so old games get them on a recompute).
  - `ReplaceLines` and `ResetFailedGame` delete `team_lines` with the other lines.
  - `StoredBoxScore` (`games_read.go`) fills the new `BattingLine`/`PitchingLine` fields and `box.Team` from `team_lines` (when present), so it still equals `FromEvents` for a final game.
  - `BattingTotals`/`PitchingTotals` and the sum constants in `league.go:503-544` are **not** changed: the public season lines keep their fields. The Audit's category queries (E18.3) read the tables and `v_season_team` directly.
- [x] **`cmd/recompute-stats`:** no flag changes. Its package doc says it also fills the Audit counters and `team_lines` for older games. Running it twice changes nothing the second time.
- [x] **Docs:** `docs/stats.md`: the new rows in the Batting and Pitching tables, a "Team game lines" subsection (`team_lines`, `v_season_team` and each column's rule), the two streak columns, the warning-track rule; fix the stale "SH, SB, CS: always 0" row. `docs/schema.md`: the columns and the table. A line in `docs/ops/backup-restore.md` (or wherever recompute is described) that a database from before this story needs `recompute-stats --all` once.

## Out of scope

- The category registry, ranking functions and the weekly draw: E18.3 (it reads these counters).
- Showing any of the new counters on public pages or in the API: not planned. `dto` types don't change.
- Distances for fly balls in the event payloads (an engine change).
- The Parquet export of the new columns (`internal/export`): a follow-up if wanted; it lists its columns explicitly, so nothing breaks.
- Counting "strike-'em-out-throw-'em-out" as a double play.

## Technical notes

- **Purity:** `internal/stats` stays pure (stats-purity depguard rule). It may import `internal/engine/events` only, as now.
- **Determinism:** nothing in the engine, hooks, config or events changes. Engine goldens, the web fixture and `make calibrate-smoke` are unchanged; check `calibrate-smoke` is byte-identical with `main` (worktree method in the feature-development skill).
- **One transaction:** the new rows and columns are written inside `FinishGame`'s existing transaction; the fault-injection test (`TestFinishGameIsAtomic`, `internal/store/finish_test.go:141`) must cover a failure after `team_lines`.
- **Order matters for streaks only:** incremental streaks may differ from a recompute if games finish out of schedule order, exactly as `streak` and `last10` already do; `recomputeStandings` is canonical.
- **Gotchas:** `pitch` events also arrive during a plate appearance that ends without an outcome (third out on a steal): count them for the batter anyway, but they don't change PA (that rule is unchanged). The bip zone must reset at each `plate_appearance_start`, or a later out could pick up an old zone. `ability_triggered` lives inside `events.Custom`: switch on `events.Custom` and check `Subtype`.

## Acceptance criteria

- [x] Hand-scored fixtures (`internal/stats/fixtures_test.go`) produce, exactly: pitches seen and fouls for a 7-pitch plate appearance with three fouls; a bunt single and a sacrifice bunt as 2 bunts; a fly out and a sac fly in `warning_track` as 2 warning-track flyouts, while a `warning_track` double and a dropped fly (error) count 0; two home runs of 402 and 371 ft as `hrLongFt` 402; three `ability_triggered` events for one player as 3 and one for an unknown player skipped; a wild pitch charged to the pitcher; a 6-4-3 and a triple play as 2 `dpTurned`; a team down 0-4 that wins 5-4 with `maxDeficit` 4; a walk-off single giving the away team `walkOffLoss`.
- [x] Over 1,000 simulated games (`TestInvariantsOverSimulatedGames`): each side's summed `PitchesSeen` equals the opposing pitcher's `Pitches`; summed `Fouls` equals the count of foul `pitch` events; `WTFlyouts ≤ AB + SF`; `DPTurned` equals the number of `out` events with `outsOnPlay ≥ 2`; `MaxDeficit` is 0 for a team that never trailed; exactly one team has `WalkOffLoss` in a walk-off game and none otherwise.
- [x] After a mini-season, the incrementally maintained `season_batting`, `season_pitching` and `standings` (streak columns included) equal a full rebuild (`TestSeasonTotalsMatchARebuild`, `TestStandingsOfAMiniSeason` extended).
- [x] `v_season_team` equals a brute-force count from `games` and the event logs for one-run wins, one-run games, extra-inning games, walk-off losses and the worst loss margin.
- [x] `StoredBoxScore` of a final game equals `FromEvents` on its log, new fields included.
- [x] On a database migrated from before this story, `recompute-stats --all` fills every new column and `team_lines`, and a second run reports 0 changed.
- [x] `GET /games/{id}/boxscore` and every league response are byte-identical to before (no new keys).

## Test plan

- `go test ./internal/stats -count=1` (fixtures and invariants); `go test ./internal/store -count=1` (totals, standings, atomicity, `StoredBoxScore`); `go test ./cmd/recompute-stats -count=1` (extend `TestRecomputeRestoresCorruptedLines` to zero the new columns and delete `team_lines`, then recompute).
- `make sqlc && make sqlc-check`; `gofmt -l cmd internal`; `go vet ./...`; `go build ./...`; `go test ./... -count=1`; `go test -race -short -count=1 ./...`; `make lint`.
- `go test ./internal/engine/... -run 'Determinism|Golden|Invariants' -count=1` and a `make calibrate-smoke` comparison with `main` (must be identical: nothing about play changes).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
