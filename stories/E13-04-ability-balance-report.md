# E13.4 — Ability balance report

| Field | Value |
|---|---|
| **Epic** | E13 — Calibration & Balancing |
| **Milestone** | M4 |
| **Points** | 3 |
| **Depends on** | E13.1, E9.3, E9.4, E9.6, E6.1, E6.3, E8.2, E13.2 |
| **Blocks** | — |
| **Plan refs** | §7.1 (`source`), §7.2 (`custom` / `ability_triggered`), §8.3, §8.4, §12.1, §12.3, §17, §19.2 (E13.4) |
| **Area** | engine / backend |
| **Status** | To do |

## User story

As a game designer, I want a report of how often each ability triggers and how much it changes rates and win probability so that I can spot overpowered or useless abilities and tune their YAML.

## Context

**Abilities (§8.4)** are player-bound hook and modifier bundles. They come in two styles: data-driven YAML with expr conditions, and Go code abilities registered by ID. The v1 set ([E9.3](E9-03-starter-abilities.md)) is:
- *Clutch Gene*
- *Speed Demon*
- *Human Vacuum*
- *Cannon Arm*
- *Strikeout Artist*
- *Grudge Holder* (replaced *Workhorse* on 2026-11-05)
- *Night Owl* (replaced *Rain Lover* on 2026-11-06)
- *Bases-Loaded Calm* (replaced *Rattled* on 2026-11-11: abilities are boons only for now)
- *Moonshot*

plus the first catalog batch ([E9.6](E9-06-catalog-abilities-batch-1.md), 12 abilities). Flavor events ([E10.6](E10-06-starter-flavor-events.md)) can be reported the same way. They hit both teams, so the check is that win% doesn't move and runs per game move as expected.

**Event attribution:**
- Every event envelope has a `source` of `engine`, `hook:<id>` or `ability:<id>`, which "lets analysis isolate custom events" (§7.1).
- When an ability procs it emits a `custom` event with subtype `ability_triggered` ([E9.4](E9-04-ability-triggered-events.md)). The payload includes the ability ID and the player.
- Modifiers carry `Source: "ability:<id>"` (§8.3).
- In debug mode, applied modifiers can be included in event payloads.

**Where events come from:**
- (a) **Headless runs**, which reuse the [E13.1](E13-01-calibration-harness.md) harness and its in-memory events;
- (b) **Persisted game logs** (`game_events(game_id, seq, type, source, importance, inning, half, payload, state, narration, …)`, §12.1), which may be exported to Parquet (§12.3, E6.6).

§19.2: "Ability balance report: win-probability/rate impact per ability from event logs."

## Scope

- [ ] `simcli abilities-report` with two modes:
  - **`--mode ab` (primary, rigorous): paired A/B experiment.**
    - For each ability A, build the average league (E13.1). Give A to one test player in the relevant role: batter in lineup slot 3, the team's pitcher, the right fielder for Human Vacuum or Cannon Arm, or a runner for Speed Demon.
    - Run N games (default 4000) **with** A and the **same N seeds without** A. Pairing seeds removes most of the variance.
    - Keep the event logs in memory.
  - **`--mode log`: observational, over persisted events.**
    - Read `game_events` for `--season <id>` from the SQLite DB (`DATABASE_PATH`, opened read-only), or from a Parquet export with `--parquet path`.
    - Find `ability_triggered` events and `source = 'ability:<id>'` events.
    - Compare the holder's outcomes in triggered windows with his non-triggered baseline.
- [ ] **Metrics per ability:**
  - **Proc rate:** triggers per game, and per opportunity where an opportunity is definable (for example PAs for a batter ability, or two-strike pitches for Strikeout Artist).
  - **Rate impact on the holder**, A − baseline with a 95% CI. By role:
    - batter: BA, OBP, SLG, K%, BB%, HR/PA;
    - pitcher: K%, BB%, opponent BA, runs allowed per 9; for Grudge Holder, the cursed batters' OPS after the home run vs before;
    - fielder: errors per chance, outs converted on balls in his zone, outfield assists;
    - runner: SB attempts and SB%.
  - **Team impact:** runs/game delta and win% delta of the holder's team, with a CI (A/B mode).
  - **Win probability added (WPA):** sum the win-expectancy change across events in triggered windows, averaged per trigger and per game.
- [ ] **Win expectancy table:** generated from a headless average-league run (reuse E13.1). The key is `(inning capped at 10, half, outs, base-state bitmask, run differential clamped to ±6)` and the value is the home win probability. Cache it at `config/win_expectancy.json` with the engine version it came from, and regenerate it with `simcli abilities-report --build-we`.
- [ ] **Flags:**
  - mark an ability `strong` if |win% delta| > 3 pts or a headline rate moves by more than a configured threshold (for example ±.030 BA, ±3 pts K%);
  - mark it `weak` if the proc rate is ~0 or the effect is not significant;
  - mark it `unexpected sign` if an ability shows an impact against its polarity: a boon that hurts its holder (every shipped ability is a boon), or a `negative` fixture ability that helps.

  Put the thresholds in `config/ability_balance.yaml`.
- [ ] **Output:** a text table (ability, role, procs/game, key rate delta ± CI, win% delta ± CI, WPA/game, flag) and a `--json` report with the same fields, plus engine version, seeds and N.
- [ ] Document the method and how to read the report in `docs/abilities.md` (a "Balancing" section).

## Out of scope

- Changing ability definitions. Balance changes are separate content PRs, informed by this report.
- A CI gate on ability balance. It may come later and is a report only in v1.
- A UI for the report. Admin UI integration may come later.
- Interaction effects between several abilities on one player or team. v1 tests one ability at a time.

## Technical notes

- **Packages / files:** `internal/calibration/abilities/` (`ab.go`, `logmode.go`, `winexp.go`, `report.go`), `cmd/simcli/abilities_report.go`, `config/ability_balance.yaml`, `config/win_expectancy.json`.
- **Interfaces / types:**
  ```go
  type AbilityResult struct {
      AbilityID     string
      Role          string
      ProcsPerGame  float64
      RateDeltas    map[string]Estimate // Estimate{Delta, CILow, CIHigh}
      WinPctDelta   Estimate
      WPAPerGame    float64
      Flag          string // "", "strong", "weak", "unexpected_sign"
  }
  func RunAB(ctx context.Context, abilityID string, n int, seed uint64) (AbilityResult, error)
  func FromLogs(ctx context.Context, src EventSource, seasonID string) ([]AbilityResult, error)
  ```
- **Attribution in log mode:**
  - A "triggered window" runs from an `ability_triggered` event until its modifier's duration expires. That is the end of the PA for `ThisPA`, the end of the half-inning for `ThisInning`, and so on.
  - Use the `duration` field in the `ability_triggered` payload (coordinate with E9.4). Fall back to the end of the PA if it is absent.
- **Gotchas:**
  - In A/B mode the paired runs must share seeds. RNG stream isolation (D5, `hook:<id>` streams) means adding the ability changes only its own rolls plus legitimate downstream effects.
  - Log-mode results are observational and confounded (for example, Clutch Gene triggers only in late, high-leverage spots). Label them as such in the output.
  - Large season reads should stream rows (`database/sql` `Rows` iteration, or Parquet row groups). Do not load 1.5M events into memory.

## Acceptance criteria

- [ ] `simcli abilities-report --mode ab --games 4000` reports all 9 starter abilities and the E9.6 batch with proc rate, role-relevant rate deltas with 95% CIs, win% delta with CI, WPA/game and a flag.
- [ ] Sanity checks pass:
  - Strikeout Artist shows a positive K% delta for its holder;
  - a `negative` fixture ability shows a negative impact, or is flagged `unexpected_sign`, and no shipped boon is flagged `unexpected_sign`;
  - Grudge Holder shows a lower OPS for cursed batters in their PAs after the curse than in the same batters' PAs before it;
  - a no-op test ability (always procs, no effect) shows deltas whose CI includes 0 and WPA ≈ 0.
- [ ] A/B results are deterministic: the same seed and N give an identical JSON.
- [ ] `--mode log --season <id>` against a fast-mode dev season (E11.4) lists every ability that triggered, with trigger counts matching `SELECT count(*) FROM game_events WHERE type='custom' AND json_extract(payload, '$.subtype')='ability_triggered' GROUP BY json_extract(payload, '$.abilityId')`.
- [ ] Log mode also accepts a Parquet export (E6.6) and produces the same counts as the DB source for the same season.
- [ ] The win expectancy table is built from at least 20k games, is monotonic in obvious ways (home lead of +3 in the bottom of the 9th, 2 outs ⇒ WE > 0.95; tie at game start ≈ home-field baseline), and is stamped with its engine version.
- [ ] The JSON report includes engine version, N, seed and flag thresholds.

## Test plan

- Unit: window attribution from a hand-built event sequence, CI computation, flag rules, win expectancy lookup and clamping.
- Integration: an A/B run with a small N (200) for one ability, plus the no-op test ability. Log mode over a fast-mode dev season in a temp-file DB (`storetest.New(t)`).
- Manual: run the full report after E9.3 and attach the output to the E9.3 or balancing PR.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
