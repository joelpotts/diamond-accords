# E2b.1 — Batted-ball generation (EV/LA/spray)

| Field | Value |
|---|---|
| **Epic** | E2b — Engine Depth |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E2.1, E2.3, E2.4, E2.5, E2.10 |
| **Blocks** | E2b.2, E2b.3, E12.5, E13.2 |
| **Plan refs** | §6.2, §6.3, §6.4 (steps 1–2), §6.6, §7.1, §9.2, §17, D2, D5 |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** Power gets the Clutch pressure shift (E24.1).

## User story

As a simulation engineer, I want every fair batted ball to be generated as a physical triple (exit velocity, launch angle, spray angle) derived from the batter, pitch and contact quality, so that hit type, contact quality and direction come out of one consistent model instead of being rolled independently from a lookup table.

## Context

**Revised 2026-11-12 (implemented):**
- **Names and files:** the direction helper is `DirectionOf(spray, bats)`, because Go can't have a function and a type both named `Direction`. `Classify` lives in `battedball.go`; `classify.go` now places the ball in a zone. Narration's pull/center/oppo tag uses `DirectionOf`.
- **Inputs:** only what the formulas use is read. Every attribute read counts as "changed by a modifier" (E8.2 debug, `ability_active` tags), so reading unused ones would mislabel plays. `BatterView` is Power, Gap, the batting side and Traits. Contact, and the pitcher's stuff, arrive through the contact quality (E2.3), which already includes them. `PitcherView` is just the throwing hand. `ContactInfo` gained the pitch's `Grade` and `Velocity`.
- **Formulas:** as specified, plus three terms:
  - `la.gapK` narrows the launch-angle spread for gap hitters (so `Gap` still means more line drives);
  - `la.highK` raises the launch angle on high pitches (all pitch kinds);
  - `zones.holeEVK`: hard-hit grounders find holes more often. The story's quality rules make nearly every grounder "topped", so without it the table couldn't tell a hard grounder from a dribbler. It's one log-odds term on the existing hole roll, no extra draw.
- **Sampling:** all three values use a new `prob.TruncNormalInv` (inverse CDF, exactly one draw each, launch angle included) rather than clamping after the draw. A ball in play takes 5 draws from the `battedball` stream: the ball (3), the hole and the outcome.
- **Distance (table mode):** estimated as `distance.k × EV² × sin(2·LA)` (about 380 ft for 100 mph at 28°), not `ev × la_factor`: a linear form carried weak flies too far. It decides whether a liner or fly is played by an infielder (`infieldFt`), and a fly out's sacrifice-fly depth (`mediumFt`, `deepFt`, previously by quality).
- **`bip.model`:** only `table` is accepted. `physics` fails validation with "arrives with E2b.3", since there's nothing to run yet. The old generator's keys (`hitTypeMix`, `hitType`, `quality.thresholds`, `direction`) are gone.
- **Numbers:** the story's starting point (EV base 88, sd 9) gave 2% barrels.
  - **Generator:** EV `base 89.5, sd 10, contactK 60, powerK 12`; LA `base 15.5, sd 15, weakWiden 1.5`; `spray.pullK 38`.
  - **Rest of the tune:** the outcome table was re-fit per hit type so league rates stayed put; also `pitch.contactQuality.kDiff` 0.2, `kContact` 1.2 and `doublePlay.base` 0.37.
  - All of it is in [docs/calibration.md](../docs/calibration.md#2026-11-12-generated-batted-balls-e2b1).
- **Harness:** `simcli calibrate` reports mean EV, GB/LD/FB/PU%, barrel% and pull% against the story's bands (`config/calibration.yaml`), plus a Power 90/30 exit-velocity extreme (`power_ev_gap`, at least 4 mph). The unit test's hit-type bands get 2 points of slack, because its inputs only approximate real games; the harness checks the exact bands.
- **Stream isolation** is tested at the resolver: after 1,000 balls in play under two different configs, every stream (pitch, swing, contact, batted ball, fielding, running) is at the same position.
- `engine.CodeVersion` 0.3.0 → 0.4.0. Goldens, the narration golden and the web fixture are regenerated. `simcli`'s seed-42 test now accepts a walk-off ending.

This is step 1–2 of the "physics-lite" ball-in-play (BIP) model (D2, §6.4). In the MVP (E2.4) the engine resolves a ball in play from a simplified lookup table (hit type + zone + quality → outcome). This story replaces how the **inputs** to that table are produced. Later stories replace the table itself: trajectory (E2b.2), fielder race (E2b.3) and throws/runner race (E2b.4).

Pitch pipeline (§6.2), where this story plugs in:

```
├─ If swing → contact? = f(Contact vs Movement+Velocity+PitchGrade, location)
│     ├─ Whiff → SwingingStrike
│     ├─ Foul (≈ 40–50% of contact, more for AvoidK on 2 strikes)
│     └─ Fair → BattedBall{ExitVelo, LaunchAngle, SprayAngle}      <-- this story
If BattedBall → BallInPlay pipeline (6.4)
```

§6.4 steps 1–2:

1. **Batted ball:** `ExitVelo ~ N(μ(Power, contact quality, pitch quality), σ)`, `LaunchAngle ~ N(μ(GB/FB tendency), ~25°)`, `Spray ~ N(pull tendency by handedness, σ)`.
2. **Classify:** ground ball (< 10°), line drive (10–25°), fly ball (25–50°), pop-up (> 50°). Contact quality bucket: weak / topped / under / flare / solid / barrel (based on EV + LA).

Conventions (§21): EV in mph, LA in degrees (negative = into the ground), spray in degrees with **negative = left field**, 0 = straight away center, ±45° = foul lines.

**Event schema is frozen.** §6.4: "The event schema is identical in both [table and physics versions], so the frontend and narration are unaffected." The `ball_in_play` payload (§7.1) already carries these fields and keeps the same names and enums:

```json
"payload": {
  "batterId": "p_1042", "pitcherId": "p_2210",
  "exitVelo": 103.4, "launchAngle": 18.2, "spray": -22.5,
  "hitType": "line_drive", "quality": "solid",
  "zone": "left_center_gap", "fielderId": "p_3307"
}
```

Use the `hitType`, `quality` and `zone` enums owned by `internal/engine/events` (E2.5). Do not add, rename or remove values here. If a value is genuinely missing, add it in `events` and `docs/events.md` as an additive change.

**Determinism (D5, §6.6):** all draws come from the named `battedball` stream (`rng.Stream("battedball")`). Never use the global RNG or another subsystem's stream. The number of draws per batted ball must be fixed (for example always exactly three normal draws), so a change in a value doesn't shift later rolls.

**Effective attributes:** read `Power`, `Contact`, `Gap` and the pitcher's `Movement`/`Velocity` through the effective-attribute accessor (E8.2 once it lands; the E2.3 accessor until then), never raw `Attrs`.

## Scope

- [x] `internal/engine/bip/battedball.go`: `Generate(in Input, r *rand.Rand, cfg Config) BattedBall`.
- [x] Exit velocity: truncated normal, mean from batter Power, contact quality from the swing step (E2.3), and pitch grade/movement. Clamp to `[ev.min, ev.max]`.
- [x] Launch angle: normal with mean from the batter's ground-ball/fly-ball tendency (`Traits`) and a small pitch-kind effect (sinkers lower, high fastballs higher). SD is about 25° (§6.4), widened for weak contact.
- [x] Spray: truncated normal within fair territory `[-45, +45]`. The mean shifts to the pull side by handedness: a right-handed batter pulls to negative spray, a left-handed batter to positive. Switch hitters bat opposite the pitcher's hand. Late or weak contact shifts toward the opposite field.
- [x] Classifier `Classify(ev, la) (HitType, Quality)` with the thresholds below, all in `sim.yaml`.
- [x] Direction helper `Direction(spray, bats) Direction` (`pull`/`center`/`oppo`, |spray| < 15° = center). It is exported for the narration tagger (E4.1) and spray chart (E12.5).
- [x] Feature flag `bip.model: table | physics` (default `table` until E2b.3 lands). In `table` mode the E2.4 table still decides the outcome, but it is fed the generated `hitType`/`quality` and a zone estimated from spray and a rough distance (`distance ≈ ev × la_factor`, until E2b.2 replaces it).
- [x] Constants in `config/sim.yaml` under `bip.battedBall` (E2.10 loader), included in the engine version hash.
- [x] Update `docs/events.md` to describe how `exitVelo`, `launchAngle` and `spray` are now generated (no field changes).

## Out of scope

- Distance, hang time, fences and HR detection: [E2b.2](E2b-02-trajectory-and-park-fences.md).
- Which fielder makes the play, catches and errors: [E2b.3](E2b-03-fielder-race-catch-error.md).
- Runner advancement: [E2b.4](E2b-04-throws-and-runner-advancement.md).
- Bunts (low-EV batted balls): [E2b.6](E2b-06-bunts-ibb-pinch-hitters.md).
- Final tuning to calibration targets: [E13.2](E13-02-tune-constants.md).

## Technical notes

- **Packages / files:** `internal/engine/bip/battedball.go`, `internal/engine/bip/classify.go`, `internal/engine/bip/battedball_test.go`, `config/sim.yaml`.
- **Interfaces / types:**
  ```go
  type Input struct {
      Batter     BatterView   // effective Power, Contact, Gap; Bats; Traits (pull%, groundball%)
      Pitcher    PitcherView  // effective Velocity, Movement; Throws
      Pitch      PitchInfo    // Kind, Grade, location (in-zone/edge/chase), velocity
      ContactQ   float64      // 0..1 squareness of contact from the swing step (E2.3)
  }
  type BattedBall struct {
      ExitVelo, LaunchAngle, Spray float64
      HitType  events.HitType   // ground_ball | line_drive | fly_ball | popup (E2.5 enum)
      Quality  events.Quality   // weak | topped | under | flare | solid | barrel
  }
  func Generate(in Input, r *rand.Rand, cfg Config) BattedBall
  func Classify(ev, la float64, cfg Config) (events.HitType, events.Quality)
  ```
- **Formulas (starting point, tune in E13.2):**
  ```
  μ_EV = ev.base + ev.powerK·(Power−50)/50 + ev.contactK·(ContactQ−0.5) − ev.pitchK·(PitchGrade−50)/50
  EV   ~ TruncNormal(μ_EV, ev.sd, ev.min, ev.max)        # base 88, sd 9, [35, 120]
  μ_LA = la.base + la.tendencyK·(flyballTendency−0.5) + la.pitchKind[kind]
  LA   ~ Normal(μ_LA, la.sd·(1 + la.weakWiden·(1−ContactQ)))   # base 12, sd 25; clamp [−70, 85]
  μ_SP = side·spray.pullK·pullTendency − side·spray.lateK·(1−ContactQ)   # side = −1 RHB, +1 LHB
  SP   ~ TruncNormal(μ_SP, spray.sd, −45, 45)
  ```
  Use the samplers from `internal/engine/prob` (E2.10). Do not write new ones here.
- **Hit type (§6.4):** LA < 10 → `ground_ball`; 10 ≤ LA < 25 → `line_drive`; 25 ≤ LA ≤ 50 → `fly_ball`; LA > 50 → `popup`.
- **Quality bucket (evaluate in order; thresholds in `bip.battedBall.quality`):**

  | Bucket | Rule (default) |
  |---|---|
  | `barrel` | EV ≥ 98 and LA within a window that widens with EV: starts at 26–30°, expands about 1° per mph above 98, capped at 8–50° |
  | `solid` | EV ≥ 95 and 8 ≤ LA ≤ 40 |
  | `flare` | 75 ≤ EV < 95 and 10 ≤ LA ≤ 30 |
  | `under` | LA > 30 |
  | `topped` | LA < 10 |
  | `weak` | everything else (mainly EV < 75) |

- **Config:** `bip.model`, `bip.battedBall.ev.*`, `bip.battedBall.la.*`, `bip.battedBall.spray.*`, `bip.battedBall.quality.*`.
- **Gotchas:**
  - Draw count must be constant per call. TruncNormal implemented by rejection sampling has a variable draw count. Use inverse-CDF or clamp-after-draw so the stream position stays predictable (document the choice).
  - §9.2 uses narration words (`grounder`, `liner`, `fly`, `popup`) that differ from the payload enum. Mapping is the tagger's job (E4.1). Keep payload values as E2.5 defined them.
  - A switch hitter's `Bats` must be resolved against the current pitcher, not hard-coded.

## Acceptance criteria

- [x] Same seed and setup produce byte-identical event streams (E2.9 determinism test green, 100 seeds).
- [x] Changing the batted-ball constants changes only the `battedball` stream's consumers: a test proves the `pitch`/`swing` streams produce the same sequence before and after.
- [x] Over 20,000 average-league batted balls (`simcli calibrate`, E13.1): mean EV 87–90 mph; GB 42–46%, LD 19–24%, FB 24–30%, PU 7–12%; barrel rate 5–9% of batted balls (tunable targets, documented in the report).
- [x] A 90-Power batter's mean EV is at least 4 mph above a 30-Power batter's in the same harness.
- [x] Right-handed batters' mean spray is negative and left-handed batters' is positive. Pull share (|spray| ≥ 15 on the pull side) is 38–45%.
- [x] `Classify` unit tests cover every boundary (LA 9.99/10/25/50/50.01; EV 74.9/75/95/98) and each quality bucket.
- [x] `ball_in_play` payloads keep the exact field names and enum values of the MVP. The E2.5 schema/golden test for the payload shape passes unchanged.
- [x] With `bip.model: table`, season-level BA/SLG stay within the E2.4 tolerances (the table is fed generated inputs).
- [x] No package under `internal/engine` imports I/O, clock or network packages (depguard green).

## Test plan

- Table-driven unit tests for `Classify` and `Direction`.
- Statistical tests with a fixed seed over 20k draws asserting the distribution bands above (deterministic, so not flaky).
- Stream-isolation test: record the first 1,000 values of every other stream with batted-ball config A and B and assert equality.
- Golden files (E2.9) regenerated with `-update` once in this PR, and the diff reviewed.
- `go test ./internal/engine/bip/... -race`; `make calibrate GAMES=20000` for the distribution report.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
