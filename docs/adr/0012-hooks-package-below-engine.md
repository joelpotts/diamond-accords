# 0012. The hooks package sits below the engine

- **Status:** Accepted
- **Date:** 2026-11-11
- **Plan refs:** §8.2, §16; story E8.1

## Context

The plan's hook API (§8.2) creates a cycle. `hooks.Context` refers to `engine.ReadOnlyState`, `engine.Event` and `engine.Modifier`, while `engine.Setup` holds `[]hooks.Hook`. Go doesn't allow import cycles, so one side has to give. Hooks are also part of every game: whatever the engine imports must be as pure as the engine (ADR [0001](0001-separate-simulation-from-pacing.md), [0005](0005-seeded-rng-streams.md)).

## Decision

`internal/hooks` imports only the engine's **leaf packages**: `engine/state` (the game state), `engine/events` (events and payloads) and `domain`. The top-level `engine` package imports `hooks`, never the reverse.
- `Context.State` is a `state.GameState` copy, rather than a separate `ReadOnlyState` type. Changing the copy changes nothing.
- The request value types (`CustomEvent`, `Modifier`, `Interruption`, `OutcomeOverride`) live in `hooks` for now. If E8.2's modifier math needs them in a leaf package the engine's roll code shares (for example `internal/engine/mods`), they move there, and `hooks` imports it.
- The engine applies requests through a callback (`hooks.Call.Apply`), so `hooks` never needs engine types.

## Consequences

- Enforced in `.golangci.yml`:
  - `hooks-below-engine` denies `baseball-sim/internal/engine` (the top-level package only) and `internal/abilities` inside `internal/hooks`;
  - `engine-purity` and the clock and global-random bans cover `internal/hooks` too.
- `internal/engine/purity_test.go` walks both directories.
- Abilities (E9) and flavor events (E10) build on `hooks`, and `hooks` knows nothing about them. The runner wires them into `engine.Setup.Hooks`.
- A hook sees a fresh copy of the state on each call: an allocation (the line score and the flags), paid only when hooks run. A game with no hooks pays nothing: no copies, no dispatch.
- `Context` capabilities are methods, not the plan's func fields. Hook code calls them the same way (`hc.Emit(...)`), and no closures are allocated per call.

## Alternatives considered

- **Hooks inside the engine package:** no cycle, but abilities and flavor events would then import the whole engine, and the hook API would sit among the engine's internals.
- **Interfaces for everything** (`ReadOnlyState` as an interface implemented by the engine): no copying, but a large interface to keep in step with `GameState`, for little gain while hooks are few.
