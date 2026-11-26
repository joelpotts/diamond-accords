# E13.1 — Calibration harness & report

| Field | Value |
|---|---|
| **Epic** | E13 — Calibration & Balancing |
| **Milestone** | M4 (**recommended: pull into M1**) |
| **Points** | 3 |
| **Depends on** | E2.8, E2.10, E2.9, E1.3, E1.4, E3.3 |
| **Blocks** | E13.2, E13.3, E13.4 |
| **Plan refs** | §6.3, §10.3, §16 (`cmd/simcli`), §17, §18 (CI), §19.2 (E2.3, E2.4, E13), D1 |
| **Area** | engine / backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** Calibration numbers shift with daily form and Rattled's calm bonus (E24.2, E24.3); E24.1 leaves the all-average league unchanged.

## User story

As an engine developer, I want `simcli calibrate --games 20000` to simulate an average-rated league and report league-wide rates against MLB-like targets, as a table and as JSON, so that I can tell objectively whether the probability model produces realistic baseball.

## Context

**Revised 2026-11-12 (implemented):** how the code differs from the text below.
- **No `--narrate` flag:** calibrate never narrates (it has nothing to show the lines on), so there's nothing to turn off.
- **Exit codes:** as specified (1 for a tolerance failure with `--fail-on-tolerance`, 2 for an engine error or a panic in a game), via a new `exitCodeError` in simcli. The other simcli commands keep their codes (1 runtime, 2 usage). A usage error in calibrate is also 2, so CI should treat only 1 as "out of tolerance".
- **Targets file:** `config/calibration.yaml` maps each metric name (`ba`, `k_pct`, `runs_per_team_game`, ...) to `{target, tolerance, warn}` or `{range: [lo, hi], tolerance}` (a range warns outside itself), and the extremes to one-sided `{min|max, warn_min|warn_max}`. Every metric must be present, and unknown names or fields are errors. `--targets` defaults to `config/calibration.yaml`; there's no environment variable for it.
- **Types:** `Target` holds `Lo`/`Hi` (the target or range), `Tol`, the fail band `Min`/`Max` (infinite for one-sided extremes) and `WarnMin`/`WarnMax`. `Compare(m Metrics, t Targets) Report`, where `Targets` has the metrics and the extremes. `Metrics` is a map by metric name. `Accumulator.Observe` takes `events.Event`.
- **JSON:** as documented, plus `league` and `extremesGames`. A range target has `targetMin`/`targetMax` instead of `target`; an extreme has only its finite bounds. Values are rounded to 6 decimals. `workers` isn't in it, so the file is the same for any `--workers` (apart from `elapsedMs`).
- **Counting:** a reached-on-error is a PA and an AB (the box score does the same), and every `error` event counts toward errors/game; with the MVP table an error is always the PA's outcome. SB, CS, pickoffs and WP+PB are counted by event type and stay 0 until E2b.5. There's no bunt-attempt counter: no event says a bunt was tried until E2b.6 (sacrifice bunts count as SH).
- **Extremes:** one batch of `max(2000, games/10)` games: each away lineup's first non-pitcher has Contact 90 and each home lineup's first non-pitcher Contact 30, measured separately (`Accumulator.Batter`).
- **League:** 8 teams from league seed 1, matchups cycled as in `simcli games`, no abilities. `--league generated` uses a normal random league.
- **Cross-check:** `stats.FromEvents` (E6.3) already existed, so the test is in: PA, AB, H, 2B, 3B, HR, BB, SO, HBP, SF, SH, R and errors match the box scores over 50 games.
- **First results** (20k games, seed 1): everything passes except pitches/PA, 3.71 against 3.90 ± 0.15 (FAIL). SLG (.414) and pitches/game (289) warn. Fixing those is E13.2. 20k games take about 8 s on an M1 with 8 workers.

**Why early.** E2.3 (Pitch resolution) has the AC "calibration of K%, BB% within ±2 pts". E2.4 (Simplified BIP) has "BA/SLG within tolerance". Neither can be measured without this harness, so the README recommends **pulling E13.1 into M1**. The harness can be built against a partially working engine (it only needs `engine.New`/`Next` and plate-appearance outcome events) and becomes useful once E2.3 and E2.4 land.

**D1:** the engine runs as fast as the CPU allows, at thousands of games per minute. The harness uses **headless mode** (§10.3: unpaced, not persisted, the same mode `simcli` uses), with no DB, no hub and no pacing. Narration should be disabled for speed (`--narrate=false` by default).

**§17 Calibration:** "`simcli calibrate --games 20000` with an average-rated league; report vs targets; CI fails if outside tolerance."

**Calibration targets (§17, MLB-like defaults, tunable):**

| Metric | Target |
|---|---|
| BA | ≈ .245 |
| OBP | ≈ .315 |
| SLG | ≈ .405 |
| K% | ≈ 22% |
| BB% | ≈ 8.5% |
| HR/PA | ≈ 3% |
| BABIP | ≈ .290 |
| Runs/team/game | 4.4–4.7 |
| Pitches/PA | ≈ 3.9 |
| Errors/game | ≈ 0.55 |
| Game length | ≈ 290–300 pitches |
| Rating extremes | a 90-Contact hitter ≈ .300+, a 30-Contact hitter ≈ .200 |

**Constants (§6.3).** All tunable constants (base rates, k factors, SDs) live in `config/sim.yaml` and are part of the **engine version hash** (E2.10). The report must print the engine version and the sim config hash so results can be compared across tuning runs.

**CI (§18):** a calibration smoke run of **2k games** is part of the pipeline. The gate itself is E13.3. This story supplies the JSON and the exit code it needs.

## Scope

- [x] `simcli calibrate` subcommand with these flags:
  - `--games N` (default 20000)
  - `--seed S` (base seed; game i uses `hash(S, i)`)
  - `--workers W` (default GOMAXPROCS)
  - `--league avg|generated` (default `avg`)
  - `--targets config/calibration.yaml`
  - `--sim-config config/sim.yaml`
  - `--json out.json`
  - `--extremes` (default on)
  - `--fail-on-tolerance`
  - `--narrate=false`
- [x] **Average-rated league fixture:** two or more teams whose players all have hidden attributes of 50, with sensible positional fielding and pitch repertoires of grade 50. Build it with `gen.GenerateLeague` using `Mode: gen.ModeAllAverage` and `NeutralParks: true`, so there is no variance (E1.3/E1.4; generation has no archetypes). A `generated` option uses a normal generated league as a secondary check.
- [x] **Extremes test:** in a separate batch, insert one test batter with `Contact=90` (all else 50) into one lineup slot, and another with `Contact=30`. Measure each one's BA over the batch. Default games for extremes: `max(2000, games/10)`.
- [x] **`internal/calibration` package:**
  - an `Accumulator` that consumes engine events and counts PA, AB, H, 1B/2B/3B/HR, BB, HBP, SO, SF, SH, R, errors, pitches, games, plus the chaos counters SB, CS, pickoffs, WP+PB and bunt attempts (E2b.5, E2b.6);
  - `Metrics()` with the formulas below;
  - `Compare(metrics, targets) Report`.

  The package depends only on engine event types and does not wait for E6.3 `stats.FromEvents`. Add a cross-check test against `stats.FromEvents` once E6.3 exists.
- [x] **Formulas:**
  - BA = H/AB
  - OBP = (H+BB+HBP)/(AB+BB+HBP+SF)
  - SLG = TB/AB
  - K% = SO/PA
  - BB% = BB/PA (there are no intentional walks, README assumption 4)
  - HR/PA
  - BABIP = (H−HR)/(AB−SO−HR+SF)
  - runs/team/game = R/(2·games)
  - pitches/PA
  - errors/game (both teams)
  - pitches/game (both teams)
- [x] **Parallel, deterministic aggregation:** each worker has its own accumulator, and the results are merged by summing integer counts. The results do not depend on `--workers`.
- [x] **Targets file** `config/calibration.yaml` with a target, a fail tolerance and an optional warn tolerance per metric. It is **not** part of the engine version hash, because targets are not engine constants. Proposed defaults:

  | Metric | Target | Fail tolerance | Warn tolerance |
  |---|---|---|---|
  | BA | .245 | ±.010 | ±.005 |
  | OBP | .315 | ±.010 | ±.005 |
  | SLG | .405 | ±.015 | ±.008 |
  | K% | 22.0% | ±2.0 pts (matches E2.3 AC) | ±1.0 pt |
  | BB% | 8.5% | ±2.0 pts (matches E2.3 AC) | ±0.75 pt |
  | HR/PA | 3.0% | ±0.5 pt | ±0.25 pt |
  | BABIP | .290 | ±.010 | ±.005 |
  | Runs/team/game | 4.4–4.7 | range ±0.2 | the range itself |
  | Pitches/PA | 3.90 | ±0.15 | ±0.08 |
  | Errors/game | 0.55 | ±0.15 | ±0.08 |
  | Pitches/game | 290–300 | range ±15 | the range itself |
  | 90-Contact BA | ≥ .300 | fail if < .290 | warn if < .300 |
  | 30-Contact BA | ≤ .200 | fail if > .210 | warn if > .200 |

  Statistical sanity: 20k games is about 1.5M PA, so the standard error of BA is about .0004 and noise is negligible against these tolerances. At 2k games (CI), the standard error is about .0013, which is still well inside them.
- [x] **Text report** (stdout): a header line (engine version, sim config hash, games, seed, workers, elapsed, games/min), then a table:
  ```
  metric          value    target        tol      status
  BA              .247     .245          ±.010    PASS
  K%              23.6%    22.0%         ±2.0     WARN
  runs/team/game  4.81     4.40–4.70     ±0.20    PASS
  ...
  extremes: Contact90 BA .304 (PASS)  Contact30 BA .197 (PASS)
  RESULT: PASS (1 warning)
  ```
- [x] **JSON report** (`--json`) for CI:
  ```json
  { "engineVersion": "...", "simConfigHash": "...", "games": 20000, "seed": 1, "elapsedMs": 0,
    "metrics": [ { "name": "ba", "value": 0.247, "target": 0.245, "min": 0.235, "max": 0.255,
                   "warnMin": 0.240, "warnMax": 0.250, "status": "pass" } ],
    "extremes": [ { "name": "contact90_ba", "value": 0.304, "status": "pass" } ],
    "counts": { "pa": 0, "ab": 0, "h": 0 },
    "pass": true }
  ```
- [x] **Exit codes:** 0 = pass, or tolerance failures without `--fail-on-tolerance`; 1 = tolerance failure with `--fail-on-tolerance`; 2 = runtime error, such as an engine error, an invariant violation or a panic in a game. Report the failing seed for reproduction.
- [x] `make calibrate` target (20k games) and `make calibrate-smoke` (2k games).

## Out of scope

- Changing engine constants to hit targets: E13.2.
- The CI workflow wiring and required check: E13.3.
- Ability impact analysis: E13.4.
- Persisted (fast-mode) calibration runs. Headless only.

## Technical notes

- **Packages / files:** `internal/calibration/` (`accumulator.go`, `metrics.go`, `targets.go`, `report.go`), `cmd/simcli/calibrate.go`, `config/calibration.yaml`, `internal/calibration/testdata/`.
- **Interfaces / types:**
  ```go
  type Accumulator struct { /* integer counters */ }
  func (a *Accumulator) Observe(ev engine.Event)
  func (a *Accumulator) Merge(b *Accumulator)
  func (a *Accumulator) Metrics() Metrics
  type Target struct { Name string; Value, Min, Max float64; WarnMin, WarnMax *float64 }
  func Compare(m Metrics, t []Target) Report // Report{Rows, Extremes, Pass bool}
  ```
- **Config:** `--sim-config` lets you point at an alternative `sim.yaml` for quick experiments. E13.2 adds `--set key=value` overrides.
- **Gotchas:**
  - Game i's seed must be independent of worker scheduling. Derive it from `(baseSeed, i)` and never from a shared RNG.
  - Only metric ratios are floats. Keep counts as `int64` so merging is exact and output is identical across `--workers`.
  - Exclude `elapsedMs` from any determinism comparison.
  - Performance budget: 20k games in under 5 minutes on an 8-core dev machine, and 2k games in under 60 s on a CI runner. If it is slower, profile (`--cpuprofile`).

## Acceptance criteria

- [x] `simcli calibrate --games 20000` runs to completion and prints the table with every §17 metric plus both extremes, the engine version and the sim config hash.
- [x] `--json out.json` writes the documented schema. Every metric has a `status` of `pass`, `warn` or `fail`, and the top level has `pass`.
- [x] Determinism: the same `--games` and `--seed` give an identical JSON (excluding `elapsedMs`) with `--workers 1` and `--workers 8`.
- [x] With `--fail-on-tolerance`, any `fail` metric gives exit code 1. An engine error or panic gives exit 2 with the offending game seed printed.
- [x] Unit tests check the `Accumulator` formulas against a hand-built event sequence: a known handful of PAs (single, HR, K, BB, HBP, sac fly, error) giving exact BA, OBP, SLG, BABIP, K% and BB%.
- [x] `Compare` handles point targets and range targets (runs/game, pitches/game), and the warn and fail bands, including boundary values.
- [x] 2k games complete in under 60 s on CI hardware.

## Test plan

- Unit: accumulator formulas, merge associativity, target comparison bands, JSON schema golden file.
- Integration: a `go test` that runs `calibrate` with 200 games and asserts that the report is well-formed and deterministic across worker counts. It does not check tolerance, so it does not depend on tuning.
- Manual: `make calibrate`, and attach the output to the E2.3, E2.4 and E13.2 PRs.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
