# E1.3 — Player generator

| Field | Value |
|---|---|
| **Epic** | E1 — Domain Model & Data Generation |
| **Milestone** | M1 |
| **Points** | 5 |
| **Depends on** | E1.1, E1.2 |
| **Blocks** | E1.4, E1.5, E2.8, E2.9, E13.1, E9.3 |
| **Plan refs** | §5.1, §5.2, §3 (gofakeit), §16 (`content/names/`), §17 (calibration: average-rated league, rating extremes), §19.2 (E1.3) |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-05 (product decision): fully random generation, one position per player.** Generated players are *not* tuned to a role: no archetypes, nobody made better at a position. This overrides anything below that conflicts with it. As implemented in `internal/domain/gen`:
> - Every player draws every attribute from the same distribution: `N(50, 12)` (platoon `N(0, 5)`), clamped. Pitchers and fielders are statistically identical.
> - Each player has exactly one position (requested, or random from C–RF) with proficiency `N(50, 15)`. Lineups are fixed, so there are no secondary positions. Pitchers play P. There is no DH.
> - Bats and throws are random by configured ratios, with no positional constraints.
> - Repertoire: 2–5 pitches, one fastball first (velocity reference, `VeloOff` 0), random distinct secondaries (Knuckle included), random usage and `N(50, 12)` grades.
> - Traits vary randomly around fixed base values. `ModeAllAverage`, `ModeSpread` and `Overrides` remain for calibration and tests.
> - ACs that still apply: determinism, values in range and `Validate` passing, handedness ratios, exactly one fastball, usage summing to 1, All-average and overrides. Added AC: pitchers and fielders have the same attribute means (guard test `TestNoRoleBasedStats`).

> **Revised 2026-11-19 (planned): lore-aligned names, [E1.7](E1-07-lore-aligned-generation.md).** E1.7 replaces the contents of `content/names/first.txt`, `last.txt` and `nicknames.txt` with names that follow [lore.md](../lore.md) §8.2, and raises `NicknameRate` from 0.10 to 0.30. Names keep their own `"names"` stream, so no rating, position or ability changes for a seed.

> **Revised 2026-11-26 (planned, M5):** M5 (E19.4) lets a player's positions, handedness (`bats: S`) and pitches change between seasons through offseason items; `gen` gains `Repertoire`, `SecondaryKinds` and `VeloOff` exports with no change to generated draws.

## User story

As a league creator, I want a seeded generator that produces fully random players (random attributes, positions, handedness and pitch repertoires, none tuned to a role) so that every generated league is a fresh, unpredictable mix.

## Context

- Attributes are 1–100 with **50 = league average** (§5.1). The generator should draw from **normal distributions around 50**, shaped by archetypes (§19.2 E1.3).
- Domain types come from E1.1: `Player`, `Attributes` (registry-driven), `PitchType{Kind, Grade, Usage, VeloOff}`, `Traits` (pull%, groundball%, aggressiveness), `PositionRating`, `Hand`.
- Names come from `brianvoe/gofakeit/v7` (§3) or word lists in `content/names/*.txt` (§16). Prefer the word lists, seeded through our own RNG, so names are deterministic for a seed and independent of the gofakeit version. gofakeit can still be used to bootstrap the lists.
- **Determinism:** the same generator seed must produce the same players byte-for-byte. Use `math/rand/v2` with `rand.NewPCG(seed1, seed2)`. Never use the global RNG (E0.3 lint). If E2.1 has landed, derive sub-streams with `rng.New(seed).Stream("gen:players")`. Otherwise use a local PCG and switch later. Generation is not engine code, but the same rules apply.
- Calibration (§17, E13.1) needs two kinds of league: an **average-rated league**, and leagues with **rating extremes** (e.g. a 90-Contact hitter should hit about .300+, and a 30-Contact hitter about .200). The generator must support both through options.

**Pitch kinds (§5.2):** FourSeam, Sinker, Cutter, Slider, Curve, Changeup, Splitter, Knuckle. `VeloOff` is mph relative to the fastball (e.g. −8 for a changeup).

## Scope

- [ ] Package `internal/domain/gen` (generation lives next to domain; not engine):
  ```go
  type Options struct {
      Seed         uint64
      Archetype    string          // "" = pick by weights
      Position     domain.Position // optional target position
      Mode         Mode            // Normal | AllAverage (every attr = 50, for calibration) | Spread
      Overrides    map[string]int  // force attrs, e.g. {"Contact": 90} for extremes tests
  }
  func NewPlayerGenerator(seed uint64, cfg Config) *PlayerGenerator
  func (g *PlayerGenerator) Player(opts Options) domain.Player
  ```
- [ ] Archetype table (Go table or `config/generator.yaml`; YAML preferred if cheap). Each archetype has per-attribute mean shifts and SDs, plus eligible positions, traits and a selection weight. Minimum set:

  | Archetype | Highlights (mean shift from 50) | Positions |
  |---|---|---|
  | Power hitter | Power +18, Gap +8, Contact −5, AvoidK −8, Speed −8 | 1B, LF, RF, DH |
  | Contact SS | Contact +12, AvoidK +10, Range +12, Hands +10, Power −10 | SS, 2B |
  | Speed CF | Speed +20, Range +15, Stealing +15, Power −8 | CF, LF, RF |
  | Defensive C | Framing +15, Blocking +15, ArmStrength +8, Contact −8, Speed −15 | C |
  | Balanced regular | small ±5 noise | any |
  | Utility | Positions ≥ 3, average | IF/OF |
  | Ace SP | Velocity +12, Movement +15, Control +12, Stamina +20 | P |
  | Rotation SP | Stamina +15, others +0..5 | P |
  | Power reliever | Velocity +18, Movement +10, Control −5, Stamina −30 | P |
  | Control reliever | Control +15, Velocity −5, Stamina −25 | P |

- [ ] Attribute sampling: `round(N(50 + shift, sd))` with a default SD of about 12, clamped to the registry range. Platoon attributes `VsLHP`/`VsRHP` use `N(0, 5)` clamped to −15..+15. Consistency, Durability and Leadership use plain `N(50, 12)`.
- [ ] Pitchers get pitching attributes from the archetype. Position players get pitching attributes drawn low (`N(20, 8)`) and vice versa: hitting for pitchers is low, but irrelevant with universal DH. This keeps every attribute populated.
- [ ] Repertoire:
  - Every pitcher has exactly one primary fastball (FourSeam 70% / Sinker 30%, `VeloOff` 0).
  - Starters get 3–5 pitches in total and relievers 2–3.
  - Secondary pitches come from weighted kinds (Slider, Curve, Changeup, Cutter, Splitter, with Knuckle ≤ 1% and only as a sole primary for a rare knuckleballer).
  - `Grade ~ N(50 + archetype shift, 12)`, `Usage` normalized so the pitches sum to 1 with the fastball heaviest.
  - Typical `VeloOff`: Cutter −3, Slider −7, Splitter −7, Changeup −8, Curve −12, with ±1.5 noise.
- [ ] Handedness ratios (proposed defaults, configurable): Bats R 60% / L 30% / S 10%. Throws R 72% / L 28%. Catchers, SS, 2B and 3B always throw R. Pitchers throw L 28%.
- [ ] Traits: `PullPct`, `GroundBallPct` and `Aggressiveness` correlated with the archetype (power → pull, fly-ball tendency).
- [ ] Positions: primary position from the archetype with proficiency `N(70, 10)`, plus 0–2 secondary positions with lower proficiency. Pitchers have only P.
- [ ] Names: first and last from `content/names/first.txt` / `last.txt`, with an optional nickname (~10%) from `content/names/nicknames.txt`. Player IDs are deterministic: `p_<n>` from a counter, or a hash of seed and index.
- [ ] `Condition` starts at `{Fatigue: 0, Morale: 50}`. Abilities stay empty (E9.x assigns them).
- [ ] A distribution report helper, `gen.Summarize([]domain.Player) Report` (mean, SD, min and max per attribute, plus handedness and archetype counts), used by tests and printable from `cmd/seed --dry-run` (E1.5).

## Out of scope

- Team assembly (rosters, lineups, rotation, bullpen, parks): E1.4.
- Writing to the DB: E1.5.
- Ability assignment: E9.3.
- Aging and progression: out of v1 (README assumption 3).

## Technical notes

- **Packages / files:** `internal/domain/gen/{player,archetypes,repertoire,names}.go`, `content/names/*.txt`, optionally `config/generator.yaml`.
- **Gotchas:**
  - Determinism: always draw the same number of random values in the same order, regardless of branches. Otherwise a small change cascades into every later player. Using a separate sub-stream per player (seeded from `hash(seed, index)`) limits that cascade. Recommended.
  - Never iterate Go maps while drawing random numbers. Iterate `domain.AllAttrs()` (registry order).
  - Clamping truncates the tails. With SD 12 and shifts of about 20, means stay close to target, but verify with the report.

## Acceptance criteria

- [ ] **Determinism:** generating 1,000 players twice with the same seed produces identical JSON. A different seed produces a different set.
- [ ] **League-wide distributions** (sample of 780 players = 30 × 26, normal mode, archetype weights as configured):
  - every non-platoon attribute has its mean over *relevant* players (hitting attributes over position players, pitching attributes over pitchers) within 50 ± 4 and an SD between 8 and 18
  - platoon attributes have mean 0 ± 1.5 and stay within −15..+15
  - every value is within its registry range
- [ ] **Handedness ratios** within ±4 points of the configured ratios over 2,000 players. No left-throwing C, SS, 2B or 3B.
- [ ] **Repertoire:** every pitcher has exactly one fastball, starters have 3–5 pitches and relievers 2–3, usage sums to 1 ± 1e-9, and the fastball has the highest usage.
- [ ] **Archetypes are distinguishable:** the mean Power of "Power hitter" exceeds the mean Power of "Contact SS" by at least 20, and "Ace SP" mean Stamina exceeds "Power reliever" mean Stamina by at least 35.
- [ ] `Mode: AllAverage` yields every attribute = 50 (platoon 0) and every pitch grade 50. `Overrides` force exact values.
- [ ] Each generated player passes `domain.Player.Validate()` (E1.1).

## Test plan

- Unit tests in `internal/domain/gen` for the ACs above, using `gen.Summarize`.
- Golden file `testdata/players_seed42.golden.json` (first 10 players for seed 42) with a `-update` flag, so changes to generation are deliberate.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
