# E2b.3 — Fielder race & catch/error model

| Field | Value |
|---|---|
| **Epic** | E2b — Engine Depth |
| **Milestone** | M3 |
| **Points** | 8 |
| **Depends on** | E2b.2, E1.1, E2.2, E2.5, E2b.1 |
| **Blocks** | E2b.4, E2b.7, E9.3, E13.2 |
| **Plan refs** | §5.2 (fielding attributes), §6.4 (steps 6–7, 9), §7.2, §9.2 (margin tags), §17 |
| **Area** | engine |
| **Status** | Done |

## User story

As a simulation engineer, I want each ball in play to be chased by the actual fielders, using their positions, reaction, range, speed and hands, so that outs, hits, errors and diving plays come from who could get to the ball and how well they handle it.

## Context

**Revised 2026-11-12 (implemented):**
- **Acceleration:** the movement model gained it. With reaction + distance ÷ top speed, fielders reached nearly everything (BABIP .103). Now each fielder reacts, then accelerates (`accelFtS2`: [33, 15] ft/s², the infield's first step quicker than an outfielder's run) up to a top speed by Range and Speed (`infield`, `outfield`). Short runs never reach top speed.
- **Tuned values:**

  | Setting | Story | Now |
  |---|---|---|
  | `diveWindow` | 0.35 s | 0.08 s (dives 3% of balls in play) |
  | Catch chances: routine / at zero / dive / end of dive / diving stop | | .99 / .60 / .35 / .05 / .50 |
  | `transfer.base` | | 1.3 s (some infield hits) |
  | `baseS` | | 3.2 s per extra base |
  | `doublePlay.base` (E2.4) | 0.37 | 0.39 |
- **Liners:** an infielder can also catch a ball where it passes him low enough (`reachFt` 9), so line drives are caught by infielders too.
- **Code shape:**
  - The race is `race.air` and `race.ground` (`fielding.go`, `groundball.go`) rather than one `Field(...)`.
  - `FieldingResult` holds fielder indexes, and its kinds are Caught, Dropped, Fielded, Hit and OffWall. A ball through the infield is a `Hit` run down by an outfielder.
  - The engine gets a `FieldingInfo` on `PlayOutcome`.
- **Errors:** the race reuses `bip.errors`. Grounder fielding errors use `base`/`kHands` (doubled on a diving stop). Throwing errors use `base × throwingShare` with `kArm`, scaled by throw distance, and only when the throw would have got the batter. A routine fly dropped (`catch.routine`) is a fielding error.
- **Events:**
  - `catch` and `diving_play` got payloads. `fielded` gained optional `diving` and `margin` (`close_play`, `off_wall`), documented in docs/events.md.
  - `fielded` is also emitted for infield hits and balls played off the wall; other hits have none.
  - Narration's `margin` tags come from these and carry to the play's outcome, with new baseline lines.
- **Zones:** a grounder's zone now says what happened, a hole when it got through or needed a dive. A liner an infielder caught on its way out gets an infield zone.
- **Human Vacuum:** version 2 triggers at `ContactMade` so its Range and Reaction count in the race. At `BallInPlay` the play was already decided.
- **Draws:** the fielding stream takes three draws per ball in play in both modes: catch (or diving stop), fielding error, throwing error.
- **Housekeeping:** `CodeVersion` 0.6.0; the extra-innings golden seed moved to 33.

§6.4 steps 6–7:

6. **Fielder race:** for each fielder: `timeToReach = Reaction delay + distance / speed(Range, Speed)`. Fly/liner: catchable if `timeToReach ≤ hangTime + small margin`. Grounder: intercept along the ball path; then `fieldTime + throwTime(ArmStrength, distance to base)` vs runner's time to base (`Speed` → 3.9–4.7 s home-to-first).
7. **Catch/error:** `Hands` determines conversion; `ArmAccuracy` determines throwing errors. Diving/sliding plays flagged when margin is tight (great narration fodder).

Fielding attributes (§5.2): `Range` (movement speed/coverage), `Reaction` (time before moving), `Hands` (converting reachable balls; error rate), `ArmStrength` (throw velocity), `ArmAccuracy` (throwing error rate), and `Speed` (outfield coverage). Read them as **effective attributes** (E8.2) so abilities such as *Human Vacuum* (infield range boost on grounders, E9.3) work.

Inputs from earlier stories: `BattedBall` (E2b.1) and `Flight`/`GroundPath`/landing point/zone (E2b.2). Field coordinates: home (0,0), feet, +x toward right field, +y toward center.

Split of responsibility with [E2b.4](E2b-04-throws-and-runner-advancement.md): this story decides **who fields the ball, when, and whether it is caught or cleanly fielded**, and resolves the one race §6.4 puts in step 6 (fielder → throw to first vs batter-runner on grounders). E2b.4 handles every other runner, force/DP choices, extra bases, tag-ups and assists. Until E2b.4 lands, other runners advance with the MVP rules from E2.4.

**Events (§7.2, schema unchanged):** `ball_in_play` (with `fielderId`), `fielded`, `catch`, `diving_play`, `error`, then the outcome (`hit` / `out`). Narration (E4.1) turns payload flags into `margin` tags (`diving`, `close_play`). Use the field names E2.5 defined. A `diving` flag and `margin` value on `fielded`/`catch` are additive and must be documented in `docs/events.md`.

**Determinism:** catch/error rolls use the `fielding` stream only (§6.6). Iterate fielders in a fixed position order (P, C, 1B, 2B, 3B, SS, LF, CF, RF) and break ties by that order, never by map iteration.

## Scope

- [x] Default positioning table in `sim.yaml` (polar: distance ft, spray °): P (60, 0), C (−3, 0), 1B (110, +35), 2B (150, +14), SS (150, −14), 3B (115, −35), LF (290, −28), CF (320, 0), RF (290, +28).
- [x] Fielders start every play at their fixed default positions (`bip.fielding.positions`). There is no shift and no depth adjustment: nobody positions the defence (no manager, no `Strategy`; README assumption 4).
- [x] Movement model: `reaction = fielding.reactBase − fielding.reactK·(Reaction−50)/50` (≈ 0.25–0.55 s); `speed = fielding.speedBase + k_range·(Range−50)/50 + k_speed·(Speed−50)/50` ft/s (≈ 24–31 ft/s outfield; infielders weighted more by Range).
- [x] Air balls (line drives, flies, pop-ups): for each fielder, `margin = hangTime − timeToReach(landing point)`. Pick the fielder by priority: largest margin among those with `margin ≥ −diveWindow`, with call-off priority (CF > corner OF > SS > 2B > 3B > 1B > P > C) when both have margin ≥ `fielding.comfortMargin`.
- [x] Catch probability by margin band (Hands-adjusted with the logistic helper, §6.3):

  | Band | Default | Result |
  |---|---|---|
  | `margin ≥ comfortMargin` (0.5 s) | routine, p ≈ 0.99 | drop = fielding error |
  | `0 ≤ margin < 0.5` | running catch, p falls with margin | miss = hit |
  | `−diveWindow ≤ margin < 0` (0.35 s) | **diving/sliding attempt**, low p, emits `diving_play` | miss = hit, may be extra bases |
  | `margin < −diveWindow` | no play | hit, fielded on the bounce |

- [x] Off-wall balls (`offWall`, E2b.2): never catchable; carom fielded by the nearest outfielder with a retrieval delay.
- [x] Ground balls: sample the ball path at fixed `dt = 0.05 s` steps from `GroundPath`. The first infielder who can reach a path point by that time intercepts it; the intercept is a diving stop if within `diveWindow`. If no infielder intercepts before the ball passes `fielding.infieldDepthFt` (≈ 160 ft), the ball is a hit through to the outfield and the nearest outfielder fields it.
- [x] Fielding error on clean intercepts: `p_err = sigmoid(logit(err.base) − err.handsK·(Hands−50)/50)`, higher for diving stops.
- [x] Batter-runner race to first on fielded grounders: `fieldTime + transfer(Hands) + throwTime(ArmStrength, dist to 1B)` vs `homeToFirst(Speed)` (4.7 s at Speed 1 down to 3.9 s at Speed 100, linear). Throwing error from `ArmAccuracy` and throw distance. Close plays (|diff| < `fielding.closeMargin` 0.15 s) set `margin: close_play`.
- [x] Output `FieldingResult` feeding E2b.4 and the event emitter. With `bip.model: physics`, this path replaces the E2.4 table outcome.
- [x] Hit classification for balls that drop or get through: the batter-runner takes bases by a simple time budget (retrieval time + throw to the base) until E2b.4 replaces it with the full race.

## Out of scope

- Non-batter runner decisions, force/DP play selection, tag-ups, outfield assists, plays at the plate: [E2b.4](E2b-04-throws-and-runner-advancement.md).
- Infield fly rule: [E2b.7](E2b-07-infield-fly-and-rain-shortened-rules.md).
- Bunt fielding: [E2b.6](E2b-06-bunts-ibb-pinch-hitters.md).
- Shifts, depth changes and any other defensive positioning decisions: not in the game (README assumption 4).

## Technical notes

- **Packages / files:** `internal/engine/bip/fielding.go`, `internal/engine/bip/positions.go`, `internal/engine/bip/groundball.go`, `internal/engine/bip/fielding_test.go`.
- **Interfaces / types:**
  ```go
  type FielderView struct { ID domain.PlayerID; Pos domain.Position; X, Y float64
      Range, Reaction, Hands, ArmStrength, ArmAccuracy, Speed float64 } // effective values
  type FieldingResult struct {
      Kind      FieldKind      // Caught | Fielded | Dropped | Through | OffWall
      Fielder   domain.PlayerID
      Pos       domain.Position
      At        Point          // where the ball was caught/fielded (feet)
      Time      float64        // seconds after contact
      Margin    float64        // s; negative = had to dive
      Diving    bool
      Error     *ErrorInfo     // {Fielder, Kind: fielding|throwing}
      BatterOutAtFirst *bool   // grounders only
  }
  func Field(bb BattedBall, fl Flight, gp *GroundPath, def [9]FielderView, st ReadOnlyState, r *rand.Rand, cfg Config) FieldingResult
  ```
- **Config:** `bip.fielding.positions`, `.reactBase`, `.reactK`, `.speedBase`, `.comfortMargin`, `.diveWindow`, `.closeMargin`, `.infieldDepthFt`, `.err.base`, `.err.handsK`, `.throw.*`.
- **Gotchas:**
  - Performance: calibration runs thousands of games per minute (D1). Avoid allocations in the 9-fielder loop and cap the ground-ball path at ~80 samples.
  - Fixed draw count per BIP (for example always one catch roll and one error roll even when unused) keeps the `fielding` stream aligned when a constant changes. Document the choice.
  - Hidden attributes stay in the engine. Events carry IDs and flags, never attribute values.

## Acceptance criteria

- [x] With `bip.model: physics`, over 20,000 average-league games (E13.1): BABIP .280–.300, BA .235–.255, errors/game 0.45–0.65 (§17 targets .290 and 0.55).
- [x] A team whose fielders all have Range 80 allows a BABIP at least .015 lower than a Range-20 team in the same harness.
- [x] A Hands-20 infield commits at least 1.5× the errors of a Hands-80 infield.
- [x] `diving_play` events occur on 1–4% of balls in play and only when the chosen fielder's margin is within the dive window (asserted by an invariant test).
- [x] A routine fly (margin ≥ 0.5 s) is caught ≥ 98% of the time by an average fielder.
- [x] Every ball in play has exactly one `fielderId` that belongs to the current defensive alignment.
- [x] Ties between fielders always resolve the same way (determinism test, 100 seeds, byte-identical streams).
- [x] Payload field names and enums are unchanged from the MVP. New optional flags are documented in `docs/events.md`.

## Test plan

- Unit: geometry (reaction + distance/speed), priority/call-off, margin band selection, ground-ball intercept on hand-built paths (hole shot, up the middle, slow roller).
- Scenario tests with fixed RNG: a 3-second hang fly to the gap, a 5-second pop-up, a 105 mph grounder up the middle.
- Invariant property test over 10k games (E2.9): fielder in alignment, errors only on fielded/caught chances, outs ≤ 3.
- Calibration report attached to the PR.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
