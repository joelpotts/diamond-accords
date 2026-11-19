# E2.2 — Game state & rules core

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 5 |
| **Depends on** | E1.1, E2.1, E2.5, E2.10 |
| **Blocks** | E2.3, E2.4, E2.9, E2b.3, E2b.4, E2b.5, E2b.6, E2b.7, E6.3, E8.1 |
| **Plan refs** | §5.4, §5.5 (MVP rules), §6.1, §6.2 (count update), §4.2, §17 (Invariants), D3, D5, D10 |
| **Area** | engine |
| **Status** | Done |

## User story

As an engine developer, I want a pure game-state model and rules core (innings, halves, outs, count, bases, scoring, walk-off, extra innings, a pitcher who bats) behind the `engine.New` / `Next` / `State` API so that pitch and ball-in-play models only have to decide *what happened* while the core applies the rules of baseball correctly and emits the matching events.

## Context

**Engine purity (§1, DoD):** no I/O, no clocks, no network. Randomness comes only from `rng` streams (E2.1). The engine produces events as fast as the CPU allows. Pacing lives in the runner (D1).

**API shape (§6.1):**

```go
package engine

type Setup struct {
    GameID     string
    Seed       uint64
    Away, Home TeamSnapshot   // immutable copies taken at game start (D10)
    Park       Park
    Rules      RuleSet
    Hooks      []hooks.Hook   // global + ability hooks resolved by runner (E8.1; ignored here)
    Version    string         // engine version, stored with the game (E2.10)
    Constants  Constants      // parsed sim.yaml (E2.10)
}
type Game struct { /* unexported state */ }
func New(setup Setup) (*Game, error)
// Next advances the simulation by one "beat" and returns the events produced.
// Returns sentinel ErrGameOver when finished.
func (g *Game) Next() ([]events.Event, error)
func (g *Game) State() GameState // read-only copy
```

A beat is typically **one pitch and its consequences**, or one game-flow step (game start, inning start or end, PA start). The runner narrates and paces each event of the batch individually.

**Game state (§5.4):**

```go
type GameState struct {
    Inning     int
    Half       Half          // Top, Bottom
    Outs       int
    Balls, Strikes int
    Bases      [3]*RunnerRef // 1B, 2B, 3B (nil = empty); RunnerRef includes responsible pitcher
    Score      [2]int        // away, home
    LineScore  [2][]int
    BatterIdx  [2]int        // next lineup slot per team
    Defense    [2]Alignment  // position -> PlayerID
    Pitcher    [2]PitcherState // one per team: ID, pitch count, batters faced
    Weather    Weather
    Modifiers  []ActiveModifier
    Flags      map[string]any  // hook-scoped state (e.g. "rainDelayCount")
    Seq        int64           // next event sequence number
}
```

**One pitcher per team (README assumption 4).** Each team's `Team.Pitcher()` pitches every inning of the game, so `Pitcher[side]` is set once at `New` and never replaced. `PitcherState.PitchCount` is tracked for display and stats only: it feeds the envelope's `state.pitchCount` field (E2.5, Live Board `pc` in E5.2) and the box score (E6.3), and it never changes an attribute or a probability. There is no fatigue. Display names are not part of the state: they come from the `lineups_announced` payload (E2.5).

**MVP rules (§5.5):** 9 innings, extra innings, walk-off endings (the home team doesn't bat in the bottom of the 9th if leading), balls/strikes/fouls (a foul with two strikes is not a strike), walks, strikeouts, HBP, singles/doubles/triples/HRs, ground/fly/line/pop outs, force outs, runner advancement, sacrifice flies/tag-ups, double plays, errors, and **no DH**: the pitcher bats in his fixed lineup slot (README assumption 4). Each team bats its fixed 9-player `Team.Lineup` all game with no substitutions of any kind. The extra-innings automatic runner is a `RuleSet` flag, **default off**.

**Division of labour:** this story owns *applying* outcomes. E2.3 decides the pitch result, and E2.4 decides the ball-in-play outcome and runner moves. This story defines the seam between them and ships a trivial random stub resolver, so the core can be invariant-tested on its own.

**Seq:** starts at **1** (`game_start`) and is contiguous, as decided in E2.5. `GameState.Seq` is the *next* seq to assign.

**Implemented 2026-11-06.** Differences from the scope below:
- **`Bases` is `[3]RunnerRef`, a value type** (an empty `PlayerID` means an empty base) instead of `[3]*RunnerRef`, so copies never share memory.
- **`GameState` fields:**
  - Left out until their stories: `Weather` (E10), `Modifiers` (E8.2) and `Flags` (E8.1).
  - Added: `Innings` (regulation length), `PitchOfPA`, `Hits`/`Errors` per team, the current half's runs/hits/errors (for `inning_end`), the fixed `Lineups`, and `Over`/`WalkOff`.
- **Resolvers take `engine.Streams`** (the named-stream source, `*rng.RNG`) instead of one `*rand.Rand`, matching E2.3 and E2.4. `Setup.Pitch` and `Setup.BIP` are required until those stories provide defaults. `Setup.Hooks` arrives with E8.1. `Setup.Park` defaults to the home park.
- **Plays run in two steps.** `state.PlanPlay` validates a play and works out the outcome without changing anything, in this order: moves after the third out are dropped, then the third-out rule, then the walk-off cut-off. The engine then applies the plan with `ApplyMove`/`ScoreRun`, emitting `runner_advance` and `run_scored` after each step, so every snapshot is the state after its event. `ApplyPlay` does it all at once (used in tests). `RunnerMove.Force` marks force outs for the third-out rule. An out at the base the runner started from (doubled off) is allowed.
- **Event order on a ball in play:** `ball_in_play` → `fielded` → `error` → outcome (`hit`/`home_run`/`out`/`sacrifice`) → `runner_advance`/`run_scored` per step. The batter's own out is a `runner_advance` (0→1, out), so the `out` event's snapshot still shows the outs before the play. A strikeout's snapshot already includes its out.
- **Count:** the deciding pitch leaves 4 balls or 3 strikes in the state until the next plate appearance, so the `walk`/`strikeout` snapshot shows it.
- **A run cancelled by the third-out rule** leaves its runner on base, and he counts as left on base.
- **A walk-off emits no `inning_end`.** The partial half goes into the line score and `game_end` follows.
- **`RuleSet.MaxInnings`** returns `ErrInningCap` (a safety stop for broken resolvers).
- **`internal/engine/enginetest`:** `Team`/`Setup` (hand-built teams, pure), `Stub` (random valid outcomes), `Scripted` (fixed outcomes, with a `Fallback` to finish the game) and `Checker` (the §17 invariants, reused by E2.9).
- **Bug fixed 2026-11-06 (found by E2.9's checker):** when the third-out rule cancels a play's runs, `PlanPlay` now drops every non-out move, not just the scoring ones. Before, a trailing runner could land on a base its cancelled lead runner still occupied.
- **The result list has no fielder's choice yet** (`PlayResult`). E2.4 can add it.
- Rain removed 2026-11-06 (no rain in the game for now): E2b.7 is now the infield fly rule only; there are no rain-shortened games.

## Scope

- [x] `internal/engine/state`: `GameState`, `Half` (Top/Bottom), `RunnerRef{PlayerID; ResponsiblePitcher domain.PlayerID}`, `Alignment [domain.PosRF+1]domain.PlayerID` (indexed by `domain.Position`, built from the lineup and fixed for the game), `PitcherState{ID; PitchCount, BattersFaced, OutsRecorded, RunsAllowed int}` (no fatigue field), and `Clone()` (deep copy for `State()`).
- [x] Engine snapshot types in `internal/engine`: `TeamSnapshot{Team domain.Team; Players map[domain.PlayerID]domain.Player /* cloned, the 9 */}` with helpers `Lineup()` (returns `Team.Lineup`) and `Pitcher()` (returns `Team.Pitcher()`), plus `NewTeamSnapshot(team, players)` that uses `domain.Team.Clone` / `Player.Clone`. Validates with `Team.Validate()`.
- [x] `RuleSet{Innings int /*9*/; ExtraInningRunner bool /*false*/; MaxInnings int /*safety cap, 0=none; tests use 50*/}`, with `DefaultRules()`.
- [x] Rules helpers (pure functions in `state`, table-tested):
  - Count: `ApplyPitch(result)` for `ball`, `called_strike`, `swinging_strike`, `foul`, `hbp` and `in_play`. 4 balls → walk. 3 strikes → strikeout. A foul with 2 strikes leaves the count unchanged. HBP → batter to first. The count resets at PA end.
  - Forced advancement on walk/HBP: only forced runners move, and a runner forced home scores.
  - `ApplyPlay(PlayOutcome)`: applies the batter result and an ordered list of `RunnerMove{From, To int /*0=batter,1..3,4=home*/; Out bool; OutKind}`, records outs, scores runs, and credits runs to `RunnerRef.ResponsiblePitcher`. Invalid moves are rejected with an error (runner not on that base, two runners on one base, outs > 3).
  - **Third-out rule:** when a play produces the third out, runs on that play don't count if the third out is the batter-runner before reaching first or a force out. Otherwise, runs that cross before the out count. (The MVP has no timing model, so moves are applied in order and E2.4 must order them correctly.)
  - Half-inning transitions: 3 outs end the half (clear bases, reset count, append to `LineScore`, emit `inning_end`), then the next half begins (`inning_start`).
  - Game end:
    - After the top of the 9th (or later), if the home team leads, the game ends with no bottom half.
    - In the bottom of the 9th or later, the game ends the moment the home team takes the lead (walk-off). Only the runs needed to win count, except on a home run, where every runner and the batter score.
    - After a full extra inning with a leader, the game ends.
    - Ties continue (no ties in v1).
  - Lineup progression: `BatterIdx` advances after each completed PA and wraps from slot 9 to slot 1. The pitcher bats in his lineup slot like anyone else. The lineup never changes during a game: there is no substitution primitive.
  - The pitcher never changes: there is no pitching-change primitive. `PitcherState.PitchCount`, `BattersFaced`, `OutsRecorded` and `RunsAllowed` accumulate for the whole game.
  - The automatic runner (flag on): the batter due up last in the previous inning starts on 2nd in innings > `Innings`, with no responsible pitcher (an unearned run).
- [x] `engine.Game` beat loop: `game_start` → `lineups_announced` → per half: `inning_start` → per PA: `plate_appearance_start` → pitches via the resolver → outcome events (`strikeout`, `walk`, `hit_by_pitch`, …) plus `runner_advance` and `run_scored` → `inning_end` → … → `game_end`. After `game_end`, `Next` returns `ErrGameOver` on every call.
- [x] Resolver seam (used by E2.3 and E2.4, stubbed here):
  ```go
  type PitchResolver interface { ResolvePitch(v PitchView, r *rand.Rand) PitchOutcome }   // E2.3
  type BIPResolver   interface { ResolveBIP(v PlayView, c ContactInfo, r *rand.Rand) PlayOutcome } // E2.4
  ```
  `stubResolver` (in an `_test`-only or `enginetest` package) picks pitch results and simple outcomes uniformly at random, so invariant tests can run before E2.3 and E2.4 land.
- [x] Emit every event through `events.Emitter` (E2.5) **after** the state change, so the attached snapshot is post-state.
- [x] Phase call sites: add a no-op `g.dispatch(phase)` at each §8.1 phase boundary (GameStart, InningStart, PlateAppearanceStart, BeforePitch, PitchResolved, …, GameEnd) so E8.1 only needs to fill them in.
- [x] `New` validates the setup: both snapshots valid (`Team.Validate()`: 9 players, every position covered once, a pitcher at P), version matches the constants (E2.10), and a non-empty GameID.

## Out of scope

- Pitch decision models: E2.3.
- Ball-in-play outcome table and DP/sac-fly probabilities: E2.4.
- Pitching changes, substitutions, pinch hitters, intentional walks, a DH and fatigue: not in the game (README assumption 4).
- Random steals, pickoffs, WP/PB: E2b.5.
- Random bunts: E2b.6.
- Infield fly rule: E2b.7.
- Hook dispatch and modifiers: E8.1, E8.2.
- Earned/unearned run accounting beyond the `Earned` flag on errors and the auto-runner: E6.3 (box score).

## Technical notes

- **Packages / files:** `internal/engine/{game,setup,snapshot,rules_set,resolver}.go`, `internal/engine/state/{state,count,bases,inning,clone}.go`.
- **Domain names (E1.1, implemented):** `domain.Attributes` (`[NumAttrs]int16`, `Get`/`Set`), `domain.Contact` and the other `AttrID` constants, `domain.PosP`…`domain.PosRF` (there is no DH position), `domain.HandL/HandR/HandS`, `domain.RosterSize` / `LineupSize` (both 9), `Team.Lineup`, `Team.Pitcher()`, `Player.Clone`, `Team.Clone`, `Player.CanPitch`, `Team.Validate`.
- **Gotchas:**
  - `Flags map[string]any` must never be iterated during simulation. If it must be iterated (cloning), sort the keys first.
  - `State()` returns a deep copy, so callers can never mutate engine state.
  - `Next` must never return an empty batch before the game is over. Each call produces at least one event, so runners can't spin.
  - Switch hitters (`HandS`) bat from the side opposite the pitcher's throwing hand. Expose a helper `BattingSide(batter, pitcher)` for E2.3's platoon logic.

## Acceptance criteria

- [x] **AC (plan):** invariant tests pass. Running 1,000 stub-resolver games, after every event: 0 ≤ outs ≤ 3, balls ≤ 3 between pitches (4 only on the walk event), strikes ≤ 2 between pitches, no runner on two bases, no player both batting and on base, score equals the count of `run_scored` events per team, line-score sums equal the score, and the batting order is respected. (The full harness is E2.9. This story ships the checker used here.)
- [x] Table tests for the count: a foul at 0-2 stays 0-2, a foul at 1-1 goes to 1-2, ball four forces only forced runners (cases for every base state), HBP likewise.
- [x] Table tests for `ApplyPlay`: a DP ending the inning with a runner crossing doesn't score the run; a sac fly with < 2 outs scores the runner from 3rd; an invalid move returns an error and leaves the state unchanged.
- [x] Walk-off: in the bottom of the 9th, tied, runner on 3rd, a single ends the game with exactly 1 run credited. A walk-off grand slam credits 4 runs. If the home team leads after the top of the 9th, no bottom half is played.
- [x] Extra innings continue until a team leads after a complete inning (or a walk-off). With `ExtraInningRunner` on, a runner starts on 2nd in the 10th. Off by default.
- [x] No DH: each team's pitcher comes up as the batter in his lineup slot, and every `plate_appearance_start` batter is the player in `Lineup[BatterIdx]`.
- [x] One pitcher per team: across 1,000 stub-resolver games, every `pitch` event's pitcher is the defending team's `Team.Pitcher()`, and that pitcher's pitch count never resets within a game.
- [x] `seq` starts at 1, increments by 1, and every event's `state` reflects the post-event state (e.g. the `inning_end` snapshot shows 3 outs, and the next `inning_start` shows 0).
- [x] `Next` after `game_end` returns `ErrGameOver`. Same seed and setup ⇒ identical event stream (quick check; full suite in E2.9).

## Test plan

- Table tests in `internal/engine/state`.
- Scenario tests that drive `Game` with a scripted resolver (a fixed list of outcomes) to reproduce specific situations (walk-off, DP, extras).
- A random stub-resolver invariant run. `go test ./internal/engine/...`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
