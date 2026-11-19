# E2b.5 — Stolen bases, pickoffs, WP/PB

| Field | Value |
|---|---|
| **Epic** | E2b — Engine Depth |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E2.2, E2.3, E2.5 |
| **Blocks** | E9.3, E13.2 |
| **Plan refs** | §5.2 (Stealing, Holding, Framing/Blocking, ArmStrength), §5.5 (Phase 2), §6.2 (pre-pitch actions), §6.5, §6.6, §7.2 |
| **Area** | engine |
| **Status** | Done |

## User story

As a viewer, I want runners to take off at random, pitchers to throw over at random and pitches to get away from the catcher, so that the running game adds unpredictable chaos to the play-by-play and the stats.

## Context

**Revised 2026-11-13 (implemented):**
- **Code shape:**
  - The running game is `engine.ChaosResolver` (`PrePitch`, `Pickoff`, `Steal`, `GetAway`), implemented by `internal/engine/chaos`. It's an optional model on the setup; nil in tests with stub models.
  - It replaces the story's `RollPrePitch`/`ResolveSteal`/`ResolveWPPB` and the `pitch/prepitch.go`/`wppb.go` files.
  - `internal/engine/models` builds the real pitch, ball-in-play and chaos models in one place for the server, simcli, the store's fixtures and engine tests.
- **Config:** one section, `chaos.steal`, `chaos.pickoff`, `chaos.wpPb`, rather than `running.steal.jump` and `fielding.wpPb`.
- **Draws:** always four `chaos` draws per pitch, even with the bases empty: the lead runner's steal, the next runner's, the pickoff, the bunt. The race and pickoff success use `running`; wild throws and pitches getting away use `fielding`.
- **Pickoffs:** one throw per pitch, at the runner nearest first. Several in a row come from successive pitches. A pickoff for the third out ends the half-inning mid-count, and the batter leads off next time.
- **Steals of third** have a shorter throw (`thirdS`).
- **Wild throws:**
  - On a steal, a wild throw gives the runner another base: `stolen_base.error` plus an `error` on the catcher.
  - On a pickoff, every runner moves up: an `error` on the pitcher.
  - An `error` counts as reached-on-error only after a `ball_in_play`; the calibration counter and the box score now know that.
- **Wild pitches and passed balls** are rolled only on pitches that don't end the plate appearance.
- **A walk-off on a wild pitch or a steal of home** ends the plate appearance.
- **Box score:**
  - It credits SB/CS, and the putouts, assists and pitcher outs from caught stealing and pickoffs.
  - A plate appearance cut short (the third out between pitches, or a walk-off) isn't counted.
  - The test checker learned the same rule.
- **Narration:** `pickoff_attempt` lines by result: `.safe`, `.out`, `.error`.
- **Rates:** checked by `TestChaosRates` (engine), not the calibration report. Calibration's `pickoffs` count is pickoff outs. Tuning is in docs/calibration.md.
- **Housekeeping:**
  - `CodeVersion` 0.8.0; the extra-innings golden seed is 34.
  - The Bases-Loaded Calm in-game test reads the bases at `BeforePitch`, since a pickoff error can move runners before the pitch.

**Revised 2026-11-11 (note):** besides Speed Demon (E9.3), several catalog abilities ([ability-catalog.md](../ability-catalog.md), later batches) need this story: Burnout (Stealing), Evil Eye (Holding) and Magnetic Mitt (Blocking). Read those attributes through `eff`, as above, so they work.

These are Phase 2 rules (§5.5): "stolen bases & caught stealing, pickoffs, wild pitches/passed balls". **Revised 2026-11-05 (README assumption 4):** there is no manager AI and no `Strategy`. Nobody *decides* to steal or to throw over. Before each pitch the engine rolls whether a runner takes off and whether the pitcher throws over, with odds shaped **only by the players' own attributes**. Score, inning, count, outs and who is batting do not matter. The game is meant to be goofy: a runner may try to steal third with a ten-run lead in the 9th, and that's fine.

The roll sits in the pre-pitch step of the pitch pipeline (§6.2):

```
BeforePitch hooks                                   (E8.1)
 ├─ Pre-pitch chaos: random steal attempt? random pickoff attempt?   (this story)
 ├─ Pitch selection ...
 ├─ Pitch execution: actual location = intent + noise(Control) → in-zone?
 ...
```

Attributes (§5.2): runner `Speed`, `Stealing` (jump and steal success), `BaseRunning` (getting back on a pickoff); pitcher `Holding` (holding runners, pickoff success); catcher `ArmStrength`, `ArmAccuracy`, `Blocking` (passed balls / wild pitches). Read effective attributes through `eff` (E8.2), so *Speed Demon* (better jumps on steals, E9.3) works.

**Streams (§6.6, E2.1):** attempt rolls (steal or not, pickoff or not) use the `chaos` stream. Physical races use `running`. WP/PB block rolls use `fielding`.

**Events (§7.2):** `stolen_base`, `caught_stealing`, `pickoff_attempt` (result `safe`/`out`/`error`), `wild_pitch`, `passed_ball`, plus `runner_advance` / `run_scored` for runners moving up. The `pitch` event keeps its MVP result values (`ball`, `called_strike`, …); a WP/PB is a separate event after the pitch.

## Scope

- [x] **Random steal attempt** (before each pitch, `chaos` stream): for each runner whose next base is open (1B→2B, 2B→3B; steal of home off by default, `chaos.steal.allowHome: false`), roll
  `P(attempt) = sigmoid(logit(chaos.steal.baseAttempt) + kS·(Stealing−50)/50 + kSpd·(Speed−50)/50 − kArm·(catcher ArmStrength−50)/50 − kHold·(pitcher Holding−50)/50)`.
  No situational terms (score, inning, count, outs, batter). At most one runner attempts per pitch: the lead eligible runner is rolled first, then the next.
- [x] **Steal race** (`running` stream): runner time = `jump(Stealing, Holding)` + run time to the base (≈ 3.1–3.6 s to 2B). Defence time = `delivery(Holding)` (1.25–1.55 s) + pitch flight + catcher `popTime(ArmStrength, Hands)` (1.85–2.15 s) + tag (0.1 s). The pitch is still thrown and resolved; on a steal the batter takes the pitch (no hit-and-run). Strike three plus caught stealing is a strike-'em-out-throw-'em-out double play.
- [x] Throw errors on steals (`ArmAccuracy`) let the runner take an extra base (`error{kind: throwing}`).
- [x] **Random pickoff attempt** (`chaos` stream): when no steal was rolled and a runner is on base, `P(attempt) = sigmoid(logit(chaos.pickoff.baseAttempt) + kLead·(runner Stealing−50)/50 + kHold·(Holding−50)/50)` (a bigger lead and a better move both draw more throws). Success `P` from `Holding` vs `BaseRunning` (default target ≈ 1–3% of attempts). Pickoff throwing errors advance runners. Several throws in a row are allowed: each pre-pitch step rolls again.
- [x] **WP/PB** with runners on base: for pitches not swung at, `P(get away) = f(location wildness from pitch execution, pitch kind (curve/splitter/knuckle higher), catcher Blocking)`. Classify as `wild_pitch` (charged to the pitcher) when the pitch was far out of the zone or in the dirt, otherwise `passed_ball` (charged to the catcher). All runners advance one base; a runner from 3B scores.
- [x] Ball 4 / HBP with a runner already moving: forced advances are handled by the rules core; the steal is then not credited.
- [x] Count and pitch-count bookkeeping stay correct (a pickoff throw is not a pitch).
- [x] Constants in `sim.yaml` under `chaos.steal`, `chaos.pickoff`, `running.steal.jump`, `fielding.wpPb` (E2.10).

## Out of scope

- Any manager or strategy input (there is none), hit-and-run, delayed steals, double steals. Steal of home exists as a flag, off by default.
- Dropped third strike (batter running to first): not in v1. Note it in `docs/events.md` as a known gap.
- Defensive indifference: not in v1 (every successful attempt counts as `stolen_base`).
- Balks: not in v1.

## Technical notes

- **Packages / files:** `internal/engine/chaos/{steal,pickoff}.go` (attempt rolls), `internal/engine/pitch/prepitch.go` (pre-pitch phase), `internal/engine/pitch/wppb.go`, `internal/engine/bip/race.go` (shared race helpers with E2b.4 if available; otherwise local).
- **Interfaces / types:**
  ```go
  type PrePitchAction struct { Kind PrePitchKind /* None|Steal|Pickoff */; Runner domain.PlayerID; From, To Base }
  func RollPrePitch(st ReadOnlyState, rc *rand.Rand, cfg ChaosConfig) PrePitchAction                       // `chaos`
  func ResolveSteal(a PrePitchAction, st ReadOnlyState, pitchRes PitchResult, rr *rand.Rand, cfg Config) StealResult // `running`
  func ResolveWPPB(p PitchResult, st ReadOnlyState, rf *rand.Rand, cfg Config) (WPPB, bool)                       // `fielding`
  ```
- **Config:** `chaos.steal.{baseAttempt,kS,kSpd,kArm,kHold,allowHome}`, `chaos.pickoff.{baseAttempt,kLead,kHold,success}`, `running.steal.jump.*`, `fielding.wpPb.*`.
- **Gotchas:**
  - The `BeforePitch` hook phase (E8.1) runs before the pre-pitch roll, so hooks/abilities can add modifiers that affect it.
  - Draw a fixed number of `chaos` values per pitch (even when no runner is on) or none at all with bases empty. Pick one, document it, keep it stable; it affects every later roll on that stream.
  - `RollPrePitch` must read only attributes and base occupancy. A test guards against situational inputs creeping in.

## Acceptance criteria

- [x] With default constants over 20,000 games (E13.1): SB attempts 0.4–1.2 per team-game; success rate 60–85%; WP+PB 0.35–0.55 per team-game; pickoffs 0.05–0.15 per team-game. (Loose bands: the point is chaos, not realism. E13.2 may move them.)
- [x] Attempts depend only on attributes: two states that differ only in score, inning, outs, count or batter give the same `P(attempt)` (table test).
- [x] A Stealing-90/Speed-90 runner attempts at least 2× as often as a Stealing-20/Speed-20 runner, and succeeds at least 10 points more often.
- [x] A Holding-90 pitcher allows fewer steal attempts and picks off more runners than a Holding-20 pitcher in the same harness.
- [x] A Blocking-90 catcher allows fewer passed balls than a Blocking-20 catcher in the same harness.
- [x] Strike three plus caught stealing produces two outs and the correct events (`strikeout`, `caught_stealing`) in order.
- [x] Pickoff throws do not increment the pitch count; WP/PB events follow the `pitch` event in the same batch.
- [x] Invariants hold (outs ≤ 3, no two runners on a base, runs = Σ `run_scored`) over 10k games.
- [x] Determinism test green; existing MVP event types and payload fields unchanged.

## Test plan

- Unit tests for each roll/race function with fixed RNG values (forced success/failure cases), and the situation-independence table test.
- Scenario tests: runner on 1B with a 90-Stealing runner; bases loaded WP scoring the runner from 3B; strike-'em-out-throw-'em-out; a steal attempt with a ten-run lead in the 9th is legal.
- Invariant and determinism suites (E2.9); calibration report attached.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
