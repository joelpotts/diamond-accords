# E6.3 — Box score & stat lines from events

| Field | Value |
|---|---|
| **Epic** | E6 — Persistence |
| **Milestone** | M2 |
| **Points** | 5 |
| **Depends on** | E2.5, E2.2, E2.4, E6.1 (for `cmd/recompute-stats` only) |
| **Blocks** | E6.4, E6.7, E7.6, E12.1, E13.4 |
| **Plan refs** | §5.4, §7.1, §7.2, §12.1, §12.3, §16, §17, D3 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5 (E18.1): the box score gains new counters (pitches seen, fouls, bunts, warning-track flyouts, longest home run, ability triggers, wild pitches) and team facts.

## User story

As a fan and analyst, I want box scores and per-player batting, pitching and fielding lines computed purely from a game's event log, so that stats are always correct and can be recomputed at any time from the source of truth.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/stats` (rules in `docs/stats.md`):
- **Fixtures:** two hand-scored games built in Go (`internal/stats/fixtures_test.go`, a small event builder plus hand-worked expected box scores), not three JSONL files in `testdata/`. Fixture 1 covers a strikeout, reaching on an error, an unearned run on a sacrifice fly, a walk, a 6-3 ground out stranding two, a solo homer, a 6-4-3 double play and a walk-off single; fixture 2 a walk-off ground out. There is **no sacrifice-bunt or stolen-base fixture**: the engine doesn't emit bunts or steals yet (E2b.5/E2b.6), so `SH`, `SB` and `CS` are always 0. Extra-inning walk-offs are covered by the 1,000-game invariant test.
- **Earned runs** come from `run_scored.earned`, which the engine sets; `stats` doesn't re-derive them with the inning-reconstruction rule.
- **Pitching outs are credited from the plays** (strikeouts, `out.outsOnPlay`, sacrifice outs), not from state deltas: on a walk-off the engine ends the play when the winning run scores, so the state can miss the batter's out that the payload (and a scorer) counts.
- **Fielding fallbacks:** a sacrifice fly's putouts go to the `ball_in_play` fielder; outs beyond the fielder chain's length go to its last fielder.
- **Batter LOB:** runners on base when a batter who made an out finishes his plate appearance. Team LOB is `inning_end.leftOnBase`.
- **API extras:** `BoxScore.Final` (false for a log without `game_end`, which `FromEvents` scores as far as it goes), JSON tags on every type, `stats.ErrMalformed`, `stats.Away`/`stats.Home`.
- **`cmd/recompute-stats`** uses `store.ReplaceLines(ctx, id, dryRun)` (rewrites a game's lines and, if they differ, its scores and `final_state`) and `store.RecomputeStandings`. It was built after E6.4, since it needs E6.4's tables.
- A `stats-purity` depguard rule in `.golangci.yml` enforces the import limits.
- **simcli still uses its own `box.go`;** switching it to `stats.FromEvents` is left for later.

The event log is the source of truth (D3, §12.3): "Stats are always recomputable from the event log (`cmd/recompute-stats`)". The plan asks for a **pure function** `stats.FromEvents` (§19.2 E6.3) in `internal/stats` (§16: "box score + stat lines from events"). Its output feeds the end-of-game transaction ([E6.4](E6-04-end-of-game-transaction.md)), the box score endpoint ([E6.7](E6-07-game-read-endpoints.md)) and season aggregates ([E12.1](E12-01-standings-leaders-queries.md)).

Derived tables (§12.1, created in E6.4):

```sql
batting_lines(game_id, player_id, team_id, pa, ab, r, h, d2b, d3b, hr, rbi, bb, so, hbp, sb, cs, sf, …)
pitching_lines(game_id, player_id, team_id, outs, h, r, er, bb, so, hr, pitches, strikes, decision)
fielding_lines(game_id, player_id, position, po, a, e, dp)
```

Relevant event types (§7.2): `lineups_announced`, `plate_appearance_start`, `pitch`, `strikeout`, `walk`, `hit` (single/double/triple), `home_run`, `out` (ground/fly/line/pop/force/tag/DP), `sacrifice`, `error`, `runner_advance`, `run_scored`, `stolen_base`, `caught_stealing`, `wild_pitch`, `passed_ball`, `inning_end`, `game_end`. Bunt events carry `bunt: true` and `sacrifice.kind` (E2b.6).

**One pitcher per team, no substitutions (revised 2026-11-05, README assumption 4).** Each team's 9 players bat in a fixed order all game and its one pitcher (`Team.Pitcher()`) pitches every inning. So each team has exactly 9 batting lines and exactly **one** pitching line, every run a team allows is charged to its pitcher, and decisions are only **W and L**: no saves, holds or blown saves. There are no `pitching_change`, `pinch_hitter` or `defensive_change` events.

## Scope

- [x] `internal/stats` package (pure: no I/O, no clock):
  ```go
  func FromEvents(evts []events.Envelope) (BoxScore, error)
  type BoxScore struct {
      GameID    string
      LineScore [2][]int           // runs per inning, away/home
      Totals    [2]TeamTotals      // R, H, E, LOB
      Batting   [2][]BattingLine   // 9 per team, in lineup order
      Pitching  [2]PitchingLine    // exactly one per team
      Fielding  [2][]FieldingLine
      Decisions Decisions          // W and L player IDs; set for every final game
      Innings   int
  }
  ```
- [x] `BattingLine`: `PlayerID, TeamID, BattingOrder, Position, PA, AB, R, H, D2B, D3B, HR, RBI, BB, SO, HBP, SB, CS, SF, SH, LOB`.
- [x] `PitchingLine`: `PlayerID, TeamID, Outs, BF, H, R, ER, BB, SO, HBP, HR, Pitches, Strikes, Decision` (`W`, `L` or empty). `Pitches` and `Strikes` are display stats only.
- [x] `FieldingLine`: `PlayerID, TeamID, Position, PO, A, E, DP`.
- [x] Scoring rules (document each in `docs/stats.md`):
  - AB = PA − BB − HBP − SF − SH − catcher interference. RBI is not credited on a GIDP or on a run scoring on an error.
  - Runs are charged to the defending team's pitcher (the `run_scored` payload's responsible pitcher, which is always that player).
  - ER (v1 simplified rule, documented): a run is unearned if the runner reached on an error/passed ball, or scored only because of an error. Also apply the inning reconstruction rule: runs scoring after the point the inning would have had 3 outs without errors are unearned.
  - Decisions: W goes to the winning team's pitcher and L to the losing team's pitcher. There are no saves, holds or blown saves.
  - Fielding: strikeout PO goes to the catcher. Outs credit PO/A from the `out` payload's fielder chain. DP is credited to every fielder involved. `error` events credit E.
  - LOB per team = runners on base at each `inning_end`.
- [x] Return a typed error for malformed logs (missing `game_start`/lineups, seq gaps). Do not panic.
- [x] `cmd/recompute-stats` (add to §16 layout):
  - Flags `--game <id>` | `--season <id>` | `--all`, `--dry-run`, `--concurrency N`.
  - For each `final` game: `ListAllEvents` -> `FromEvents` -> in one transaction delete and re-insert that game's `batting_lines`/`pitching_lines`/`fielding_lines`, and update `games.away_score/home_score/innings` if they differ.
  - Then recompute `standings` for affected seasons from `games` (via the E6.4 standings function).
  - `--dry-run` prints a diff summary (games changed, fields changed) and writes nothing.
- [x] Line-score helper `stats.LineScore(evts)` (cheap, used by E6.7 for in-progress games).

## Out of scope

- Writing lines at game end and the stat-line/standings migrations ([E6.4](E6-04-end-of-game-transaction.md)).
- Season aggregates and leaders ([E12.1](E12-01-standings-leaders-queries.md)).
- Rendering box scores in the UI ([E7.6](E7-06-line-score-box-score.md)).
- Advanced stats (WAR, wOBA, win probability). Win-probability impact is in [E13.4](E13-04-ability-balance-report.md).

## Technical notes

- **Packages / files:** `internal/stats/boxscore.go`, `internal/stats/rules.go`, `internal/stats/testdata/`, `cmd/recompute-stats/main.go`, `docs/stats.md`.
- **Dependencies:** `internal/stats` imports only `internal/engine/events` (types) and the stdlib. It must not import `store`. The command wires `store` + `stats`.
- **Payload needs (coordinate with [E2.5](E2-05-event-emission-and-envelope.md)/[E2.4](E2-04-simplified-ball-in-play.md)):** `out` events must name the putout fielder and assisting fielders. `run_scored` must name the runner, the responsible pitcher, whether it is earned-eligible (reached on error), and the RBI batter (or none). `hit` needs the batter and hit kind. If a field is missing, raise it on those stories rather than inferring it.
- **M1 note:** [E2.8](E2-08-simcli.md) (simcli, M1) prints a box score. Either pull the pure `FromEvents` part of this story into M1, or let simcli use a minimal R/H/E + batting summary and switch to `stats.FromEvents` once it lands.
- **Gotcha:** walk-off innings are partial (outs < 3). Do not assume `outs % 3 == 0` per inning. Total team outs pitched = 27 ± the walk-off/home-not-batting cases.

## Acceptance criteria

- [x] **Matches hand-scored sample games:** at least 3 fixtures in `internal/stats/testdata/` (event JSONL + hand-scored expected box score JSON): (a) a routine 9-inning game, (b) a game with errors, unearned runs, a sacrifice bunt and a stolen base, (c) an extra-inning walk-off. `FromEvents` output equals expected exactly.
- [x] Invariants over 1,000 random simulated games (seeds via the E2.9 harness):
  - Team R = Σ batting R = Σ line score = final score.
  - Team H = Σ batting H = Σ opposing pitching H.
  - PA = AB + BB + HBP + SF + SH (+ CI).
  - Σ pitching R across a team = opponent runs. Σ ER ≤ Σ R.
  - Σ pitching outs = total defensive outs. Σ fielding PO = total outs.
  - Exactly one pitching line per team, belonging to that team's `Team.Pitcher()`. Exactly one W and one L per final game, on the two pitchers. Each team has exactly 9 batting lines.
- [x] `FromEvents` is deterministic and pure (same input gives identical output). No forbidden imports (`depguard`).
- [x] `recompute-stats --game X` on a game whose lines were deliberately corrupted restores them. `--dry-run` reports the diff and changes nothing. Running twice is idempotent.
- [x] Malformed log (missing lineups) returns an error, not a panic.

## Test plan

- Golden tests with hand-scored fixtures (`go test ./internal/stats -update` for non-hand-scored goldens only; hand-scored files are never auto-updated).
- Property tests over random seeds using the E2.9 harness.
- Integration test for `cmd/recompute-stats` with a temp-file DB (`storetest.New(t)`, E0.5).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
