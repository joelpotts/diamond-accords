# 0005. Seeded RNG with independent streams

- **Status:** Accepted
- **Date:** recorded 2026-11-10 (decided in the plan)
- **Plan refs:** §2 (D5), §6.6, §10.4, §17

## Context

Games must be reproducible: the same seed and setup give the same game, for tests, golden files, replays and crash recovery. With a single random sequence, any new roll (a new hook, an extra check) shifts every roll after it, so one small change reshuffles whole games and breaks every golden file.

## Decision

Each game has a root seed (`uint64`). `internal/engine/rng` derives **named streams** from it (`pitch`, `swing`, `contact`, `battedball`, `fielding`, `running`, `narration`, `hook:<id>`), each a `math/rand/v2` PCG seeded from a hash of the root and the name. Code takes randomness only from its own stream.

## Consequences

- The engine never uses the global RNG or the clock. depguard bans `math/rand` (v1) and forbidigo bans the global `rand/v2` functions in `internal/engine` (`.golangci.yml`).
- Adding or removing a hook only changes that hook's own rolls (its *effects* can still change what follows).
- Determinism is tested: same seed, same events (`internal/engine/determinism_test.go`, golden files in `internal/engine/testdata`). Crash recovery depends on it and fails a game on any mismatch (`determinism_mismatch at seq N`, E3.4).
- Seeds are stored per game (ADR [0010](0010-snapshot-rosters-version-and-seed.md)). SQLite stores the `uint64` bit-cast to `INTEGER`.
- Changing which stream a roll uses is an outcome change and bumps the engine version.

## Alternatives considered

- **One RNG per game:** simplest, but fragile as above.
- **A stream per player or per inning:** finer isolation than needed, with many more streams to name and seed.
