# Architecture decision records

Short records of the decisions that shape this codebase: what was decided, why, and what it means for the code. The long-form design is [the architecture plan](../../baseball-sim-architecture-plan.md); ADRs cite its sections (`§x`) rather than repeat them.

| ADR | Decision | Status |
|---|---|---|
| [0001](0001-separate-simulation-from-pacing.md) | Separate simulation from pacing (D1) | Accepted |
| [0002](0002-pitch-by-pitch-physics-lite.md) | Pitch-by-pitch simulation, physics-lite batted balls (D2) | Accepted |
| [0003](0003-event-sourced-games.md) | Event sourcing for games (D3) | Accepted |
| [0004](0004-structured-events-separate-narration.md) | Structured events, separate narration layer (D4) | Accepted |
| [0005](0005-seeded-rng-streams.md) | Seeded RNG with independent streams (D5) | Accepted |
| [0006](0006-hooks-and-modifiers.md) | Hooks and modifiers pipeline (D6) | Accepted |
| [0007](0007-sse-for-live-updates.md) | SSE for live updates (D7) | Accepted |
| [0008](0008-sqlite-source-of-truth.md) | SQLite as the source of truth (D8) | Accepted |
| [0009](0009-modular-monolith.md) | Modular monolith (D9) | Accepted |
| [0010](0010-snapshot-rosters-version-and-seed.md) | Snapshot rosters, record engine version and seed (D10) | Accepted |
| [0011](0011-v1-product-assumptions.md) | v1 product assumptions | Accepted (provisional) |
| [0012](0012-hooks-package-below-engine.md) | The hooks package sits below the engine | Accepted |

## Format

Each ADR follows [the template](0000-template.md) (Michael Nygard's format): **Status**, **Date**, **Context**, **Decision**, **Consequences**, **Alternatives considered**. Keep it to about 20–40 lines. Consequences say what the decision means for the code: rules to follow, things it rules out, where it's enforced.

**Numbering:** `NNNN-kebab-title.md`, four digits, the next free number. Numbers are never reused.

**Statuses:**
- `Proposed`: written, not yet agreed.
- `Accepted`: in force.
- `Superseded by NNNN`: replaced; the newer ADR says what changed and why.

`Accepted (provisional)` means accepted until the product owner decides otherwise.

## Adding one

1. Copy `0000-template.md` to the next number, e.g. `0012-postseason-format.md`.
2. Fill in every section, citing the plan section or story it comes from.
3. Add it to the table above.
4. If it replaces an earlier ADR, set the old one's status to `Superseded by NNNN` and link back. Don't rewrite the old decision: the history is the point. A small revision that keeps the decision (as with 0008) can instead be recorded in the ADR itself, dated.

A story that makes or changes an architectural decision adds or updates its ADR as part of its Definition of Done (§19.4).
