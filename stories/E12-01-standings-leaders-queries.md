# E12.1 — Standings & leaders queries / season summary tables

| Field | Value |
|---|---|
| **Epic** | E12 — Stats & League UI |
| **Milestone** | M4 |
| **Points** | 3 |
| **Depends on** | E6.1, E6.3, E6.4, E11.1 |
| **Blocks** | E12.6 |
| **Plan refs** | §12.1, §12.3, §13.1, §13.3, §14, §15.1, §15.3 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5 (E17.2): the standings order is win percentage, then head-to-head, then a tie function; run differential is no longer a tiebreaker. `standings` gains `best_win_streak` and `worst_loss_streak` (E18.1).

## User story

As a league follower, I want fast, correct standings and stat leaderboards for the season so that the standings, leaders and Live Board side panel always reflect played games.

## Context

**Revised 2026-11-19 (implemented):** differences from the text below.

- **E12.6 came first** and already serves standings, leaders, season lines and game logs over plain SQL in `internal/store/league.go`. This story added the summary tables and moved the reads onto them rather than writing a second set of queries: `Leaders`, `PlayerSeasonLines` and `TeamSeasonLines` now read `season_batting`/`season_pitching` (through the rate views for leaders); `PlayerGameLog` still reads the per-game lines; standings still read `standings`. The leaders query stays hand-written (a whitelisted stat → fixed column), not sqlc.
- **Schema** (`migrations/00007_season_stat_totals.sql`): the two tables (PK `(season_id, player_id, team_id)`, counting stats; pitching also keeps BF and HBP, which the API shows), an index on `(season_id, team_id)` for team totals, the views `v_season_batting`/`v_season_pitching` (AVG, OBP, SLG, OPS; IP, ERA, WHIP, K/9), and a backfill of existing seasons' final games. No `(season_id, hr DESC)` indexes: leaders take under 0.5 ms without them.
- **Maintenance:** `FinishGame` adds a season game's lines with `AddSeasonBatting`/`AddSeasonPitching` (sqlc, `queries/stats.sql`) right after the standings, in the same transaction (a `totals` fault step tests the rollback). `RecomputeSeasonTotals(ctx, season)` takes no transaction argument: it runs its own write transaction. `cmd/recompute-stats` calls it with the standings rebuild.
- **sqlc and the views:** sqlc types the views' nullable REAL rate columns as non-null `float64`, so no sqlc query selects them; the rates are read by hand-written SQL with nullable scans. `ListSeasonBatting`/`ListSeasonPitching` read the tables.
- **Leader stats:** batting `avg obp slg ops hr rbi r h sb bb` plus the existing `so d2b d3b`; pitching `era whip w k9 pitches` plus the existing `l`. Pitching strikeouts keep E12.6's key **`k`**, because `so` is already the batters' strikeouts. An unknown stat returns `store.ErrUnknownStat`, which wraps `ErrBadArgument` (the API's 400).
- **Qualification** is per player: plate appearances ≥ `qualifyPAPerGame` × the player's team's games (`standings.w + l`), outs ≥ `qualifyOutsPerGame` × team games. Both are new season config keys (defaults 3.1 and 3, validated ≥ 0); the query reads them from the stored config with `json_extract`, falling back to the defaults for seasons created before. (E12.6 used the most-played team's games.)
- **Standings order:** win percentage, then run differential, then team id (E12.6 broke ties by wins); games behind is computed in Go (`dto.NewStandings`), as E12.6 did.
- **Tests:** `internal/store/season_totals_test.go`: a hand-built mini season (4 teams, 2 divisions, 6 games with known scores) for W/L/PCT/GB/streak/last10 and order; hand-written lines for AVG/OBP/SLG/OPS/ERA/WHIP/K9/IP to 3 decimals, NULL rates at 0 AB, exhibition and in-progress games excluded; leaders qualification, `hr` unqualified, unknown stat; 50 real games where the incremental totals equal a rebuild and the invariants hold (Σ W = Σ L = 50, Σ RS = Σ RA, season H = Σ lines); a failed `FinishGame` leaving the totals unchanged. `internal/api/dto/league_test.go` covers the tie-break. The invariant test uses 50 games through the store rather than a scheduler-run 6 × 20 season (E11.4's integration test already checks standings over a full one).
- **Benchmarks** (`BenchmarkSeasonReads`, M1, generated seasons with synthetic lines): 20 × 114 leaders 0.13–0.34 ms, standings 0.11 ms, full rebuild 40 ms; 30 × 162 leaders 0.14–0.44 ms, standings 0.15 ms, rebuild 94 ms. Documented in `docs/stats.md`.

The event log is the source of truth (§12.3: "Stats are always recomputable from the event log"). At game end, [E6.4](E6-04-end-of-game-transaction.md) writes per-game stat lines (computed by `stats.FromEvents`, [E6.3](E6-03-box-score-from-events.md)) and standings deltas in one transaction. This story adds the **season aggregates and read queries** on top.

**Revised 2026-11-06:** storage moved from PostgreSQL to SQLite (README working assumption 10), which has no materialized views. The plan's `mv_season_batting`/`mv_season_pitching` become **summary tables** (`season_batting`, `season_pitching`) that are updated inside the end-of-game transaction ([E6.4](E6-04-end-of-game-transaction.md)), the same way standings already are. Rate stats (AVG, OBP, SLG, OPS, ERA, WHIP, K/9) are computed at read time, in plain views over the summary tables or in the queries. The periodic refresher, its ticker and `STATS_REFRESH_INTERVAL` are gone, and leaders are always current. A `RecomputeSeasonTotals` function rebuilds the tables from the stat lines, replacing "refresh materialized view". Tests use `storetest.New(t)` (a temp-file DB) instead of testcontainers.

**Schema (§12.1):**

```sql
games(id PK, season_id FK, game_day, away_team_id, home_team_id, scheduled_at /*RFC3339 TEXT*/,
      status 'scheduled'|'in_progress'|'final'|'failed', ..., away_score, home_score, innings, ...)
batting_lines(game_id, player_id, team_id, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf, …)
pitching_lines(game_id, player_id, team_id, outs, h, r, er, bb, so, hr, pitches, strikes, decision)
fielding_lines(game_id, player_id, position, po, a, e, dp)
standings(season_id, team_id, w, l, rs, ra, streak, last10 /*JSON TEXT*/)   -- updated per game
-- season aggregates: summary tables updated per game in the end-of-game transaction
season_batting, season_pitching
leagues(id PK, name), divisions(id PK, league_id FK, name)
teams(id PK, city, name, abbrev, colors /*JSON*/, division_id FK, park /*JSON*/)
```

Indexes named in the plan: `games(season_id, scheduled_at)`, `games(status)`.

**Season shape (§13.1):** default 20 teams in 2 leagues × 2 divisions, 114 games, so 1,140 games and one game-day per hour, Monday to Friday (revised 2026-11-19). Dev uses smaller leagues (working assumption 1: e.g. 6 teams × 20 games), so queries must not hard-code 20/114 (or the old 30/162).

**Consumers:** `/seasons/{id}/standings` and `/seasons/{id}/leaders?stat=hr` ([E12.6](E12-06-league-read-endpoints.md)), the standings/leaders views ([E12.3](E12-03-schedule-standings-leaders-views.md)), the Live Board side panel ([E12.2](E12-02-live-board-side-panel.md)), and the team and player pages ([E12.4](E12-04-team-player-pages.md)).

## Scope

- [x] Goose migration creating `season_batting` (`STRICT`), PK `(season_id, player_id, team_id)`. Counting columns only: G, PA, AB, R, H, 2B, 3B, HR, RBI, BB, SO, HBP, SB, CS, SF (all `INTEGER NOT NULL DEFAULT 0`).
- [x] Goose migration creating `season_pitching` (`STRICT`), PK `(season_id, player_id, team_id)`. Counting columns: G, outs, H, R, ER, BB, SO, HR, W, L (from `decision`), pitches.
- [x] Plain views `v_season_batting` and `v_season_pitching` over the tables that add the rate stats: AVG, OBP, SLG, OPS (`NULLIF` guards against divide-by-zero), IP (display), ERA = `9.0*er/(outs/3.0)`, WHIP = `(bb+h)/(outs/3.0)`, K/9. Multiply by `1.0` or use `CAST(... AS REAL)` so integer division never truncates.
- [x] `store.ApplySeasonTotals(ctx, tx, seasonID, lines)`: upserts (`INSERT ... ON CONFLICT (season_id, player_id, team_id) DO UPDATE SET pa = pa + excluded.pa, ...`) the game's batting and pitching lines into the summary tables. Add it as a step of `store.FinishGame` (E6.4), after the stat lines and only when `season_id IS NOT NULL`, so it commits or rolls back with them.
- [x] `store.RecomputeSeasonTotals(ctx, tx, seasonID)`: deletes the season's rows and rebuilds them with `INSERT ... SELECT ... GROUP BY` from `batting_lines`/`pitching_lines` joined to `games` where `status = 'final'` (exhibitions excluded). Used by `cmd/recompute-stats` and after a restore.
- [x] Indexes: `(season_id, hr DESC)`-style indexes only if `EXPLAIN QUERY PLAN` shows a need.
- [x] Team season totals as a plain query: games, RS/RA from `standings`, and team AVG and ERA from the summary tables.
- [x] sqlc queries in `queries/stats.sql`:
  - `GetStandings(season_id)`: teams with league and division names, W, L, PCT, GB within division, RS, RA, DIFF, streak, last10, ordered league → division → PCT desc → tiebreak (run differential, then team id for determinism).
  - `GetLeaders(season_id, stat, limit, min_qualifier)`: one query per stat or a whitelisted dynamic ORDER BY, never string-interpolated SQL. Batting stats: `avg, obp, slg, ops, hr, rbi, r, h, sb, bb`. Pitching stats: `era, whip, so, w, k9, pitches` (no saves). Rate stats are restricted to qualified players.
  - `GetPlayerSeasonBatting/Pitching(season_id, player_id)`, `GetTeamSeasonStats(season_id, team_id)`.
  - `GetPlayerGameLog(player_id, season_id, limit, offset)`: per-game lines joined with games (date, opponent, home/away, result).
- [x] Qualification: batting rate stats need `PA >= 3.1 × team games played`, and pitching rate stats need `outs >= 3 × 1.0 × team games played` (configurable in season config, §13.1 values). Team games played comes from `standings.w + standings.l`.
- [x] Standings are read directly from `standings` (updated per game by E6.4). Leaders are read from the summary tables, so both are current as soon as a game's transaction commits.

## Out of scope

- Writing stat lines and standings at game end: [E6.4](E6-04-end-of-game-transaction.md).
- HTTP endpoints and DTOs: [E12.6](E12-06-league-read-endpoints.md).
- Full-season recompute command (`cmd/recompute-stats`, §12.3). It is not in the backlog, so file it as a follow-up if needed.
- Postseason (§13.4, stretch).

## Technical notes

- **Packages / files:** `migrations/NNNN_season_stat_totals.sql`, `queries/stats.sql`, generated `internal/store/stats.sql.go`, `internal/store/season_totals.go`, `internal/league/standings.go` (GB and order helpers if done in Go).
- **GB:** `((leaderW - W) + (L - leaderL)) / 2.0` within the division. The leader shows "–". Compute it in SQL with window functions (`FIRST_VALUE` over division ordered by PCT; SQLite supports them) or in Go after the query. Either is fine, but test it.
- **Determinism of ordering:** every ORDER BY ends with a unique key (player_id/team_id) so API output is stable.
- **Leaders query safety:** map `stat` to a fixed column via a Go switch (unknown stat returns `ErrUnknownStat`, which E12.6 maps to 400).
- **Performance:** ~1,140 games × ~25 batting lines ≈ 60k line rows per season, but the summary tables hold only ~300 rows per season, so the per-game upsert is trivial and a full recompute is sub-second. Target `GetLeaders` < 20 ms and `GetStandings` < 10 ms on a full season.
- **Gotchas:** only `final` games count; `failed` games (E6.4 `MarkFailed`) never write lines or standings. `decision` values must match E6.3's enum (W/L; there are no saves or holds). The summary-table upsert must happen in the same transaction as the stat lines, or totals can drift from the lines; the invariant test catches drift. A game that is finalised twice must not be counted twice (E6.4's `ErrAlreadyFinal` guard prevents this).

## Acceptance criteria

- [x] On a temp-file DB (`storetest.New(t)`) seeded with a hand-built mini season (4 teams, 2 divisions, 6 games, known lines), `GetStandings` returns the expected W/L/PCT/GB/streak/last10, ordered correctly.
- [x] `v_season_batting` AVG/OBP/SLG/OPS and `v_season_pitching` ERA/WHIP equal hand-computed values to 3 decimals. A player with 0 AB or 0 outs yields NULL rates, not an error.
- [x] `GetLeaders(season, 'avg', 10)` excludes unqualified players. `GetLeaders(season, 'hr', 10)` does not apply qualification. An unknown stat returns `ErrUnknownStat`.
- [x] Exhibition games (no `season_id`) and non-final games never appear in season aggregates.
- [x] Invariant test over a fast-mode simulated season (e.g. 6 teams × 20 games via E11 + E3.3): Σ W = Σ L = final games, Σ RS = Σ RA, and season H per player = Σ batting_lines.h.
- [x] After each `FinishGame` for a season game, `season_batting`/`season_pitching` reflect that game immediately. `RecomputeSeasonTotals` over the season produces exactly the incrementally maintained rows (test with 50 games). An injected failure in `FinishGame` leaves the summary tables unchanged.
- [x] Query timings meet the targets above on a generated full season (benchmark recorded in the PR).

## Test plan

- Integration tests (`storetest.New(t)`, plain `go test`) for each sqlc query with fixed fixtures.
- Property/invariant test over a simulated small season (fast mode).
- Go benchmark for `GetLeaders`/`GetStandings` against a generated 1,140-game dataset (and a 2,430-game one for headroom) (optional in CI, required once locally).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
