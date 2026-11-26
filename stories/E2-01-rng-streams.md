# E2.1 — RNG streams

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 2 |
| **Depends on** | E0.1 |
| **Blocks** | E2.2, E2.3, E2.4, E2.9, E4.3, E8.1, E2b.1, E3.1, E11.2, E11.3 |
| **Plan refs** | §6.6, §3 (Randomness), §1 (Deterministic), D5, §17 (Determinism) |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** A new named stream, `form`, for daily form offsets (E24.3).

## User story

As an engine developer, I want named, independently seeded random streams derived from one game seed so that the same seed always reproduces the same game, and adding or removing a subsystem or hook only changes that subsystem's own rolls.

## Context

**Determinism is a core non-functional goal (§1):** the same seed, rosters and engine version must produce an identical game. Replays, crash recovery by fast-forward (E3.4), golden tests (E2.9) and reproducible calibration all rely on it.

**D5:** seeded RNG with **independent streams** (per subsystem or hook) using `math/rand/v2` PCG. Never use the global RNG inside the engine (§3). The E0.3 lint forbids `math/rand` v1 and top-level `rand.*` functions in `internal/engine`.

Plan sketch (§6.6):

```go
type RNG struct{ root uint64 }
func (r RNG) Stream(name string) *rand.Rand // PCG seeded with hash(root, name)
```

Stream names: `pitch`, `swing`, `contact`, `battedball`, `fielding`, `running`, `chaos`, `narration`, `hook:<hookID>`. `chaos` drives the random attempt rolls (does a runner try to steal, does the pitcher throw over, does the batter bunt; E2b.5, E2b.6). There is no `manager` stream: there is no manager AI (README assumption 4). Each hook gets its own stream, so adding or removing a hook only changes its own rolls (its *effects* can still legitimately change outcomes downstream).

> **Implementation note (plan gap):** with the plan's value-receiver sketch, calling `Stream("pitch")` twice would return two generators that both start from the beginning of the sequence, so the same numbers would repeat. The implementation must **memoize**: one `*rand.Rand` per name for the lifetime of a game, owned by a `*RNG`. Keep the `Stream(name)` signature.

The narration stream lives *outside* the engine (§9.1: the narrator owns its own `narration` stream). The narrator gets its stream from the same derivation (`rng.New(seed).Stream("narration")`) so it is reproducible, but it must not share an instance with the engine.

**Implemented 2026-11-06.** Differences from the scope below:
- **`Hash64(root uint64, parts ...string) uint64`.** Go has no `string|uint64` variadic, and every planned use is a parent seed plus string labels (`Hash64(seasonSeed, gameID)`). Labels are mixed in one at a time: `h = SplitMix64(root)`, then `h = SplitMix64(h ^ FNV1a64(part))` for each part. This is frozen with a golden value.
- **`SplitMix64` and `FNV1a64` are exported.** `internal/domain/gen` now uses them instead of its private copies. The generator's own formula is unchanged, and its golden files pass untouched.
- **FNV-1a is inline** (zero allocations, checked against `hash/fnv` in a test), so the package imports only `math/rand/v2`. A test parses the package's imports to enforce that.
- **go.mod pins `toolchain go1.27.3`.** `go 1.23.0` stays the minimum language version.
- **Benchmark:** `Stream` lookup takes about 7 ns with 0 allocations.

## Scope

- [x] Package `internal/engine/rng`:
  ```go
  type RNG struct { root uint64; streams map[string]*rand.Rand }
  func New(root uint64) *RNG
  func (r *RNG) Stream(name string) *rand.Rand // memoized; PCG(seed1, seed2) from hash(root, name)
  func (r *RNG) Root() uint64
  func DeriveSeed(root uint64, name string) (uint64, uint64) // exported for tests/tools (league seeds, generator)
  // Well-known stream names as constants:
  const (Pitch = "pitch"; Swing = "swing"; Contact = "contact"; BattedBall = "battedball";
         Fielding = "fielding"; Running = "running"; Chaos = "chaos"; Narration = "narration")
  func HookStream(hookID string) string // "hook:" + hookID
  ```
- [x] Seed derivation: `h := fnv1a64(name)`, then `seed1 := splitmix64(root ^ h)` and `seed2 := splitmix64(seed1 ^ 0x9E3779B97F4A7C15)`. Document the algorithm in a comment and freeze it, because changing it changes every game. `rand.NewPCG(seed1, seed2)` → `rand.New(src)`.
- [x] Also provide `rng.Hash64(parts ...string|uint64)`, or a similar helper, for the other seed derivations in the plan: per-game seeds `seed = hash(seasonSeed, gameID)` (§13.2, E11.3) and generator sub-streams (E1.3/E1.4). It's the same function family, so all seed math lives in one place.
- [x] Concurrency contract (documented): an `*RNG` belongs to one game and is **not** goroutine-safe. Don't add a mutex. Each game runs on one goroutine (§10.5).
- [x] No serialization of RNG state: crash recovery replays from the seed (§10.4).

## Out of scope

- Probability helpers (logistic, samplers, weighted choice): E2.10.
- Hook stream wiring: E8.1 (it uses `HookStream(id)`).
- Narration stream usage: E4.3.
- Season and game seed generation: E11.3 (it uses `Hash64`).

## Technical notes

- **Packages / files:** `internal/engine/rng/rng.go`, `rng_test.go`.
- **Gotchas:**
  - `math/rand/v2` documents the PCG *source* algorithm as fixed, but the derived methods (`IntN`, `Float64`, `NormFloat64`) are standard library code that could change between Go releases. Pin the Go toolchain in `go.mod` (`toolchain` directive). The E2.9 golden files will catch any drift. Consider including the Go version in the engine version string (E2.10).
  - Never draw from a stream in a branch that depends on map iteration order.
  - Stream names are part of the determinism contract. Renaming a stream changes outcomes, which needs a deliberate golden update.

## Acceptance criteria

- [x] **Same seed ⇒ same sequences:** for 100 roots × each well-known stream name, two independent `New(root)` instances yield identical first 1,000 `Uint64()` values.
- [x] **Streams independent:** for a fixed root, drawing 10,000 values from `pitch` does not change the values subsequently drawn from `swing` (compared against a fresh RNG where only `swing` is drawn). Adding a new `hook:x` stream does not change any other stream's values.
- [x] **Memoization:** `r.Stream("pitch") == r.Stream("pitch")` (same pointer), and successive draws continue the sequence rather than restarting.
- [x] **Different names and roots differ:** the first values of `pitch` vs `swing` for the same root, and `pitch` for roots 1 vs 2, are different (and no collisions across all well-known names for 10,000 roots).
- [x] **Frozen derivation:** a golden test pins `DeriveSeed(42, "pitch")` and the first 5 `Uint64()` of `New(42).Stream("pitch")`, so any accidental change to the algorithm fails.
- [x] Rough uniformity sanity check: the mean of 100k `Float64()` draws is 0.5 ± 0.005 (guards against a broken seed mix such as all zeros).
- [x] The package imports only `math/rand/v2`, `hash/fnv` (or inline FNV) and nothing else that does I/O (lint passes).

## Test plan

- Unit tests and golden constants in `rng_test.go`. A benchmark for `Stream` lookup (map access should be negligible).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
