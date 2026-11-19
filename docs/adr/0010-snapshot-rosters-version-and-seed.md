# 0010. Snapshot rosters, record engine version and seed

- **Status:** Accepted
- **Date:** recorded 2026-11-10 (decided in the plan)
- **Plan refs:** §2 (D10), §10.4, §12.1

## Context

A game is a deterministic function of its setup (rosters, attributes, rules), its seed and the engine's code and constants (ADR [0005](0005-seeded-rng-streams.md)). Player attributes and the engine both change over time. If a replay or recovery read today's rosters or ran a newer engine, it would quietly produce a different game.

## Decision

At game start, the full setup (rosters with attributes, rules and the active hooks) is **snapshotted** into `games.setup_snapshot`. Each game also records its **`seed`** and **`engine_version`**: `engine.Version()`, the code version plus a hash of the simulation constants, e.g. `0.2.0+3f2a9c1b7d4e`.

## Consequences

- A stored game can always be regenerated exactly: crash recovery (E3.4) rebuilds it from the snapshot and seed and checks it event by event.
- Recovery refuses a game whose engine version differs from the running one and marks it failed (`engine_version_mismatch`), rather than continuing a different game.
- Any change that alters outcomes must bump `engine.CodeVersion`; changing constants changes the hash automatically. A changed outcome shows up as a golden-file diff (`internal/engine/golden_test.go`), the reminder to bump.
- The snapshot holds **hidden attributes**, so it's admin-only: the API never returns it (`internal/api/games_test.go` checks responses for it), and the Parquet export leaves it out unless `--include-setup` (assumption 2).
- Rating changes after a game don't rewrite history. Box scores are tied to the snapshot.
- A few KB per game, which is negligible.

## Alternatives considered

- **Reference current rosters by id:** smaller, but replays drift as ratings change.
- **Store events only, no version:** replays could only be shown, never regenerated or verified, and recovery couldn't continue a game.
