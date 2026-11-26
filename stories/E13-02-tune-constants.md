# E13.2 — Tune constants to targets

| Field | Value |
|---|---|
| **Epic** | E13 — Calibration & Balancing |
| **Milestone** | M4 (recurring; first pass as soon as E2.3, E2.4 and E13.1 exist) |
| **Points** | 5 (recurring) |
| **Depends on** | E13.1, E2.3, E2.4, E2.10, E2b.1, E2b.3, E2b.4, E2b.5, E2b.6 |
| **Blocks** | E13.3, E13.4 |
| **Plan refs** | §6.2, §6.3, §6.4, §17, §19.2 (E2.3, E2.4, E13.2), D1 |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** Constants may need a retune after E24.2 and E24.3; the stories tune their own new constants so the league line barely moves.

## User story

As an engine developer, I want the constants in `config/sim.yaml` tuned so that an average league hits every calibration target, with rating extremes producing sensible spreads, so that simulated games read and score like real baseball.

## Context

**Revised 2026-11-12 (implemented, first pass):** how the code differs from the text below.
- **Results:** engine `0.2.0+990c8001d96a` → `0.2.0+2b8d6a3774eb`. Every metric passes at 20,000 games (seed 1 and the CI seed 20260101). What changed and why, and the report, are in [docs/calibration.md](../docs/calibration.md).
- **`--set`** takes a key path with list indexes (`bip.outcomes[16].hr`) and any YAML value (`[0.3, 0.4]`). It edits the file's YAML in memory and then parses it like the file (`simcfg.LoadWithOverrides`), so the version matches the edited file. A wrong value type is reported by the YAML decoder with a line number, not the key. `--sweep` runs without the extremes.
- **Also added to `simcli calibrate`:** `--league-seed` and `--teams` (for the generated-league check), and `--workers 0` = all CPUs (E13.3).
- **The generated league doesn't pass, and the doc explains why:** depending on the league seed a 30-team generated league scores 4.5 to 5.3 runs per team per game. League seed 1, the one `cmd/seed --seed 1` builds, is at 5.3. One pitcher per team decides most of it. That's generation, not the constants.
- **Test changes from the retune:** the extra-innings golden game is now seed 7 (seed 12 stopped going to extras), and `TestRollsReadModifiers` (everyone at Contact 1) skips games that reach the 50-inning test cap, since nobody can score in them now. `TestCalibrationSmoke`'s double-play rate (8–14%) limited how far `doublePlay.base` could go: it's 8.1%.
- **E2.3 and E2.4 ACs:** K% 21.8 and BB% 8.4 (±2 pts), BA .246 and SLG .407 (within tolerance), in the docs' report. There are no PRs to link: this checkout isn't a git repository.

**§6.3.** Probabilities are built with a logistic adjustment, `p = sigmoid(logit(base) + k·(batter − pitcher)/50)`, plus Log5 for matchups, normal or truncated-normal samplers for EV, LA and spray, and weighted choice. **All tunable constants (base rates, k factors, SDs) live in `config/sim.yaml` and are part of the engine version hash.** Changing them changes `engine_version`. Golden files (E2.9) will then diff, and they are updated on purpose with `-update`.

The pitch pipeline (§6.2) and where each step's constants have the most effect:

| Step | Main constants | Mostly drives |
|---|---|---|
| Pitch execution: location = intent + noise(Control) (no fatigue) | zone-rate base, control noise SD | BB%, pitches/PA |
| Batter decision: swing = f(in-zone, Eye, count) | swing base in and out of zone, Eye k | BB%, K%, pitches/PA |
| Contact = f(Contact vs Movement+Velocity+Grade) | contact base, k factor | K%, extremes spread |
| Foul share (≈ 40–50% of contact, more for AvoidK on 2 strikes) | foul base, AvoidK k | pitches/PA, K% |
| BIP outcome (E2.4 table, later E2b physics-lite) | hit-type mix, zone/quality → hit probabilities, HR share | BABIP, BA, SLG, HR/PA |
| Errors (Hands, ArmAccuracy) | error base | errors/game |
| Emergent | — | runs/team/game, pitches/game |

**Targets (§17)**, with the tolerances from E13.1's `config/calibration.yaml`:
- BA ≈ .245
- OBP ≈ .315
- SLG ≈ .405
- K% ≈ 22%
- BB% ≈ 8.5%
- HR/PA ≈ 3%
- BABIP ≈ .290
- runs/team/game 4.4–4.7
- pitches/PA ≈ 3.9
- errors/game ≈ 0.55
- about 290–300 pitches/game
- rating extremes: a 90-Contact hitter ≈ .300+, a 30-Contact hitter ≈ .200.

The tool is `simcli calibrate --games 20000` ([E13.1](E13-01-calibration-harness.md)).

**This story is recurring.** Do the first pass when the MVP engine works (E2.3, E2.4). Re-run it whenever something shifts the distributions:
- E2b.1–E2b.4: the physics-lite BIP replaces the lookup table;
- E2b.5–E2b.6: steals, wild pitches and bunts change run scoring;
- E10.3: wind;
- E10.4/E10.6: flavor events (hindrances and boons hit both teams, so check run scoring rather than balance);
- E9.6: the first batch of catalog abilities;
- E9.3: the starter abilities, when they are enabled in the season defaults.

Each re-run is a new instance of this story or a sub-task.

## Scope

- [x] Add `--set key=value` (repeatable) to `simcli calibrate`. It overrides individual `sim.yaml` keys in memory for fast iteration without editing the file. Overridden keys are listed in the report header and in the JSON (`overrides`).
- [x] Optional helper `simcli calibrate --sweep key=from:to:step` that runs a short batch (default 2k games) per value and prints one row per value with the key metrics. This makes it easy to find a base rate by bisection.
- [x] Tune in dependency order, re-running after each stage:
  1. pitch-level (zone, swing, contact, foul) to K%, BB% and pitches/PA;
  2. BIP to BABIP, BA, SLG and HR/PA;
  3. errors to errors/game;
  4. check that the emergent runs/team/game and pitches/game fall in range, adjusting BIP extra-base share or advancement if not;
  5. tune k factors until the 90 and 30 Contact extremes hit their marks without breaking league averages.
- [x] Commit the tuned `config/sim.yaml`, regenerate golden files with `-update`, and record the new engine version.
- [x] Add `docs/calibration.md`. It holds a short changelog of each tuning pass (date, engine version, what changed and why) and the latest 20k-game report table pasted in. It also gives a "how to tune" section covering the order above and the main knobs per metric.
- [x] Run a secondary check with `--league generated` (normal generated league from E1.3). League averages should stay within tolerance, or the doc should explain any deviation.

## Out of scope

- Building the harness: E13.1. CI enforcement: E13.3.
- Balancing individual abilities: E13.4 identifies outliers, and ability YAML changes are separate.
- Changing the targets themselves. That is a product decision: edit `config/calibration.yaml` with rationale in the doc.
- Automatic optimisers (for example Bayesian optimisation). They might be added later and are not required.

## Technical notes

- **Packages / files:** `config/sim.yaml`, `cmd/simcli/calibrate.go` (`--set`, `--sweep`), `internal/engine/prob` (only if a constant is hard-coded and needs to move into config), `docs/calibration.md`, golden files under `internal/engine/**/testdata`.
- **Config:** add every constant touched to `sim.yaml` with a comment saying which metric it mainly drives. No magic numbers in code (E2.10).
- **Gotchas:**
  - The engine version hash changes with any `sim.yaml` edit. Golden and determinism tests must be regenerated in the same PR, and the PR description must state why they changed.
  - `--set` must use the same parsing path as the file, so the hash computed for an override run matches what the file would produce.
  - Avoid over-fitting at 2k games. Confirm the final values at 20k games.

## Acceptance criteria

- [x] `simcli calibrate --games 20000 --league avg` with the committed `sim.yaml` reports **PASS for every §17 metric** at the E13.1 fail tolerances, including runs/team/game in 4.4–4.7 (± its tolerance) and 290–300 pitches/game.
- [x] Extremes: the 90-Contact test hitter's BA is ≥ .300 and the 30-Contact hitter's BA is ≤ .200 (fail bands from E13.1).
- [x] The E2.3 AC (K% and BB% within ±2 pts) and the E2.4 AC (BA and SLG within tolerance) are demonstrably met. Link the report in those stories' PRs.
- [x] `--set` overrides apply, are shown in the report header and JSON, and change the reported sim config hash.
- [x] `docs/calibration.md` contains the changelog entry and the 20k-game report for the committed engine version.
- [x] Determinism and golden tests pass after regeneration. Invariant tests (E2.9) pass over 10k games.

## Test plan

- Unit: `--set` parsing (types, unknown key errors out, nested keys) and the override hash changing.
- Run `make calibrate` (20k) and attach the output to the PR.
- Run the E2.9 harness (determinism over 100 seeds, invariants over 10k games) after tuning.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
