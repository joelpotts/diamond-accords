# E2.3 — Pitch resolution

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 5 |
| **Depends on** | E1.1, E2.1, E2.2, E2.5, E2.10 |
| **Blocks** | E2.4, E2.8, E2b.1, E2b.5, E8.1, E13.2, E8.2, E8.4 |
| **Plan refs** | §6.2, §6.3, §6.6, §5.2 (attributes, pitch repertoire), §17 (calibration targets), §19.2 (E2.3), D2, D5 |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** Clutch shifts the batter's Contact and Eye in pressure plate appearances (E24.1). The Composure-with-runners-in-scoring-position rule and `pitch.composureK` are replaced by the Rattled mechanic (E24.2).

## User story

As a simulation designer, I want each pitch resolved from ratings (pitch selection, location, swing decision, and contact, whiff or foul, plus HBP) so that strikeouts, walks and pitch counts emerge realistically from the batter-vs-pitcher matchup rather than from fixed PA-level dice.

## Context

**One-pitch pipeline (§6.2).** This story implements everything except pre-pitch actions and hooks:

```
BeforePitch hooks                                          (E8.1)
 ├─ Pre-pitch chaos: random steal or pickoff attempt? (E2b.5)
 ├─ Pitch selection: pitcher picks PitchKind (repertoire × count × batter) and intent (zone / edge / chase)
 ├─ Pitch execution: actual location = intent + noise(Control)  →  in-zone?
 ├─ Batter decision: swing probability = f(in-zone, Eye, count, aggressiveness)
 ├─ If no swing → Ball / CalledStrike (catcher Framing nudges borderline calls) / HBP
 ├─ If swing → contact? = f(Contact vs Movement+Velocity+PitchGrade, location)
 │     ├─ Whiff → SwingingStrike
 │     ├─ Foul (≈ 40–50% of contact, more for AvoidK on 2 strikes)
 │     └─ Fair → BattedBall{ExitVelo, LaunchAngle, SprayAngle}  → BIP (E2.4)
 └─ AfterPitch hooks                                       (E8.1)
Update count → maybe PlateAppearanceEnd (K, BB, HBP, in-play result)   (E2.2 applies)
```

**Probability style (§6.3, E2.10):** every rate is `prob.LogisticAdjust(base, k, diff)`, where `diff` is a rating difference on the 1–100 scale. With an all-50 league, each rate equals its `base`, which is what makes calibration tractable. All bases, k factors and SDs live in `config/sim.yaml` under `pitch:` (E2.10 skeleton keys: `zoneRate`, `swingInZone`, `swingOutZone`, `contactInZone`, `contactOutZone`, `foulShare`, `hbpPerPitch`, `framingBorderlineShift`, `platoonK`).

**RNG streams (§6.6):** use `pitch` for selection and location, `swing` for the batter decision, and `contact` for contact, foul and fair. Each roll uses its own stream, so changing, say, swing logic doesn't reshuffle pitch locations.

**Attributes used (E1.1 registry):**
- Pitcher: `domain.Velocity`, `Movement`, `Control`, `Composure` (runners on), and pitch `Grade`/`Usage`/`VeloOff`.
- Batter: `domain.Contact`, `Eye`, `AvoidK`, `VsLHP`/`VsRHP` (platoon, −15..+15), plus `Traits.Aggressiveness`.
- Catcher: `domain.Framing`.

**Effective attributes:** every roll must read *effective* attributes through one accessor, `eff(playerID, attr)`, never `Player.Attrs` directly. Today it returns base attributes. Later it applies modifiers too (E8.2, §8.3). There is no fatigue (README assumption 4): the pitcher's 1st and 150th pitch are drawn from the same attributes.

**Calibration targets (§17):** K% ≈ 22%, BB% ≈ 8.5%, pitches/PA ≈ 3.9 and game length ≈ 290–300 pitches. The plan's AC for this story is **K% and BB% within ±2 points**. Measure them with the calibration harness **E13.1** (`simcli calibrate`, average-rated league). Pull E13.1 into M1 so this AC can be checked. Supporting reference rates (MLB-like guidance, not gated): zone rate ~48%, swing rate ~47%, chase rate ~30%, contact rate on swings ~76%, HBP ≈ 1% of PA.

**Implemented 2026-11-06.** Differences from the scope below:
- **In zone or out is one logistic roll.** `ZoneProb` (Control plus count shifts) is drawn first, and the location is then drawn consistent with it. That keeps "all-50 ⇒ base" exact. The intent (`zone`/`edge`/`chase`) describes the location rather than being a separate roll.
- **The `pitch:` section grew and was reshaped** (see `config/sim.yaml`):
  - `zoneRate.perBall`/`perStrike`
  - `selection`
  - `velocity`
  - `location`
  - `swingCount` (two strikes, 3-0, aggressiveness)
  - `platoon {k, sameHandPenalty}`
  - `foulShare.kAvoidK`
  - `hbp {base, kControl}`, the chance per taken inside ball, replacing `hbpPerPitch`
  - `framing {strikeRate, kFraming}`, replacing `framingBorderlineShift`
  - `composureK` (applies with runners in scoring position)
  - `contactQuality`
- **Locations are reported in feet**, per the event contract, converted from zone units.
- **Fixed draws per stream:** pitch 8, swing 3, contact 3 per pitch. About 500 ns per pitch; the only allocation is the contact info on balls in play.
- **`engine.PitchView.Players` is now an `engine.PlayerSource` interface** (`Player`, `Eff`), so tests can stub `Eff`.
- **Calibration was measured with a 2,000-game smoke test** (`internal/engine/sim_test.go`, `enginetest.Stats`), because E13.1 doesn't exist yet: K% 22.4, BB% 8.7, HBP 0.97% of PA, 3.71 pitches/PA, 289 pitches/game.
  - Spread: 90 vs 30 Contact K% is 16.4 vs 25.5.
  - Walks against 90 vs 30 Control are 3.3% vs 12.0%.
- **`engine.CodeVersion` is now 0.2.0.** `engine.New` can't default the resolvers (that would be an import cycle), so callers pass `pitch.NewResolver(c.Pitch)` and `bip.NewTableResolver(c.BIP)`.

## Scope

- [x] Package `internal/engine/pitch` implementing `engine.PitchResolver` (seam from E2.2):
  ```go
  type Resolver struct { c engine.PitchConstants }
  func (r *Resolver) ResolvePitch(v engine.PitchView, streams engine.Streams) engine.PitchOutcome
  // PitchView: count, outs, bases, batter/pitcher/catcher IDs, eff(), batting side, pitcher state
  // PitchOutcome: Kind, Intent, Location{X,Z}, InZone, Velocity, Result, Contact *ContactInfo
  ```
- [x] **Selection:** weighted choice (`prob.WeightedChoice`) over the repertoire, using `Usage` × count multipliers (ahead in the count → more breaking or chase pitches, behind → more fastballs; multipliers in YAML). Intent is `zone` / `edge` / `chase`, with count-dependent weights (3-0 → mostly zone, 0-2 → more chase).
- [x] **Execution:**
  - Location `(X, Z)` in zone-normalized units (|X| ≤ 1 and |Z| ≤ 1 is the strike zone).
  - Location = intent target + `Normal(0, sd)`, where `sd` decreases with effective `Control`. Nothing about pitch count or innings pitched changes `sd` or velocity.
  - Velocity = fastball band from `Velocity` (e.g. 88–100 mph) + `VeloOff` + small noise. Recorded in the payload for narration.
- [x] **Swing decision:** `P(swing)` uses separate in-zone and out-of-zone logistic curves with `Eye` vs pitcher `Movement`/pitch `Grade`, adjusted by count (two strikes → protect; 3-0 → take) and `Traits.Aggressiveness`.
- [x] **Take outcomes:**
  - In zone → called strike.
  - Out of zone → ball. Borderline pitches (within a margin of the edge) flip with probability shifted by catcher `Framing` (`framingBorderlineShift`).
  - HBP: inside out-of-zone pitches hit the batter with a small probability that decreases with `Control` (`hbpPerPitch`).
- [x] **Contact:** `P(contact | swing) = LogisticAdjust(base_inZone|outZone, kContact, Contact − (Movement+Velocity+Grade)/3)` plus a platoon term:
  - Same-hand matchups are tougher for the batter.
  - `VsLHP`/`VsRHP` adds directly to `diff`, scaled by `platoonK`.
  - Switch hitters use `state.BattingSide` (E2.2).
- [x] **Foul vs fair:** foul share is about 0.45 base. With 2 strikes, add a bonus scaled by `AvoidK`. A fair ball produces `ContactInfo{Quality float64 /*0..1 from Contact/Power vs Movement/Grade and location*/, PitchKind, Location, BatterID, PitcherID}` handed to the BIP resolver (E2.4).
- [x] Composure: with runners in scoring position, the pitcher's effective `Control` and `Movement` are adjusted by `(Composure−50)·k` (small, in YAML).
- [x] Emit `pitch` events with the full payload (E2.5): result, kind, velocity, in-zone, location, count before and after. E2.2 applies the count and PA outcome.
- [x] Increment `PitcherState.PitchCount` per pitch. It feeds `state.pitchCount` (E2.5) and the box score (E6.3). It is display and stats only and never feeds back into any roll.

## Out of scope

- Batted-ball outcome and runner advancement: E2.4. Full EV/LA/spray generation: E2b.1.
- Steals, pickoffs, WP/PB (pre-pitch and pitch-in-dirt events): E2b.5.
- Random bunt attempts: E2b.6. Intentional walks don't exist.
- Fatigue: not in the game (README assumption 4).
- Modifiers and abilities (e.g. Strikeout Artist): E8.2, E9.3.
- Tuning the constants to hit targets precisely: E13.2. This story gets them into tolerance.

## Technical notes

- **Packages / files:** `internal/engine/pitch/{select,locate,swing,contact,resolver}.go`, `config/sim.yaml` (`pitch:` section).
- **Domain names:** `domain.Contact`, `domain.Eye`, `domain.AvoidK`, `domain.VsLHP`, `domain.VsRHP`, `domain.Velocity`, `domain.Movement`, `domain.Control`, `domain.Composure`, `domain.Framing`; `domain.PitchFourSeam`…`domain.PitchKnuckle`; `domain.HandL/HandR/HandS`; `Player.Pitches []domain.PitchType{Kind, Grade, Usage, VeloOff}`.
- **Gotchas:**
  - Draw a fixed number of random values per pipeline step where practical, so a branch change doesn't shift every later roll.
  - Keep each step a small pure function (`swingProb(view) float64`), so it can be unit-tested without RNG.
  - Performance: this runs about 300 times per game and millions of times during calibration. Avoid allocations per pitch.

## Acceptance criteria

- [x] **AC (plan):** in an average-rated league (E1.4 `AllAverage` + neutral parks) over at least 20,000 games via E13.1 (or 2,000 for a smoke run), **K% is 22% ± 2** and **BB% is 8.5% ± 2**.
- [x] Pitches/PA is 3.9 ± 0.3, and pitches per game (both teams) is within 270–320 (reported; tighter tuning in E13.2).
- [x] Monotonicity (pure function tests, no RNG):
  - Higher `Contact` raises P(contact).
  - Higher `Control` raises the zone rate and lowers HBP.
  - Higher `Eye` lowers the chase rate.
  - Higher `AvoidK` raises two-strike foul share.
  - Higher `Framing` raises called strikes on borderline pitches.
- [x] Rating spread: a 90-Control pitcher has a lower BB% than a 30-Control pitcher by at least 4 points, and a 90-Contact batter has a lower K% than a 30-Contact batter by at least 8 points (simulated matchups, 5,000 PA each).
- [x] Every `pitch` event has a valid kind from the pitcher's repertoire, a result in {`ball`, `called_strike`, `swinging_strike`, `foul`, `in_play`, `hbp`} and a consistent count before and after.
- [x] Deterministic: the same seed yields an identical pitch sequence. Changing only swing constants doesn't change the pitch kinds and locations of the first PA (separate-stream check).
- [x] No I/O imports. Every attribute read goes through `eff` (verified by review and a test that a stub `eff` returning 100 changes the outcomes).

## Test plan

- Unit tests for each probability function at all-50 (equals base) and at extremes.
- Statistical tests with fixed seeds (5,000-PA matchups).
- A calibration smoke run (`simcli calibrate --games 2000`, E13.1) in CI once E13.1 exists. Record the full 20k-game report in the PR.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
