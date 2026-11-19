# 0006. Hooks and modifiers pipeline

- **Status:** Accepted
- **Date:** recorded 2026-11-10 (decided in the plan)
- **Plan refs:** §2 (D6), §8.1–8.6

## Context

Players have abilities and games have random events (§8.4, §8.5). Most are simple: "+10% contact with two strikes". A few need real logic. Hard-coding each into the engine would tangle the core models; requiring Go code for every ability would mean a rebuild for each new one.

## Decision

The engine exposes **phases** (§8.1) where **hooks** run and return **modifiers** to the pipeline's inputs (§8.3), not outcomes. Simple abilities are **data**: YAML in `content/abilities/`, with conditions written in `expr-lang/expr`. Complex ones are Go code registered by ID. Both go through the same hook interface. Packages: `internal/hooks`, `internal/abilities`.

## Consequences

- Common abilities are added without recompiling, and are validated when loaded.
- Hooks change probabilities, not results directly, so calibration still applies and effects stay bounded.
- Each hook rolls only from its own `hook:<id>` stream (ADR [0005](0005-seeded-rng-streams.md)), and the active hooks are recorded on the game (`games.hooks`) so replays use the same set.
- Hook ordering and stacking must be defined and tested (§8.6). Expressions must stay pure: `expr` is sandboxed, with no I/O.
- Not built yet (E8, E9): the packages are stubs, and the engine runs with no hooks today.

## Alternatives considered

- **Hard-coded abilities in the engine:** fastest for the first few, but the engine grows a branch for each.
- **A scripting language (`gopher-lua`)** for everything: more power than needed for most abilities, slower and harder to sandbox. Kept as an option for scripted random events.
