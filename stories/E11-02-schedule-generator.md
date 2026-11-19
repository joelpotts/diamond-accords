# E11.2 — Schedule generator

| Field | Value |
|---|---|
| **Epic** | E11 — League & Season |
| **Milestone** | M4 |
| **Points** | 8 |
| **Depends on** | E11.1, E2.1 |
| **Blocks** | E11.3, E11.7 |
| **Plan refs** | §13.1, §13.2, §17 (Unit: schedule constraints) |
| **Area** | backend |
| **Status** | Done |

## User story

As a league operator, I want a deterministic, constraint-checked season schedule (series, home and away, one game per team per game-day) so that the season is fair and fits the 7-day wall-clock window.

## Context

**Revised 2026-11-19 (fix, found by `make season`):** small and awkward leagues failed often (a sweep of 2–16 teams × 4–40 games failed 42% of them; 6 teams × 10 games never scheduled). Three fallbacks now cover them: the series-length plan prefers lengths every team can split into home and away (`planBalanced`: each length ≥ 3 used an even number of times), a series length whose weighted allocation can't be split into rounds is built round by round instead (`greedyBlocks`), and when no block order avoids a repeated pair, the fewest repeats are allowed and reported as back-to-back series. The first path is unchanged, so the default and dev schedules (and the golden file) are the same. `TestManyLeagueShapes` now schedules 1,259 leagues; only 14 with an odd number of games per team can't balance home and away (the error says to use an even number). A two-team league now schedules (with back-to-back series) instead of failing.

**Revised 2026-11-19 (implemented):** the default league is now 20 teams × 114 games (see E11.1), so the default season is 1,140 games over 114 game-days, 10 a day. No change to the generator: 38 three-game series per team balances exactly (57 home games each). Measured on the implemented generator with the new config: division rivals 12 to 15 games, same-league teams 6 to 9, interleague teams 3; longest road trip or home stand 9 days; about 2 ms. `TestDefaultSeason`, the config table (20 × 114, with 30 × 162 kept as a second row), the simcli test and `docs/league.md` use the new default; the test config helper clears `restDays`, since the generator only knows game-days. `ScheduledGame` is now `league.ScheduledGame` (an alias here), so E11.3 can store the games without an import cycle; `schedule.Games` is `Generate` shaped for `league.ScheduleWith`.

**Revised 2026-11-19 (implemented):** differences from the text below.

- **Types:** `Generate(cfg, s)` takes E11.1's `league.Structure` (no second `Structure` type) and `TeamID` is an alias for `string`. `GenerateWith(cfg, s, Options)` adds `MaxRoadTrip`, `MaxHomeStand` (both 10) and `MaxAttempts` (25). Extras: `Schedule.Hash()`, per-team lines in `Report`, `simcli schedule`, and a `schedule-purity` rule in `.golangci.yml`.
- **Method:** the season is a row of *blocks* (a perfect matching of all teams over a shared length, 3 days by default), so one game per team per game-day and consecutive series hold by construction. Each series length is allocated and split separately (`plan.go`, `allocate.go`, `decompose.go`); blocks are ordered with no pair twice in a row; hosts are chosen greedily then rebalanced by flipping chains of series. Each attempt uses `hash(seed, "schedule", attempt)` with one named stream per stage; up to 25 attempts, then an error.
- **Soft limits are best effort:** if no attempt keeps road trips and home stands within the limits, the best is returned and the report shows it. Default config: longest streak 9 days in 300 seeds. A pair's home games are balanced best effort (usually a 9-game gap), not within one; each team's total is exact.
- **Odd leagues** need `gamesPerTeam` to be a multiple of `teams - 1`, else an error. Off stretches are 2 days when the days split into 2-day blocks (5x16, 7x12, 9x16); 5x20 (25 game-days) has one 3-day off stretch per team, valid and reported in `Report.LongestOffRun`.
- **Known limit:** 30 teams x 165 games (an odd number of 3-game series per team) cannot be balanced and fails with `home and away cannot be balanced`.
- Smaller leagues have lumpy matchups, so the strict division >= league >= interleague check is asserted for the default and 12-team seasons and on averages elsewhere. Generating the default season takes about 5 ms. Documented in `docs/league.md`.

The schedule generator is a **pure function**: it takes the season config (E11.1) and the league structure, and returns the list of games by game-day. It has no DB and no clock. E11.3 turns game-days into wall-clock times and seeds. E11.4 runs the games.

**Season math (§13.1, revised 2026-11-19):** 20 teams, 2 leagues × 2 divisions, 114 games per team ⇒ **1,140 games** over **114 game-days** with **10 games per game-day**. With an even team count, every team plays on every game-day, so there are no off days in the default config. One game-day per hour over Monday to Friday (120 slots, weekends are rest days) leaves 6 spare slots. The generator never schedules games into them. The generator only knows game-days 1..N: rest days are handled by slot assignment (E11.3).

**Steps from §13.2. This story covers steps 1–3. Steps 4–5 are E11.3.**

1. Generate series (2–4 games) between opponents with weights: division opponents most, league next, interleague least.
2. Balance home/away (57/57) and avoid >2 consecutive "off days" or very long road trips (soft constraints, greedy + repair or simulated annealing).
3. Assign series to game-days so each team plays exactly once per game-day (with optional off days if teams count/gamesPerTeam requires).
4. *(E11.3)* Assign `scheduled_at` = season start + gameDay × slotLength (+ 0–5 min stagger).
5. *(E11.3)* Per-game seeds `seed = hash(seasonSeed, gameID)`.

**Validation tests from the plan:** each team plays exactly `gamesPerTeam`, home/away balance is within ±1, and no team plays twice in a game-day.

## Scope

- [ ] **Matchup allocation:** compute the number of games per team pair from `OpponentWeights` (division > league > interleague) so that every team's total equals `GamesPerTeam`. Use largest-remainder rounding, then repair until every row sum is exact. With default weights this should come out close to MLB's balanced schedule: about 13 games against each division rival, about 6–7 against each other league team, and about 3 against interleague teams. The exact numbers depend on the weights. Document what the defaults produce.
- [ ] **Series split:** split each pair's game count into series with lengths in `SeriesLength` (default 2–4, prefer 3). Assign home/away per series so each pair's home games are balanced within ±1, and so each team's season totals are within ±1 of `GamesPerTeam/2`.
- [ ] **Day packing:** place series on consecutive game-days so that each team appears at most once per game-day. With an even team count, each team appears exactly once. Suggested approach: build "series blocks". A block is a perfect matching of all teams over a shared block length. Draw matchings from the remaining pair demand with randomised greedy plus backtracking or repair, until the demand is exhausted and the block lengths sum to `GameDays`. Odd team counts get one off team per game-day.
- [ ] **Soft constraints**, scored and improved by a bounded repair or annealing pass: max consecutive road days (default ≤ 10, configurable `maxRoadTrip`), max consecutive home days, no more than 2 consecutive off days, and the same opponent not in back-to-back series.
- [ ] **Determinism:** all randomness comes from an `rng` stream (E2.1) seeded by `hash(seasonSeed, "schedule")`. The same config and seed give a byte-identical schedule.
- [ ] `schedule.Validate(schedule, cfg) []Violation` checks the hard constraints. Soft-constraint metrics go in a `Report`, which is logged on season creation.
- [ ] `simcli schedule --config config/season.default.yaml --seed N` prints a summary (per-team totals, home/away, longest road trip) for quick inspection.

## Out of scope

- Wall-clock slots, stagger, game IDs and seeds: E11.3.
- Rescheduling games: none (README working assumption 11), so a team never plays twice in a game-day.
- Postseason bracket generation (§13.4, stretch). Not a story.
- Travel distances and time zones.

## Technical notes

- **Packages / files:** `internal/league/schedule/` (`allocate.go`, `series.go`, `pack.go`, `repair.go`, `validate.go`), `cmd/simcli/schedule.go`.
- **Interfaces / types:**
  ```go
  type Structure struct { Leagues []League } // League{ID, Divisions []Division{ID, Teams []TeamID}}

  type ScheduledGame struct {
      GameDay      int    // 1-based
      Away, Home   TeamID
      SeriesID     int
      GameInSeries int    // 1..len
  }

  type Schedule struct { Games []ScheduledGame; GameDays int }

  func Generate(cfg league.SeasonConfig, s Structure) (Schedule, Report, error)
  func Validate(sch Schedule, cfg league.SeasonConfig, s Structure) []Violation
  ```
- **Ordering:** sort output by `(GameDay, Home TeamID)` so that E11.3's game numbering is stable.
- **Performance:** generating the default 20 × 114 (and a 30 × 162 league) must take under 5 s on a laptop. Bound the repair iterations and fail loudly instead of looping forever. If packing cannot complete, retry with the next derived sub-seed, up to K attempts. The retry is deterministic.
- **Gotchas:**
  - Iterate maps in a sorted order. Go map iteration order is random, and using it directly breaks determinism.
  - The package must not import `store`, `time.Now` or `math/rand` globals. It is checked like an engine package.

## Acceptance criteria

- [ ] For the default config, `Generate` returns 1,140 games over 114 game-days, with exactly 10 games per game-day.
- [ ] Every team plays exactly `gamesPerTeam` games: 114 by default, 20 in the dev config.
- [ ] Each team's home game count is within ±1 of `gamesPerTeam/2`, so 57/57 by default.
- [ ] No team appears twice in any game-day.
- [ ] Every series length is within `SeriesLength`, and the games of a series are on consecutive game-days between the same two teams with the same home team.
- [ ] Per-pair game counts are ordered: division-rival pairs ≥ same-league pairs ≥ interleague pairs (for positive default weights).
- [ ] Soft constraints with defaults: no road trip longer than `maxRoadTrip` game-days, and no opponent in back-to-back series. The report lists the values.
- [ ] Determinism: generating twice with the same seed gives identical output (compare hashes). A different seed gives a different schedule.
- [ ] `Validate` reports each kind of hard-constraint violation when given a deliberately corrupted schedule.
- [ ] An odd-team config (for example 5 teams × 20 games, when valid) produces off days with at most one off team per game-day and no more than 2 consecutive off days per team.

## Test plan

- Unit and property tests in `internal/league/schedule`: run `Generate` and `Validate` across many seeds and several configs (20×114, 30×162, 6×20, 12×60, odd team counts). Assert zero hard violations.
- Golden test: a schedule hash for the dev config at a fixed seed, updated with `-update`.
- Benchmark: `BenchmarkGenerateDefault` to watch the 5 s budget.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
