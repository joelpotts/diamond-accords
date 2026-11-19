# E1.2 — Visible rating derivation

| Field | Value |
|---|---|
| **Epic** | E1 — Domain Model & Data Generation |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E1.1 |
| **Blocks** | E1.3, E1.5, E12.6 |
| **Plan refs** | §5.1, §5.2 (Visible ratings), §16 (`config/ratings.yaml`), §19.2 (E1.2) |
| **Area** | backend |
| **Status** | Done |

> **Note (2026-11-05 product decision, README assumption 4):** the implemented derivation is unchanged, but two parts of it now describe things that have no effect in the game. **Stamina** is still derived, yet there is no fatigue, so the UI hides it (E7.5, E12.4); the API still returns it. The **`DH`** overall weights are never used, since there is no DH. Open follow-up for `config/ratings.yaml` (not part of this story): the `P` overall blend still uses `stamina: 0.15` and ignores batting, although pitchers now bat.

## User story

As a viewer, I want each player summarized by a few visible 1–100 ratings (Batting, Power, Running, Fielding, Catching, Pitching, Stamina, Overall) so that I can understand a player at a glance without seeing hidden attributes. As a designer, I want the weights in YAML so that I can tune them without code changes.

## Context

Visible ratings are **derived** from hidden attributes and are also 1–100 (§5.1). They are **display-only**: the engine always uses hidden attributes. The API never exposes hidden attributes to non-admin clients, and visible ratings are what users see (README assumption 2).

Computed by `ratings.Derive(attrs)`, with weights in **`config/ratings.yaml`** (§5.2, §16). The plan's example weights (each set sums to 1):

| Visible | Formula |
|---|---|
| **Batting** | 0.30·Contact + 0.25·Power + 0.20·Eye + 0.15·Gap + 0.10·AvoidK |
| **Power** | 0.80·Power + 0.20·Gap |
| **Running** | 0.50·Speed + 0.30·BaseRunning + 0.20·Stealing |
| **Fielding** | 0.30·Range + 0.20·Reaction + 0.30·Hands + 0.10·ArmStrength + 0.10·ArmAccuracy, **position-weighted** (e.g. SS weights Range higher) |
| **Catching** (C only) | 0.35·Framing + 0.30·Blocking + 0.20·ArmStrength + 0.15·ArmAccuracy |
| **Pitching** | 0.25·Velocity + 0.30·Movement + 0.30·Control + 0.15·best pitch grade |
| **Stamina** | Stamina |
| **Overall** | Position-specific blend |

The plan leaves the Fielding position weights and the Overall blend open. This story proposes defaults in YAML (below) that designers can tune. The weights are config, so their values aren't final, but the structure must support them.

`player_attributes.visible` (a JSON `TEXT` column; §12.1, E1.6) stores the derived values next to the hidden `attrs`, so read endpoints don't have to recompute them.

## Scope

- [ ] `config/ratings.yaml` with this shape:
  ```yaml
  version: 1
  ratings:
    batting:  { Contact: 0.30, Power: 0.25, Eye: 0.20, Gap: 0.15, AvoidK: 0.10 }
    power:    { Power: 0.80, Gap: 0.20 }
    running:  { Speed: 0.50, BaseRunning: 0.30, Stealing: 0.20 }
    catching: { Framing: 0.35, Blocking: 0.30, ArmStrength: 0.20, ArmAccuracy: 0.15 }
    pitching: { Velocity: 0.25, Movement: 0.30, Control: 0.30, $bestPitchGrade: 0.15 }
    stamina:  { Stamina: 1.0 }
  fielding:
    default: { Range: 0.30, Reaction: 0.20, Hands: 0.30, ArmStrength: 0.10, ArmAccuracy: 0.10 }
    byPosition:            # overrides; each must sum to 1
      SS: { Range: 0.40, Reaction: 0.20, Hands: 0.25, ArmStrength: 0.10, ArmAccuracy: 0.05 }
      CF: { Range: 0.45, Reaction: 0.25, Hands: 0.20, ArmStrength: 0.10 }
      1B: { Range: 0.15, Reaction: 0.20, Hands: 0.50, ArmStrength: 0.05, ArmAccuracy: 0.10 }
      # 2B, 3B, LF, RF ... (proposed values)
  overall:                 # position-specific blend of *visible* ratings
    P:  { pitching: 0.70, batting: 0.30 }   # the pitcher bats (no DH)
    C:  { batting: 0.45, catching: 0.40, running: 0.05, power: 0.10 }
    SS: { batting: 0.45, power: 0.10, fielding: 0.35, running: 0.10 }
    # ... every Position
  ```
  `$bestPitchGrade` is a computed input: the max `Grade` across the player's `Pitches`, or 0 or excluded for non-pitchers. Document the special inputs in a comment.
- [ ] `internal/domain/ratings` package:
  ```go
  type Weights struct { /* parsed ratings.yaml */ }
  func LoadWeights(path string) (Weights, error)   // also LoadWeightsFS(fs.FS, path)
  func (w Weights) Validate() error                // keys exist in attr registry, sums == 1 ± 1e-6, all positions covered for overall
  type Visible struct {
      Batting, Power, Running, Fielding, Catching, Pitching, Stamina, Overall int
      FieldingByPos map[domain.Position]int // fielding at each eligible position
  }
  func Derive(w Weights, p domain.Player) Visible
  ```
- [ ] Rounding: compute in float64, round half away from zero, clamp to 1..100.
- [ ] Fielding: computed for each of the player's eligible positions. Scale it by `PositionRating.Proficiency` (proposed: `fielding × (0.5 + 0.5·prof/100)`; document the formula and put the factor in YAML). The headline `Fielding` is the value at the player's primary position, `Positions[0]`.
- [ ] `Catching` is only computed for players with C in `Positions`, and is 0 or omitted otherwise. `Pitching` is only computed for players with a repertoire. JSON uses `omitempty`, so absent ratings are not shown as 0.
- [ ] `Overall` uses the blend for the primary position.
- [ ] Startup validation helper used by `cmd/seed` and `cmd/server`: invalid YAML, unknown attribute keys or sums ≠ 1 fail fast.

## Out of scope

- Admin-only hidden-attribute DTOs and user-facing DTOs: E12.6.
- Rating display UI: E7.5, E12.4.
- Engine use of attributes: the engine never reads visible ratings.

## Technical notes

- **Packages / files:** `internal/domain/ratings/{weights,derive}.go`, `config/ratings.yaml`, `internal/domain/ratings/testdata/`.
- **Gotchas:** `Derive` must be pure and deterministic. Iterate weights in a fixed order, not map order, so float sums are bit-identical across runs. Store the parsed weights as sorted slices. Attribute keys are matched against `domain.AttrByKey` (E1.1). The ratings config version is not part of the engine version hash (§6.3 covers `sim.yaml` only), because visible ratings don't affect simulation.

## Acceptance criteria

- [ ] Unit tests cover each rating: for hand-picked attribute vectors, `Batting`, `Power`, `Running`, `Catching`, `Pitching`, `Stamina` and `Overall` equal hand-computed values from the formulas above.
- [ ] Position-weighted fielding: the same attributes with high Range and low Hands give a higher SS fielding rating than 1B fielding, and a player with lower proficiency at a position gets a lower fielding value there.
- [ ] An all-50 attribute player gets 50 (±1) for every applicable rating. All-100 gives 100 and all-1 gives 1, so clamping and rounding hold at the extremes.
- [ ] `Validate` rejects weights that don't sum to 1, unknown attribute names, and an `overall` map missing a position, each with a clear error naming the offending key.
- [ ] `Pitching` uses the player's best pitch grade. Non-pitchers have no `Pitching` rating, and non-catchers have no `Catching` rating.
- [ ] Changing a weight in `ratings.yaml` changes the output without recompiling (test loads an alternate YAML from `testdata/`).

## Test plan

- Table-driven tests in `internal/domain/ratings`. Load the real `config/ratings.yaml` in a test to catch invalid committed config.
- A property test that every rating is in 1..100 for random valid attribute vectors.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
