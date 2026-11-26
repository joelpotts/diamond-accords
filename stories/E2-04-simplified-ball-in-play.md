# E2.4 — Simplified ball-in-play table

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 5 |
| **Depends on** | E2.1, E2.2, E2.3, E2.5, E2.10, E1.1 |
| **Blocks** | E2.8, E2b.1, E6.3, E8.1, E13.2, E4.1, E8.2, E8.4 |
| **Plan refs** | §6.4 (esp. last paragraph), §5.5 (MVP rules), §9.2 (zones), §7.2, §17 (calibration targets), §19.2 (E2.4), D2 |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** Power gets the Clutch pressure shift (E24.1).

## User story

As a simulation designer, I want fair contact turned into a realistic outcome (hit type, zone, quality → out or hit, the fielder involved, runner advancement, force outs, double plays, sac flies and errors) using a tunable lookup table so that M1 plays believable baseball before the physics-lite model (E2b) exists, with the same event schema.

## Context

The plan (§6.4) says: *start with a **simplified lookup-table** version of steps 3–8 for the MVP (zone grid × hit type → out/hit probabilities), then upgrade to the full fielder race. **The event schema is identical in both**, so the frontend and narration are unaffected.*

The full model replaces this one later: EV/LA/spray generation (E2b.1), trajectory and fences (E2b.2), the fielder race and catch/error model (E2b.3), throws and the advancement race (E2b.4). Design the BIP resolver as an implementation of `engine.BIPResolver` (E2.2 seam), so E2b swaps it rather than editing it.

**Classification vocabulary (§6.4 step 2, §9.2):**
- Hit type by launch angle: ground ball (< 10°), line drive (10–25°), fly ball (25–50°), pop-up (> 50°). JSON values: `ground_ball`, `line_drive`, `fly_ball`, `pop_up` (the `events.HitType` values from E2.5).
- Quality bucket: `weak` / `topped` / `under` / `flare` / `solid` / `barrel`. E2.5 shipped `events.Quality` with `weak`, `medium`, `solid` and `barrel`. This story adds `topped`, `under` and `flare` (and drops `medium` if unused) in `internal/engine/events/payloads.go`, then runs `make generate` to update `docs/events.md` and the TypeScript types. Adding values is backward compatible.
- Field zones: `left_line`, `left_field`, `left_center_gap`, `center`, `right_center_gap`, `right_field`, `right_line`, `third_base_hole`, `shortstop_hole`, `up_the_middle`, `second_base_hole`, `first_base_line`, `infield_in`, `warning_track`, `deep`, `upper_deck`.

The MVP still fills `exitVelo`, `launchAngle` and `spray` in the `ball_in_play` payload (§7.1 example), so narration and the spray chart have numbers. Sample them cheaply *within* the chosen bucket (e.g. LA uniform within the hit-type range, EV from quality, spray from zone). Spray convention (§21): degrees, negative = left field.

**MVP rules covered here (§5.5):** singles/doubles/triples/HRs, ground/fly/line/pop outs, force outs, runner advancement, sacrifice flies/tag-ups, double plays and errors. E2.2 applies the resulting moves, including the third-out and walk-off rules.

**Calibration targets (§17):** BA ≈ .245, OBP ≈ .315, SLG ≈ .405, HR/PA ≈ 3%, BABIP ≈ .290, runs/team/game ≈ 4.4–4.7, errors/game ≈ 0.55. The plan's AC is **"BA/SLG within tolerance"**. The tolerances proposed here are confirmed in E13.1/E13.3. Rating extremes must also make sense: a 90-Contact hitter ≈ .300+, a 30-Contact hitter ≈ .200. Measure everything with **E13.1** (`simcli calibrate`).

**Implemented 2026-11-06.** Differences from the scope below:
- **The outcome table is hit type × quality (24 rows).** The zone class applies as a hit multiplier (`bip.zones`) instead of a third table dimension (120 rows). Every row is validated at load: all present, each probability in [0, 1], and each row summing to at most 1.
- **Quality buckets** come from the contact score (plus Power vs Movement) cut at `bip.quality.thresholds`. `events.Quality` now has weak/topped/under/flare/solid/barrel (`medium` dropped), and the contract files were regenerated.
- **Zone names:** routine infield zones (`third_base`, `shortstop`, `pitcher`, `second_base`, `first_base`) were added beside the story's list. Home-run zones are `left_field`/`center`/`right_field`/`upper_deck`. A test checks the zone tables are total and consistent with the spray sign.
- **No fielder's-choice result:** a force at second is an `out` (kind `force`) with the batter safe at first. Reached on error moves every runner up one base, and the runs are unearned.
- **Fixed draws per ball in play:** 7 batted-ball, 3 fielding and 4 running rolls.
- **Calibration** (the same 2,000-game smoke test): BA .245, OBP .318, SLG .412, BABIP .291, HR/PA 3.24%, 4.42 runs/team/game, 0.56 errors/game, GIDP 9.1% of opportunities.
  - Extremes: 90 Contact hits .357 and 30 Contact hits .200.
  - Power 90 HR/PA is 6.57% vs 1.94% for Power 30 (3.4×).
  - The 10,000-game invariant run with the real models passes.

## Scope

- [x] Package `internal/engine/bip` with `TableResolver` implementing `engine.BIPResolver`:
  ```go
  func (r *TableResolver) ResolveBIP(v engine.PlayView, c engine.ContactInfo, streams engine.Streams) engine.PlayOutcome
  // PlayOutcome: BattedBall{EV, LA, Spray, HitType, Quality, Zone}, Result (single|double|triple|hr|out kinds|error|fc),
  //              FielderIDs, Moves []RunnerMove (ordered), Events to emit
  ```
- [x] Steps (each roll uses the `battedball`, `fielding` or `running` stream, §6.6):
  1. **Hit type:** weighted by `bip.hitTypeMix` (E2.10 skeleton: gb .44, ld .21, fb .26, pu .09), shifted by batter `Traits.GroundBallPct`, `Gap` (more liners), pitch kind (sinker → grounders) and `ContactInfo.Quality`.
  2. **Quality bucket:** from `ContactInfo.Quality` plus batter `Power` vs pitcher `Movement`. Barrels are rare (~7% of BIP) and weak or topped contact is common.
  3. **Direction and zone:** pull / center / oppo from `Traits.PullPct` and batting side (a pull for a RHB is negative spray). Map to the infield zones for grounders and the outfield zones for liners and flies.
  4. **Outcome table:** `P(out, single, double, triple, hr, error)` keyed by `hitType × quality × zoneClass` (zoneClass = infield hole / infield routine / OF gap / OF line / OF routine), loaded from `sim.yaml` `bip.outcomes`. HR only for fly balls and line drives with `solid`/`barrel` quality. Park `HitFactor` and `HRFactor` multiply the hit and HR probabilities, renormalized.
  5. **Fielder:** chosen by zone (e.g. `shortstop_hole` → SS, `left_center_gap` → LF or CF by spray), using `Defense` from state. The fielder's `Range` (and `Hands` for grounders) shifts outs ↔ hits slightly via `LogisticAdjust`.
  6. **Errors:** on an otherwise-out ball, error probability from the fielder's `Hands` (fielding error) and `ArmAccuracy` (throwing error on grounders). Target ≈ 0.55 errors/game. The batter reaches. Runs that score because of the error are flagged `Earned: false` in `run_scored` (simple rule; full ER logic in E6.3).
- [x] **Runner advancement rules (MVP, constants in YAML):**
  - Single: runners advance one base. A runner from 2nd scores with p ≈ 0.6 (shifted by `Speed`/`BaseRunning` and zone: higher for OF gaps). A runner from 1st reaches 3rd with p ≈ 0.25.
  - Double: runners from 2nd and 3rd score. A runner from 1st scores with p ≈ 0.4.
  - Triple and HR: everyone scores.
  - Ground out: force outs where forced. **Double play:** with a runner on 1st and < 2 outs, a GB to an infielder becomes a DP with p from the batter's `Speed` and the fielders' `Hands`/`ArmStrength` (target GIDP ≈ 10–12% of opportunities). Otherwise a fielder's choice or a routine out with runners advancing on non-force plays (runner on 3rd scores on a GB with < 2 outs at p ≈ 0.5).
  - Fly out: **sac fly/tag-up.** With a runner on 3rd and < 2 outs, the runner scores with p from depth (deep/warning track high, shallow low) and `BaseRunning`. A runner on 2nd may tag to 3rd on deep flies.
  - Line out: rare doubled-off runner (p ≈ 0.05 with runners on).
  - Pop-up: no advancement.
  - Order the moves so E2.2's third-out rule handles runs correctly.
- [x] Emit events (E2.5 payloads): `ball_in_play` → `fielded` (outs and errors) → `error` (if any) → outcome (`hit` / `home_run` / `out` with kind `ground|fly|line|pop|force|dp` / `sacrifice`) → `runner_advance`* → `run_scored`*.
- [x] `sim.yaml` `bip:` section with the full table and advancement constants, documented inline.

## Out of scope

- EV/LA/spray distributions as the *source* of classification: E2b.1.
- Distance, hang time and fence HR checks: E2b.2.
- Fielder race, diving plays and catch/error by reach: E2b.3.
- Throws, assists, contested advancement and plays at the plate: E2b.4.
- Infield fly rule: E2b.7.
- Bunts: E2b.6.
- Final tuning: E13.2.

## Technical notes

- **Packages / files:** `internal/engine/bip/{table,classify,zones,advance,resolver}.go`, `config/sim.yaml` (`bip:`).
- **Domain names:** `domain.Power`, `domain.Gap`, `domain.Speed`, `domain.BaseRunning`, `domain.Range`, `domain.Hands`, `domain.ArmStrength`, `domain.ArmAccuracy`; `domain.PosP`…`domain.PosRF` for fielders; `Traits.PullPct`, `Traits.GroundBallPct`; `Park.HRFactor`, `Park.HitFactor`.
- **Gotchas:**
  - Validate at load time (E2.10 `Validate`) that every table row's weights are ≥ 0 and not all zero, and that every hitType × quality × zoneClass combination is present.
  - Zone and fielder mapping must be total (every zone has a fielder).
  - Never emit a move to an occupied base without moving that runner first. E2.2 rejects invalid moves, and a rejection here is a bug.
  - Read attributes only through `eff` (as in E2.3).

## Acceptance criteria

- [x] **AC (plan): BA/SLG within tolerance** in an average-rated league (≥ 20k games via E13.1). Proposed tolerances: BA .245 ± .010, SLG .405 ± .020.
- [x] Also reported, with proposed tolerances: OBP .315 ± .012, HR/PA 3.0% ± 0.5, BABIP .290 ± .012, runs/team/game 4.2–4.9, errors/game 0.55 ± 0.15, GIDP 8–14% of opportunities.
- [x] Rating extremes (5,000 PA vs average pitching): a 90-Contact batter hits ≥ .290 and a 30-Contact batter hits ≤ .210. A 90-Power batter's HR/PA is at least 2.5× a 30-Power batter's.
- [x] Rule scenario tests (scripted rolls):
  - A DP with a runner on 1st and 0 outs records 2 outs and clears 1st.
  - A sac fly with a runner on 3rd and 1 out scores the run and records a `sacrifice`.
  - No sac fly with 2 outs.
  - A 2-out ground-out force doesn't score a runner from 3rd.
  - A bases-loaded single scores at least the runner from 3rd.
- [x] Every `ball_in_play` payload has `exitVelo`, `launchAngle`, `spray`, `hitType`, `quality`, `zone` and `fielderId`, consistent with each other: LA in the hit-type range, zone consistent with the spray sign, and the fielder at a position covering that zone.
- [x] The invariant run (E2.2 checker / E2.9) stays green over 10k games with this resolver.
- [x] Deterministic. No I/O imports.

## Test plan

- Unit tests per step (classification, zone→fielder, the advancement table).
- Scripted-roll scenario tests.
- Statistical tests with fixed seeds.
- A calibration report via E13.1, attached to the PR.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
