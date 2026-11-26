# E2.10 — Probability toolkit & `sim.yaml` config *(added)*

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E0.1 |
| **Blocks** | E2.2, E2.3, E2.4, E2.8, E13.1, E13.2, E2b.1, E2b.2, E8.2 |
| **Plan refs** | §6.3, §6.1 (`Setup.Version`), §16 (`internal/engine/prob`, `config/sim.yaml`), §17 (Calibration), D1, D10 |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** `sim.yaml` gains `pressure:`, `form:` and `pitch.rattle`, and loses `pitch.composureK` (E24.1–E24.3).

## User story

As an engine developer, I want a small, well-tested probability toolkit and a single versioned YAML file of tunable constants so that every model (pitch, contact, batted ball, random chaos) is written the same way, league averages can be tuned without code changes, and any change to the constants changes the recorded engine version.

## Context

The plan's §6.3 lists the toolkit (`internal/engine/prob`):

- **Logistic adjustments:** convert rating differences into probability shifts:
  `p = sigmoid(logit(base) + k·(batter − pitcher)/50)`.
  This keeps probabilities in (0,1) and makes league averages tunable via `base`. With batter = pitcher = 50 (average league), `p = base`. This property is what makes calibration work (§17).
- **Log5** (Bill James), for matchup-level rates when needed:
  `p = (B·P/L) / (B·P/L + (1−B)(1−P)/(1−L))`
- **Normal / truncated normal** samplers for exit velocity, launch angle and spray.
- **Weighted choice** utility (pitch selection, narration).
- **All tunable constants** (base rates, k factors, SDs) live in **`config/sim.yaml`** and are **part of the engine version hash**.

The engine version is stored per game (`Setup.Version`, `games.engine_version`, D10). The same seed, rosters and engine version must produce the same game. Changing a constant must therefore change the version string, or replays would silently diverge.

**Engine purity:** `internal/engine/**` must not do I/O. **Parsing `sim.yaml` happens outside the engine.** A loader in `internal/config/simcfg` (allowed to read files) produces a plain Go struct `engine.Constants` (or `prob`-free `simconfig.Constants` that the engine imports), and it is passed into `engine.Setup`. The engine only ever sees the parsed struct.

**Implemented 2026-11-06.** Differences from the scope below:
- **The Log5 example AC was off.** `Log5(.300, .250, .260)` is **.2891** (x = .288462, y = .709459), not .288 ± .001. The test pins the exact value.
- **`engine.Version(c)` lives in `internal/engine`**, next to `CodeVersion`, with no `simcfg.Version`. Callers use `engine.Version(simcfg.Load(...))`. The Go version is not in the string: go.mod pins `toolchain go1.27.3` instead, and the E2.9 golden games catch stdlib drift. The canonical form is `encoding/json` of the struct (fixed field order, shortest round-trip floats). Current version: `0.1.0+bfab701b2cec`.
- **The loader reports unknown *and missing* keys by full path** (`pitch.zoneRate.kStuff: unknown key`, `pitch.swingInZone.kEye: missing`) before decoding, because a missing `k` would otherwise silently be 0. YAML library: `go.yaml.in/yaml/v3`, the maintained successor of `gopkg.in/yaml.v3`.
- **All-zero weights:** `WeightedIndex` returns -1 without drawing. `WeightedChoice` panics, because that is a config or programming error that `Validate` rules out.
- **No SD check yet:** no constant is an SD yet, so the check arrives with E2b.1/E2b.2's fields.
- **Minimal `engine.Setup{GameID, Seed, Version, Constants}` and `engine.New`**, which validates the constants and returns `ErrVersionMismatch`. E2.2 adds the teams, park, rules and simulation.
- **`GET /api/v1/version`** returns `{"engineVersion": ...}` from `cmd/server` directly (E0.7's router doesn't exist yet). The server also fails fast on a bad `sim.yaml`.
- **`TestEngineIsPure`** (`internal/engine/purity_test.go`) checks every non-test file under `internal/engine` against a denylist (os, io, net, time, log, `math/rand` v1, store, config, ...), ahead of E0.3's lint.
- Rain removed 2026-11-06 (no rain in the game for now): season-level event config (E10.5) has no rain probabilities.

## Scope

- [x] `internal/engine/prob` (pure; imports only `math`, `math/rand/v2`):
  ```go
  func Sigmoid(x float64) float64
  func Logit(p float64) float64                       // p clamped to [eps, 1-eps], eps=1e-9
  func LogisticAdjust(base, k, diff float64) float64  // sigmoid(logit(base) + k*diff/50)
  func Log5(b, p, league float64) float64
  func Bernoulli(r *rand.Rand, p float64) bool        // exactly one Float64() draw
  func Normal(r *rand.Rand, mu, sd float64) float64   // NormFloat64
  func TruncNormal(r *rand.Rand, mu, sd, lo, hi float64) float64
  func WeightedIndex(r *rand.Rand, weights []float64) int  // panics/returns -1 on all-zero; document
  func WeightedChoice[T any](r *rand.Rand, items []T, weight func(T) float64) T
  func Clamp(x, lo, hi float64) float64
  ```
- [x] `TruncNormal`: rejection sampling with a fixed cap of 32 attempts. After the cap, clamp the last draw. That keeps the result deterministic and bounded. Document that the number of draws varies, which is fine because it's deterministic for a given seed.
- [x] `WeightedIndex`: a single `Float64()` draw, linear scan over the cumulative sum. It ignores negative weights (treated as 0) and has a documented behavior for an all-zero list (return an error variant, or index 0, and fail lint/tests in callers).
- [x] `config/sim.yaml`, a versioned file of constants with sections that later stories fill in. Initial skeleton with documented keys (values are starting guesses; tuned in E13.2):
  ```yaml
  version: 1
  pitch:        # E2.3
    zoneRate: { base: 0.48, kControl: 0.6 }
    swingInZone: { base: 0.66, kEye: 0.3 }
    swingOutZone: { base: 0.30, kEye: -0.6 }
    contactInZone: { base: 0.85, kContact: 0.7 }
    contactOutZone: { base: 0.60, kContact: 0.7 }
    foulShare: { base: 0.45, twoStrikeAvoidKBonus: 0.08 }
    hbpPerPitch: 0.003
    framingBorderlineShift: 0.05
    platoonK: 0.5
  bip:          # E2.4
    hitTypeMix: { gb: 0.44, ld: 0.21, fb: 0.26, pu: 0.09 }
    # outcome tables per hitType × quality × zoneClass ...
  # no fatigue: or manager: sections (README assumption 4).
  # chaos: (random steal/pickoff/bunt attempt odds) is added by E2b.5 and E2b.6.
  ```
- [x] Loader `internal/config/simcfg`:
  ```go
  func Load(path string) (engine.Constants, error)       // strict: unknown keys = error (yaml.v3 KnownFields)
  func LoadFS(fsys fs.FS, path string) (engine.Constants, error)
  func (c Constants) Validate() error                    // probabilities in (0,1), SDs > 0, weights ≥ 0 and not all 0
  ```
  It uses `gopkg.in/yaml.v3` (§3). The path comes from `SIM_CONFIG_PATH` (E0.4, default `config/sim.yaml`).
- [x] **Engine version string:**
  ```go
  const CodeVersion = "0.1.0"   // bump on behavior-changing code changes
  func Version(c Constants) string // CodeVersion + "+" + first 12 hex of sha256(canonical(c))
  ```
  `canonical(c)` is deterministic JSON of the parsed struct with fixed field order and floats formatted with `strconv.FormatFloat(f, 'g', -1, 64)`. Hashing the parsed struct rather than the raw file means comments and whitespace don't change the version, but any value does. Optionally include `runtime.Version()` (see the E2.1 gotcha). If you do, document it.
- [x] `engine.Setup.Version` is filled in by callers (runner, simcli) via `simcfg.Version(c)`. `engine.New` recomputes the hash from `Setup.Constants` and returns an error if it doesn't match `Setup.Version`. This guards against mismatched replays.
- [x] Expose the version at `GET /api/v1/version` (E0.7 route) once the server loads the config. This is a one-line wiring.

## Out of scope

- Using these constants in models: E2.3, E2.4.
- Tuning values to targets: E13.2. Calibration report: E13.1.
- Batted-ball physics constants: E2b.1, E2b.2. They add sections to `sim.yaml` later.
- Season-level event probabilities (flavor events etc.): E10.5. These are season config, not `sim.yaml`.

## Technical notes

- **Packages / files:** `internal/engine/prob/*.go`, `internal/engine/constants.go` (the `Constants` struct, pure), `internal/config/simcfg/load.go`, `config/sim.yaml`.
- **Interfaces / types:** each model's constants are a nested struct (`PitchConstants`, `BIPConstants`, …). Logistic terms use a shared `type Logistic struct { Base float64; K map[string]float64 }`, or explicit fields. Prefer explicit fields for type safety.
- **Gotchas:**
  - `LogisticAdjust` diff convention: `diff = offenseRating − defenseRating` on the 1–100 scale, divided by 50, so a ±50 gap is ±1 unit of `k`. Document the sign for each use.
  - Numerical stability: `Logit(0)` would be −∞. Clamp.
  - Don't let `WeightedChoice` iterate a map. Callers pass slices in a stable order.

## Acceptance criteria

- [x] `LogisticAdjust(base, k, 0) == base` (within 1e-12) for base in {0.01, 0.2, 0.5, 0.9} and any k. The result is strictly increasing in `diff` for k > 0 and always within (0,1), including for |diff| = 99 and k = 5.
- [x] `Log5(L, L, L) == L`. `Log5(b, L, L) == b`. Known example: `Log5(.300, .250, .260)` ≈ `.288` (±.001).
- [x] `TruncNormal` never returns a value outside [lo, hi] over 1e6 draws. Its mean and SD for (mu=0, sd=1, lo=−10, hi=10) are within 0.01 of 0 and 1.
- [x] `WeightedIndex` frequencies over 1e6 draws match the weights within 0.5 percentage points, and zero-weight items are never chosen.
- [x] Every sampler is deterministic: the same `*rand.Rand` seed gives the same outputs.
- [x] `simcfg.Load` on the committed `config/sim.yaml` succeeds and validates. An unknown key, a probability of 1.2 or a negative SD each fails with an error naming the key path.
- [x] `Version(c)` is stable across runs and machines for the same values (golden string in a test). Changing any single constant changes it, and reformatting the YAML (comments, key order) does not.
- [x] `engine.New` with a `Setup.Version` that doesn't match its constants returns an error.
- [x] `internal/engine/prob` and `internal/engine` import no I/O packages (lint passes). Only `internal/config/simcfg` reads the file.

## Test plan

- Table and statistical tests in `prob_test.go` (fixed seeds, so they are not flaky).
- Loader tests with `testdata/*.yaml` (valid, unknown key, invalid range).
- Version golden test.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
