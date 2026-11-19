# E2b.2 — Trajectory & park fences

| Field | Value |
|---|---|
| **Epic** | E2b — Engine Depth |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E2b.1, E1.4, E2.10 |
| **Blocks** | E2b.3, E10.3, E4b.4, E9.3, E12.5 |
| **Plan refs** | §5.3 (Park), §6.4 (steps 3–5), §8.3, §8.5 (wind), §9.2 (zones), §7.1 |
| **Area** | engine |
| **Status** | Done |

## User story

As a simulation engineer, I want each batted ball turned into a landing point, distance and hang time, and checked against the park's fence profile, so that home runs, wall balls and outfield depth come from the park and the ball rather than a probability table.

## Context

**Revised 2026-11-12 (implemented):**
- **Package:** the table and its lookup are in their own leaf package, `internal/engine/trajectory`: `table_gen.go`, the generator in `trajectory/gen`, and `Fly`/`HeightAt`. The engine's version hashes `trajectory.TableHash`, and `engine` can't import `bip` (`bip` imports `engine`). `bip.Fly(ev, la, spray, conditions, fence)` wraps it with the fence check and the landing point. The generator is exempt from the purity checks, like `events/gen`.
- **The model:** drag 0.375 falling 0.002 per mph above 90, and backspin lift 0.2 growing 0.006 per degree above 25° (capped at 0.4). Spot checks, all within ±5%:

  | Hit | Distance | Hang time |
  |---|---|---|
  | 100 mph, 25° | 368 ft | |
  | 95 mph, 30° | 352 ft | 4.98 s |
  | 110 mph, 27° | 423 ft | |
  | 70 mph, 60° pop-up | 150 ft | 5.39 s |

  The fit sits at the short end of the band on purpose: fewer home runs.
- **The table:** 96 × 116 cells of distance, hang time, apex, and the height at 200, 225, … 475 ft (`HeightAt` interpolates them; fences are 300–450 ft). It's integers in 0.1 ft and ms, 650 KB of source. The runtime does lookup and interpolation only, with products wrapped in `float64()` against fused multiply-adds.
- **Wind:** the proposal is adopted. There's no built-in `windCarry`; the wind is only `bip.carry_ft`. `trajectory.Conditions` is `{ParkCarry, CarryFt}`.
- **`trajectory.parkK` is 0.1**, so HRFactor 1.2 carries 2% farther and hits about 20% more home runs. A parkK of 1 made a 1.2 park hit 3,000 home runs to a 0.8 park's 22 in the same 300 games.
- **`bip.model: physics` is now the default** (E2b.1 planned that for E2b.3):
  - **What it does:** a ball over the fence is a home run. Anything else gets the table's row as if it stayed in the park (hits scaled by 1/(1 − hr)) until the fielder race. `offWall` is flagged and played from the table, with caroms in E2b.3/E2b.4.
  - **Why now:** with home runs coming from real fences, parks and E10.3's wind matter, and table mode needed a retune after the new zones anyway.
  - **Table mode** still works, uncalibrated. Its home runs report their flight's distance, at least 5 ft past the fence.
- **Zones:**
  - **Air balls:** the story's outfield bands, the 150 ft infield cut-off, `warning_track` and `upper_deck`. Pop-ups landing past 150 ft go to the outfield bands too.
  - **Grounders:** they keep E2.4's routine/hole split (by spray, with E2b.1's exit-velocity hole chance), not the story's all-hole bands. Those would name every grounder a hole, which narration would then describe. Slow (< 60 mph) or short (< 60 ft roll) grounders are `infield_in`.
  - **Names:** `warning_track` was added to `bip.ZoneNames`. `deep` is never emitted, and no new line or hole names were needed.
- **Sac flies:** the depths moved to `bip.advance.sacFly.mediumFt` and `deepFt`, judged by the flight's distance. E2b.1's `bip.battedBall.distance` estimate is gone.
- **Fences:** `FenceProfile.At` and `Validate` live in `internal/domain/fence.go`. `Team.Validate` checks the park. An empty profile reads as `DefaultFence`, the neutral 330/350/375/400 ft park, for test fixtures.
- **Tuning:** `bip.battedBall.ev.sd` 10 → 7.5 (HR/PA 4.3% → 3.1%) and non-HR hits × 0.963 ([docs/calibration.md](../docs/calibration.md#2026-11-12-trajectories-and-fences-e2b2)).
- **Housekeeping:** `CodeVersion` is 0.5.0. The extra-innings golden seed moved from 7 to 25.
- **Cross-CPU:** the 10,000-flight golden (`trajectory/testdata/fly.golden`) was made on arm64. This machine can't run amd64 binaries (no Rosetta), so CI's amd64 run is the first cross-CPU check. That criterion stays open until it passes.

**Revised 2026-11-11:** the only weather is the wind (lore §7.6: always 72°F, no rain), so the temperature carry term (`tempCarry`, `carry.tempK`, `Conditions.TempF`) is dropped. `Park.Climate` becomes the park's wind exposure (E10.1), and the current wind is `state.Wind`. Parks keep the lore's three knobs (§9): fence distances, dome or open, and wind exposure. The wind reaches the trajectory two ways, which mustn't be counted twice:
- the `bip.carry_ft` param from the `wind` hook (E10.3), the default path;
- a built-in `windCarry` term.

Proposal: keep only `bip.carry_ft`, and drop the built-in `windCarry` below.

§6.4 steps 3–5:

3. **Trajectory:** compute landing distance and hang time via a simple drag-adjusted projectile formula or a pre-computed lookup table (EV × LA → distance, hang time). Apply park factor and weather (wind, temperature). *(Temperature dropped 2026-11-11.)*
4. **Home run check:** distance vs fence profile at that spray angle (+ wall height).
5. **Field coordinates:** home plate = (0,0), feet; landing point = polar(distance, spray).

Park model (§5.3):

```go
type Park struct {
    Name                  string
    Dimensions            FenceProfile // distance & wall height by spray angle
    HRFactor, HitFactor   float64
    Climate               Climate      // the wind exposure since E10.1 (was a temperature range)
    Dome                  bool         // disables weather events
}
```

The team generator (E1.4) creates parks with a `FenceProfile`. This story defines how it is evaluated: control points at fixed spray angles (for example −45, −30, −15, 0, +15, +30, +45) each with `{DistanceFt, WallHeightFt}`, linearly interpolated between points.

**Wind and modifiers.** The engine stays pure. The wind reaches the trajectory as the sim parameter `bip.carry_ft` from the modifier system (E8.2: neutral 0, clamp −60..+60 ft, "read by E2b.2"), added by the `wind` hook (E10.3). This story reads it through an accessor with a neutral default, so it works before E10 lands.

**Zones (§9.2)** are derived here from spray + distance, replacing the table-chosen zone of the MVP: `left_line`, `left_field`, `left_center_gap`, `center`, `right_center_gap`, `right_field`, `right_line`, `third_base_hole`, `shortstop_hole`, `up_the_middle`, `second_base_hole`, `first_base_line`, `infield_in`, `warning_track`, `deep`, `upper_deck`. Emit only values from the `events` zone enum (E2.4/E2.5).

**Schema stays identical (§6.4).** The payload keeps `zone`, `exitVelo`, `launchAngle`, `spray`, and the distance field E2.5 defined (the `moonshot` ability in §8.4 reads `event.Distance` on `home_run`). If E2.5 did not define `distance`/`hangTime`, add them there as optional fields that the MVP table also fills with estimates. Do not create a physics-only schema.

**Determinism:** the trajectory is a pure function with no RNG. Any carom/wall-bounce randomness uses the `battedball` stream with a fixed draw count.

## Scope

- [x] Trajectory model `internal/engine/bip/trajectory.go`: `Fly(ev, la float64, cond Conditions) Flight{DistanceFt, HangTimeS, ApexFt}` plus `HeightAt(distanceFt) float64` for the fence check.
- [x] Implement as a **pre-computed lookup table** over EV 30–125 mph (1 mph steps) × LA −30..85° (1° steps), with bilinear interpolation. Generate the table from a drag-adjusted projectile integrator in a `go generate` step and commit it as Go source (`trajtable_gen.go`).
- [x] Ground balls: compute an initial ground speed and a deceleration model instead of a carry distance (`GroundPath{SpeedFtS, DecelFtS2, FirstBounceFt}`), consumed by the fielder intercept in E2b.3.
- [x] Conditions: `distance' = distance × parkCarry + params["bip.carry_ft"]`, where `parkCarry = 1 + carry.parkK·(HRFactor − 1)`, and `bip.carry_ft` is the wind's carry (E10.3, 0 without wind). Default conditions are neutral: no wind, and a dome means no wind.
- [x] `FenceProfile.At(spray) (distFt, wallFt)` with linear interpolation; validate profiles at load (monotone angles, 300–450 ft, wall 3–40 ft).
- [x] HR check: home run iff `distance > fenceDist` and `HeightAt(fenceDist) > wallHeight`. If `distance ≥ fenceDist` but the ball is below the wall top, flag `offWall` (a playable carom for E2b.3/E2b.4).
- [x] Landing point `x = d·sin(spray)`, `y = d·cos(spray)` (feet, +x = right field).
- [x] Zone function `Zone(bb, flight, fence) events.Zone`:

  | Ball | Rule (degrees of spray, defaults in `sim.yaml`) |
  |---|---|
  | Ground ball, distance < 60 ft or quality `weak`/`topped` with EV < 60 | `infield_in` |
  | Ground ball | < −32 `third_base_line`*; −32..−18 `third_base_hole`; −18..−6 `shortstop_hole`; −6..6 `up_the_middle`; 6..18 `second_base_hole`; 18..32 hole on right side*; > 32 `first_base_line` |
  | Air ball landing < 150 ft | the infield zone by spray (pop-ups, liners over the infield) |
  | Air ball landing ≥ 150 ft | < −38 `left_line`; −38..−22 `left_field`; −22..−8 `left_center_gap`; −8..8 `center`; 8..22 `right_center_gap`; 22..38 `right_field`; > 38 `right_line` |
  | Depth overrides for air balls | HR with distance > fence + 50 ft → `upper_deck`; non-HR within 15 ft of the fence → `warning_track`; HR otherwise keeps the lateral zone |

  \* Use the names in the E2.5 enum. The plan's list ends with "etc.", so if the enum lacks a left-side line or right-side hole value, add one there.
- [x] With `bip.model: physics`, HRs come from the fence check, not the table. In `table` mode only the zone and distance estimate improve.
- [x] Unit-tested fence profiles for three sample parks (symmetric, short porch in right, deep center).

## Out of scope

- Who fields the ball and whether it is caught: [E2b.3](E2b-03-fielder-race-catch-error.md).
- Generating the wind: [E10.1](E10-01-weather-generation.md); wind carry: [E10.3](E10-03-wind-heat-modifiers.md). Temperature: none (always 72°F in the lore).
- Spray chart rendering: [E12.5](E12-05-spray-chart.md).

## Technical notes

- **Packages / files:** `internal/engine/bip/trajectory.go`, `internal/engine/bip/trajtable_gen.go` (generated), `internal/engine/bip/gen/main.go` (generator), `internal/engine/bip/fence.go`, `internal/engine/bip/zones.go`, `internal/domain/park.go` (FenceProfile type if not already in E1.1/E1.4).
- **Interfaces / types:**
  ```go
  type Conditions struct { CarryFt float64; HRFactor float64 } // the wind arrives as CarryFt (bip.carry_ft)
  type Flight struct { DistanceFt, HangTimeS, ApexFt float64; HR, OffWall bool; X, Y float64 }
  func Fly(ev, la, spray float64, c Conditions) Flight
  func (f FenceProfile) At(spray float64) (distFt, wallFt float64)
  func Zone(bb BattedBall, fl Flight, fence FenceProfile) events.Zone
  ```
- **Config:** `bip.trajectory.carry.parkK`, `bip.zones.*` angle bands, `bip.zones.warningTrackFt` (15), `bip.zones.upperDeckFt` (50). Wind carry per mph is the `wind` hook's param (E10.3, E10.5).
- **Gotchas:**
  - **Floating-point determinism across CPUs:** Go may fuse multiply-add on arm64 but not on amd64, so the same integrator can give different last bits. That is why the table is generated once and committed. Runtime code only does table lookup + interpolation. Wrap products in explicit `float64(...)` conversions where fusion would matter, and keep a cross-arch golden test (CI runs amd64; run arm64 locally on Apple Silicon).
  - Hang time drives the fielder race. Target realistic values: a 95 mph / 30° fly ≈ 330–370 ft, ≈ 4.5–5.0 s hang time; a 105 mph / 28° ≈ 400–420 ft.
  - The table must be part of the engine version hash (any regeneration changes game outcomes).

## Acceptance criteria

- [x] Table spot checks (neutral conditions) within ±5%: 100 mph/25° ≈ 380 ft; 95 mph/30° ≈ 350 ft; 110 mph/27° ≈ 440 ft; 70 mph/60° pop-up ≈ 150 ft with hang time 5–6.5 s.
- [x] A ball that clears the fence distance but not the wall height (for example a 370 ft drive at a 37 ft wall) is not a HR and has `offWall = true`.
- [x] HR/PA over 20,000 average-league games with `bip.model: physics` is 2.5–3.5% in a neutral park (target 3%, §17), and a park with `HRFactor 1.2` produces measurably more HRs than one with 0.8.
- [x] Changing `bip.carry_ft` by +20 ft (scripted modifier) increases the HR rate in the calibration harness; 0 reproduces the baseline stream exactly.
- [x] `Zone()` returns only values in the `events` zone enum (exhaustive table test across a spray/distance grid).
- [x] `distance` on `home_run` payloads is populated (needed by the Moonshot ability, E9.3).
- [ ] Identical results on amd64 and arm64 for 10,000 random (EV, LA, spray) inputs (golden file).
- [x] Event payload schema unchanged versus the MVP; determinism test green.

## Test plan

- Unit: table interpolation, fence interpolation, HR/off-wall boundary cases, zone grid test.
- Golden file of 10k `Fly()` outputs committed under `testdata/`; compared bit-exactly.
- Calibration run (`make calibrate`) recorded in the PR for HR/PA, SLG and distance distribution.
- Determinism test (E2.9) over 100 seeds.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
