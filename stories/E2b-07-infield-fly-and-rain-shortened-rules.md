# E2b.7 — Infield fly rule

| Field | Value |
|---|---|
| **Epic** | E2b — Engine Depth |
| **Milestone** | M3 |
| **Points** | 2 |
| **Depends on** | E2b.3, E2.2, E2.5 |
| **Blocks** | — |
| **Plan refs** | §5.5 (Phase 2), §6.4, §7.2, README working assumption 4 |
| **Area** | engine |
| **Status** | Done |

## User story

As a simulation engineer, I want the infield fly rule, so that pop-ups with runners on behave correctly.

## Context

**Revised 2026-11-13 (implemented):**
- **Signature:** `bip.IsInfieldFly(view, ball, infielder, landingFt, margin, fielding)` is pure, with no draws.
- **Config:** the distance limit is `bip.fielding.infieldFlyFt` (170), not `rules.infieldFly.maxDistFt`.
- **The rule flag:** `RuleSet.InfieldFly` defaults to on in `DefaultRules`. Rules are a per-game setting stored with the game's snapshot, not part of the engine version hash.
- **A dropped infield fly** is an out with no error. Nobody is forced and the runners hold; advancing at their own risk isn't modeled.
- **In table mode** the rule covers pop-ups to the infield zones.

**Revised 2026-11-06:** no rain for now (README working assumption 11), so every game is played to a normal finish. The rain-shortened / official-game / called-game half of this story (`IsOfficial`, `CalledGameDecision`, `RuleSet.OfficialInnings`, `game_end{reason: "called"}`) is dropped. The story is now the infield fly rule only; points 3 → 2.

The infield fly rule is a Phase 2 rule in §5.5.

**Infield fly** (official rule 5.09(a)(5) / definition): with **fewer than two outs** and runners on **1st and 2nd, or bases loaded**, a fair fly ball (not a line drive or an attempted bunt) that an infielder can catch with ordinary effort is ruled an infield fly. The batter is out whether or not it is caught; runners are not forced and may advance at their own risk (tagging up if it is caught). "Ordinary effort" maps onto the fielder race of [E2b.3](E2b-03-fielder-race-catch-error.md): the chosen fielder is an infielder (or an outfielder standing in the infield) and `margin ≥ comfortMargin`.

## Scope

- [x] **Infield fly detection** in the BIP pipeline (`bip.model: physics`) right after the fielder race: if `outs < 2`, runners on 1B and 2B (3B optional), hit type `popup` or `fly_ball` (not `line_drive`, not a bunt), chosen fielder is an infielder or the landing point is inside `rules.infieldFly.maxDistFt` (≈ 170 ft), and margin ≥ comfort margin → infield fly.
- [x] Effects: batter out immediately (`out{kind: pop}` with `infieldFly: true`, documented as an additive field). If the ball is then dropped, no force exists. Runners stay unless they choose to advance (E2b.4 decision with no force). If caught, normal tag-up rules apply.
- [x] In `table` mode, apply the same rule to table-produced pop-ups to the infield.
- [x] `RuleSet.InfieldFly` (default true), with the RuleSet struct from E2.2 and the version hash.
- [x] Document the rule and the `infieldFly` field in `docs/events.md`.

## Out of scope

- Games that end early: none (README working assumption 11).
- Extra-innings automatic runner: a `RuleSet` flag, default off (README working assumption 4), owned by E2.2.

## Technical notes

- **Packages / files:** `internal/engine/bip/infieldfly.go`, `internal/engine/state/rules.go` (RuleSet field).
- **Interfaces / types:**
  ```go
  func IsInfieldFly(st ReadOnlyState, bb BattedBall, fr FieldingResult, r RuleSet, cfg Config) bool
  ```
- **Config:** `RuleSet.InfieldFly`; `sim.yaml` `rules.infieldFly.maxDistFt`.
- **Gotchas:**
  - Pure function, no RNG. Land it with exhaustive table tests.
  - The infield fly check needs the fielder race result, so it only runs in `physics` mode with E2b.3 present, plus the table-mode approximation above.

## Acceptance criteria

- [x] Table tests for `IsInfieldFly` covering outs, base states, hit types, fielder positions and the distance limit.
- [x] Scenario: runners on 1B and 2B, 1 out, pop-up to SS → batter out with `infieldFly: true` even when the ball is dropped (forced drop in test), and no force-outs occur.
- [x] Same scenario with 2 outs, or with only a runner on 1B → not an infield fly.
- [x] With `RuleSet.InfieldFly = false`, the same pop-up is played normally.
- [x] Determinism test green; no new RNG draws introduced.

## Test plan

- Table-driven unit tests for the helper.
- BIP scenario tests with a fixed fielding result.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
