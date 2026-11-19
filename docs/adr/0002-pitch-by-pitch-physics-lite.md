# 0002. Pitch-by-pitch simulation with physics-lite batted balls

- **Status:** Accepted
- **Date:** recorded 2026-11-10 (decided in the plan)
- **Plan refs:** §2 (D2), §6.2, §6.4

## Context

Narration (§9) needs concrete details: the count, where a ball went, how hard it was hit, who fielded it and whether the runner beat the throw. A model that rolls one outcome per plate appearance (single, out, walk) can't supply those, and the details would have to be invented afterwards, inconsistently.

## Decision

The engine simulates **every pitch** (`internal/engine/pitch`): pitch choice, location, swing, contact. A ball in play gets an exit velocity, launch angle and spray angle; a **physics-lite** model (`internal/engine/bip`) turns them into a landing spot and hang time, then races fielders and runners to decide the outcome. It's plausible, not physically exact.

**Built in two steps.** Today (E2.4) a ball in play is resolved from a table: hit type, zone and contact quality give the outcome, and runners advance by rule (`bip/classify.go`, `zones.go`, `advance.go`). The physics-lite steps (E2b.1–E2b.4: batted-ball generation, trajectory and fences, fielder race, throws) replace the table's inputs and then the table itself, keeping the `ball_in_play` event schema unchanged (§6.4).

## Consequences

- Each event carries real detail (`pitch`, and `ball_in_play` with hit type, zone, quality and fielder; EV, launch angle and spray once E2b lands), which narration, the UI and analytics read directly.
- More events per game (about 500–700, §12.2). That is fine for storage and the SSE hub; see ADR [0008](0008-sqlite-source-of-truth.md) and E5.6.
- Outcome rates come from many small models, so they're tuned by calibration against MLB-ish targets (`make calibrate`, `config/sim.yaml`), not set directly.
- Any change to these models changes outcomes, so it bumps `engine.CodeVersion` (ADR [0010](0010-snapshot-rosters-version-and-seed.md)).

## Alternatives considered

- **Plate-appearance outcome tables** (log5 per PA): far simpler and easy to calibrate, but no pitch-level drama and no fielding detail for narration.
- **Full ball-flight physics** (drag, spin): more realistic than the game needs, slower, and much harder to tune. Physics-lite can grow toward it if needed.
