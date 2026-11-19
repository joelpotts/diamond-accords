# E2b.4 — Throws & runner advancement race

| Field | Value |
|---|---|
| **Epic** | E2b — Engine Depth |
| **Milestone** | M3 |
| **Points** | 8 |
| **Depends on** | E2b.3, E2.2, E2.5 |
| **Blocks** | E2b.6, E9.3, E13.2 |
| **Plan refs** | §5.2 (BaseRunning, Speed, ArmStrength, ArmAccuracy), §5.5, §6.4 (steps 6, 8–9), §7.2, §9.2 (margin), §17 (invariants) |
| **Area** | engine |
| **Status** | Done |

## User story

As a simulation engineer, I want every runner on a ball in play to decide whether to advance and race the fielders' throws, so that extra bases, tag-ups, double plays, outfield assists and plays at the plate come out of timing, not fixed advancement rules.

## Context

**Revised 2026-11-12 (implemented):**
- **Code shape:** the race is `race.hitRunners`, `groundRunners` and `catchRunners` (`internal/engine/bip/runners.go`). Moves carry the time they happen (`timedMove`), and `play.finish` orders them for the rules core: lead runner first, with the timing-play cut. That replaces the story's `Advance(...)`/`PlayStep` API.
- **Rules core fix** (`state.PlanPlay`): a batter-runner out *after* reaching first (thrown out stretching) is no longer "the batter before reaching first", so it doesn't cancel the play's runs. Only a batter move to first does.
- **Runner timing:**

  | Setting | Value |
  |---|---|
  | `running.baseS` | 3.0 s base to base |
  | `speedK` | 0.12, the Speed effect on base-to-base time |
  | `turnS` | 0.15 s per turn |
  | `turnK` | 0.5, the BaseRunning effect on turns |
  | `jumpS` on hits | −0.6 s, a lead |
  | `groundJumpS` on grounders | −0.15 s: read off the bat first, except with two outs |

  On a fly with fewer than two outs a runner is part way when it lands. Runners don't freeze on line drives. An infielder's caught liner can double one off (`returnS`).
- **Runner reads:**
  - A runner's read is the throw's arrival minus his own, with a normal error of `readSD` [0.9, 0.2] s by BaseRunning.
  - He reads only `armRead` (0.5) of the real arm, so strong arms throw out more runners and weak ones give up more bases.
  - The thresholds `goSecond`, `goThird` and `goHome` depend on the outs only. `TestNoSituationalInputs` guards that.
- **Throws:**
  - `fielding.outfieldTransfer` (0.8 s, new) is the outfielder's crow hop.
  - The infield transfer went 1.3 → 0.8 s: with 1.3 nobody could turn two, so E2b.3's infield hits are now rare.
  - Relays add `relayS` (0.5 s) past `relayFt` (250).
  - `pivotS` 0.92 and `leadRunnerMargin` 0.1.
- **Not modeled yet:**
  - **Throwing errors on throws to bases:** the only throwing error is still E2b.3's on the throw to first. An error mid-hit would need the box score and the calibration counts to tell an error on the play from a reached-on-error. So "throwing errors advance runners" isn't done. "An error never produces a hit credit" holds trivially.
  - **The batter stretching:** he takes the bases the race's time budget gives him and is never thrown out stretching. Runners ahead of him are.
- **Events:**
  - `throw` is emitted for throws with a runner at stake: to bases other than first, the relay on a double play, and close plays at first. Not for every routine ground out.
  - It gained `receiverId` (additive), so the box score can credit a runner thrown out on a hit (no `out` event): an assist to the thrower, a putout to the receiver, an out to the pitcher (docs/stats.md).
  - `assist` marks outfield assists. Narration's `close_play`/`close_play_at_plate` tags come from `throw` margins.
- **Rates:**
  - Double plays and outfield assists are checked by `TestRunningSpread` (0.73 double plays and 0.13 assists per team-game in the diagnostic runs), not in the calibration report.
  - The other tuning (`fielding.baseS` 2.7, `accelFtS2` [31, 15], `contactQuality.kDiff` 0.23) is in [docs/calibration.md](../docs/calibration.md#2026-11-12-the-runner-race-e2b4).
- **Housekeeping:** `CodeVersion` 0.7.0; the extra-innings golden seed moved to 13.

**Revised 2026-11-11:** there are no coaches or managers (Article IX; README assumption 4: "teams play on instinct, honor and vibes"). So nobody "sends" a runner, and the decision doesn't depend on the score or inning. Each runner decides on their own read of the play (`BaseRunning`), the number of outs, and the base they're going to. That keeps it consistent with the situation-free steal and bunt rolls (E2b.5, E2b.6).

§6.4 step 8: "**Runner advancement:** each runner decides to advance based on `BaseRunning`, outs, ball location, and fielder arm; contested advances resolved by a timing race (possible outfield assist)." Step 9: "**Result event(s):** Single/Double/Triple/HR/Out types, `FieldedBy`, `ThrownTo`, `Advance` events, `RunScored` events, `Error` events."

This story takes the `FieldingResult` from [E2b.3](E2b-03-fielder-race-catch-error.md) (who has the ball, where, when) and resolves the rest of the play: the fielder's throw choice, every runner's decision, and each race. It replaces the MVP's basic advancement and force/DP rules (E2.4) when `bip.model: physics` is on. The rules core (E2.2, `internal/engine/state`) stays the authority for force situations, scoring and the third out.

**Events (§7.2, names unchanged):** `throw` (from fielder, to base/target, result), `runner_advance` (runner, from, to, reason), `run_scored`, `out` (kinds: ground/fly/line/pop/force/tag/DP), `error` (throwing), `sacrifice` (sac fly), and the final `hit` type for the batter (single/double/triple decided by where the batter-runner safely stops). Event order inside one `Next()` batch follows the play chronologically.

**Determinism:** runner decisions use the `running` stream; throw-accuracy rolls use `fielding` (§6.6). Resolve runners in a fixed order: lead runner first (3B, 2B, 1B, then batter).

**Effective attributes** (E8.2) for `Speed`, `BaseRunning`, `ArmStrength`, `ArmAccuracy`, so *Cannon Arm* (outfield assists, E9.3) works.

## Scope

- [x] Runner timing: `homeToFirst = 4.7 − 0.8·(Speed−1)/99` s (§6.4), base-to-base time scaled from the same speed; secondary lead/jump on contact (`running.jumpS`), automatic running on contact with 2 outs, freeze on line drives with < 2 outs (risk of doubled off).
- [x] Throw model: `throwTime = release(pos, Hands) + dist / throwSpeed(ArmStrength)` (throwSpeed ≈ 110–145 ft/s); relay via the cutoff man for throws > `throw.relayFt` (≈ 250 ft) with an added transfer time; throw error p from `ArmAccuracy` and distance.
- [x] Runner decision: the runner estimates `margin = throwArrival − runnerArrival`, with noise that shrinks as `BaseRunning` rises, and goes if `margin > threshold(outs, base)`. More aggressive with 2 outs; a soft rule against making the first or third out at third. No score or inning terms: nobody coaches the bases, and a test guards against situational inputs creeping in (as in E2b.5).
- [x] Fielder throw choice: lead runner if the throw beats them by more than `throw.leadRunnerMargin`, otherwise the sure out (usually first). Outfielders throw to the base of the lead runner trying to advance.
- [x] Out resolution: `out` if `throwArrival + tagTime (0.1 s on tag plays) < runnerArrival`. Set `margin: close_play` when |diff| < 0.15 s, and `close_play_at_plate` when the target is home.
- [x] Force plays and double plays on grounders: field → throw to 2B (pivot time from 2B/SS Hands and ArmStrength) → relay to 1B vs batter-runner. 6-4-3, 4-6-3, 5-4-3, 3-6-3 and 1-6-3 come out naturally. DP rate target 10–12% of DP opportunities.
- [x] Tag-ups on caught flies (< 2 outs): runner tags at catch time; race from catch point to the next base. Sac fly emits `sacrifice{kind: fly}` when a run scores on a caught fly.
- [x] Doubled off: line drive caught with runners off the base, throw back to the base vs runner's return time.
- [x] Outfield assists recorded on the `throw` event (`assist: true`) and on the `out`.
- [ ] Throwing errors advance runners (extra base) and are charged as `error{kind: throwing}`, not as hits.
- [x] Scoring rules honored by the emitter: hit vs error (a batter safe only because of an error is reached-on-error, not a hit); no RBI on a run that scores on a DP or on an error (official scoring rules 9.04); on a **non-force third out**, a run counts only if the runner touched home before the out (timing play); on a force third out, no run counts.
- [x] Remove the E2.4 advancement table from the `physics` path; keep it for `table` mode.

## Out of scope

- Stolen bases, pickoffs, WP/PB: [E2b.5](E2b-05-stolen-bases-pickoffs-wp-pb.md).
- Bunt plays (sacrifice choices): [E2b.6](E2b-06-bunts-ibb-pinch-hitters.md).
- Infield fly rule: [E2b.7](E2b-07-infield-fly-and-rain-shortened-rules.md).
- Rundowns (runner caught between bases), hidden-ball tricks, appeal plays: not in v1.
- Earned/unearned run reconstruction is done from events by [E6.3](E6-03-box-score-from-events.md); this story must emit enough data (error flags on advances) for it.

## Technical notes

- **Packages / files:** `internal/engine/bip/advance.go`, `internal/engine/bip/throws.go`, `internal/engine/bip/doubleplay.go`, uses `internal/engine/state` helpers (force detection, scoring).
- **Interfaces / types:**
  ```go
  type RunnerView struct { ID domain.PlayerID; From Base; Speed, BaseRunning float64; ResponsiblePitcher domain.PlayerID }
  type PlayStep struct { Kind StepKind; Actor domain.PlayerID; From, To Base; T float64; Close bool }
  type PlayResult struct {
      Steps    []PlayStep   // chronological: fielded, throw, advance, out, run
      Outs     int
      Runs     []RunScored  // {Runner, RBI bool, Earned bool-candidate}
      BatterTo Base         // 0 = out; 1..3; 4 = scored (inside-the-park HR)
      Errors   []ErrorInfo
  }
  func Advance(fr FieldingResult, st ReadOnlyState, runners []RunnerView, def [9]FielderView, rr, rf *rand.Rand, cfg Config) PlayResult
  ```
- **Config:** `bip.running.*` (jump, decision thresholds by outs and base), `bip.throw.*` (release, speed, relayFt, error base/K, leadRunnerMargin), `bip.dp.pivotS`.
- **Gotchas:**
  - The engine still emits a single state transition per event. Apply `PlayResult.Steps` one at a time through `state` so the post-event `state` snapshot (§7.1) is correct after each `runner_advance`/`out`.
  - Stop processing once the third out is recorded, except for runs that already crossed on a non-force timing play.
  - A runner can never pass the runner ahead of them. The lead runner's result constrains the trailing runner's target base.

## Acceptance criteria

- [x] Invariants over 10,000 games (E2.9): no two runners on one base; no runner passes another; outs ≤ 3; runs = Σ `run_scored`; no run scores on a force third out.
- [x] Scenario tests with fixed seeds: single to left with runner on 2B (runner held / scores depending on arm and speed), fly to medium-depth right with runner on 3B and 1 out (tag-up race), 6-4-3 DP, timing play on a non-force third out where the run counts.
- [x] Calibration (20,000 games, `bip.model: physics`): runs/team/game 4.4–4.7, SLG .395–.415, DP per game ≈ 0.7–0.9 per team, outfield assists ≈ 0.1–0.2 per team-game.
- [x] A Speed-90/BaseRunning-90 runner takes the extra base (1st→3rd on a single) at least 2× as often as a Speed-30/BaseRunning-30 runner.
- [x] An ArmStrength-90 outfielder has measurably more assists and fewer extra bases taken on their throws than an ArmStrength-30 outfielder.
- [x] Hit types are decided by where the batter-runner stops; an error never produces a `hit` credit for the extra base it allowed.
- [x] Event payload names are unchanged from the MVP; determinism test green over 100 seeds.

## Test plan

- Unit tests for timing, decision and throw-choice functions with table-driven cases.
- Scenario tests building a `ReadOnlyState` and `FieldingResult` by hand and asserting the `PlayResult.Steps`.
- Property/invariant suite (E2.9) over 10k games.
- Calibration report in the PR; golden files updated with `-update` and reviewed.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
