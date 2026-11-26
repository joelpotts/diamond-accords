# E9.2 — Code ability registry

| Field | Value |
|---|---|
| **Epic** | E9 — Abilities |
| **Milestone** | M3 |
| **Points** | 2 |
| **Depends on** | E8.1, E8.5, E9.1, E8.2 |
| **Blocks** | E9.3 |
| **Plan refs** | §2 (D6), §8.2, §8.4, §8.6, §12.1 |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5/E24):** The code-ability `Factory` signature gains the owner's Leadership, Stamina and Durability. `Meta` gains `ScalesWith`, and `hooks.BuildEnv` gains `Attrs` (E24.4).

## User story

As an engine developer, I want to implement complex abilities in Go and register them by ID in the same registry as YAML abilities so that the runner, the replay path and the UI treat both styles identically.

## Context

**Revised 2026-11-11 (implemented):** differences from the text below.
- **A code ability is only its behaviour.**
  - The `Factory` returns an `abilities.CodeHook`: `Phases()` and `Handle(hc)`, plus `EventTypes()` for `OnEvent`.
  - The registry wraps it with its hook ID (`ability:<id>:<owner>`), its source (`ability:<id>`), and its version and priority from `Meta`, so a code ability can't get them wrong.
  - `side` is an `int` (0 away, 1 home): there's no `state.Side` type.
  - `Meta` also has `Priority` (default 100) and `NarrationKey`.
  - A bad `Meta` (missing fields, a faction not in the lore) panics at `Register`, like a duplicate.
- **The registry hands out specs, not hooks.**
  - `Registry.Spec(ref, owner, side)` returns `(hooks.Spec, definition, error)`, instead of `Build` returning a hook. Since E8.5, hooks are always built from specs (`hooks.BuildAll`), new games included.
  - Also: `PlanRoster(away, home)` for both teams' abilities, `BuildRoster` for tools that don't store games, `Info`, `IDs`, `CodeIDs` and `CodeMeta`.
- **Wiring:**
  - `games.RosterAbilities` adapts the registry to E8.5's `HookPlanner`, and `games.Planners` combines planners for E10.5.
  - The server sets `Builder.Planner` to it, and builds the registry at start, so a data/code clash stops it.
  - `simcli` builds the same hooks through `BuildRoster`; its `setup` now returns an error.
  - The generator gives nobody abilities until E9.3, so games are unchanged for now.
- **`kit`:**
  - `OwnerIs(hc, owner, role)` takes the owner;
  - `Proc`, `SideOf` and `SelfModifier` as specified;
  - `Announce(hc, kit.Announcement{…})` takes a struct.
  - The data hook (E9.1) now uses the same helpers, so both kinds behave alike. `abilityVersion` in the announcement payload is a string for both.
- **Fixtures:** `ice_veins` is registered from a test file, so it never ships, along with `panicky` (to check that a panic disables it) and `listener` (an `OnEvent` code ability). `internal/abilities/code` has a `Shipped` list (empty until E9.3), and a test checks the registry matches it.
- **Seed:** code abilities are written with `kind = 'code'` and their `Meta` as JSON. The table's numeric `version` is `Meta.Version` when it's a number, else 1; the string version stays whole in the definition.
- **Recovery** is tested end to end: a code ability stored in `player_abilities` is planned from the roster, stored in `games.hooks`, and rebuilt on recovery to the identical log.

**Revised 2026-11-11:** `Meta` gains `Faction`, `Origin` and `DrawFor`, matching the data schema (E9.1). Faction and origin are internal design data (never shown or sent to clients), and `DrawFor` gives code abilities the same draw rules. Abilities are boons only for now ([ability-catalog.md](../ability-catalog.md)). A code ability may still penalize an **opponent** (Grudge Holder, Cannon Arm's runner penalty), which is the main reason to write one in code.

§8.4: "**B) Code abilities**: for complex logic, implemented in Go and registered by ID":

```go
func init() { abilities.Register("ice_veins", NewIceVeins) }
```

Use code when the logic doesn't fit "trigger + condition + modifiers/emits". Examples: an ability that changes an **opponent's** decision (Cannon Arm deterring runners), keeps multi-phase internal state, or computes amounts from event data. A code ability is still a `hooks.Hook` (E8.1). It gets the same `Context` capabilities, its own RNG stream (`hook:<hookID>`, §6.6) and `source: ability:<id>` (§7.1), and it obeys the same rules: no direct mutation, emit caps, and panic recovery disables it.

The `abilities` table has `kind 'data'|'code'` (§12.1). Code abilities need a row too (name, description, version) so the UI can show them. Their `definition` holds metadata only (owner, polarity, description params).

## Scope

- [x] `abilities.Register(id string, f Factory, meta Meta)` with:
  ```go
  type Factory func(owner domain.PlayerID, side state.Side, params map[string]any) (hooks.Hook, error)
  type Meta struct { Name, Description, Faction, Origin string; Version string; Owner string; DrawFor []string; Polarity string; Importance int }
  ```
  The plan's two-argument `Register("ice_veins", NewIceVeins)` is fine if `Meta` comes from an optional method on the hook. Pick one form and document it in `docs/abilities.md`.
- [x] Panic at init on a duplicate code ID. Startup fails if a code ID collides with a data ID (E9.1 catalog).
- [x] A unified `abilities.Registry` over data and code: `Build(ref domain.AbilityRef, owner, side) (hooks.Hook, hooks.Spec, error)`. The runner (E8.5) calls it for every roster ability. Unknown IDs fail game setup with a clear error.
- [x] E8.5 factory registration: `abilities.code.<id>` per code ability. `Spec.version` = `Meta.Version`.
- [x] Helpers in `internal/abilities/kit` to keep code abilities short and correct:
  - `kit.OwnerIs(hc, role)`
  - `kit.Proc(hc, p)` (rolls only when `0 < p < 1`)
  - `kit.Announce(hc, abilityID, narrationKey, payload)` (emits the E9.4 `ability_triggered`)
  - `kit.SelfModifier(...)`
- [x] Seed (E1.5): upsert code-ability rows (`kind = 'code'`, `definition` = `Meta` as JSON).
- [x] An example and test fixture code ability `ice_veins` under `internal/abilities/code/testdata` or behind a build tag, so the registry is tested before E9.3:
  - pitcher, `BeforePitch`, when `IsLateAndClose` and runners on: +8 Composure, `ThisPitch`.
  - It is **not** one of the nine shipped abilities.

## Out of scope

- The actual starter code abilities (Cannon Arm, Grudge Holder): E9.3.
- Plugin loading or out-of-tree abilities (Go `plugin`) and Lua scripting: future, no story.

## Technical notes

- **Packages / files:** `internal/abilities/registry.go`, `internal/abilities/kit/`, `internal/abilities/code/` (one file per code ability, each with `init()`). The engine never imports `abilities` (dependency rule §16). The runner does.
- **Gotchas:**
  - Ensure `internal/abilities/code` is imported (blank import) by `cmd/server` and `cmd/simcli` so `init()` runs. Add a test asserting the registry contains the expected IDs.
  - Code abilities must not keep state in package-level variables. Per-game state lives in the hook instance or in `SetFlag`.
  - Factories must be deterministic and side-effect free (replay builds them again).

## Acceptance criteria

- [x] `abilities.Register` with a duplicate ID panics in a unit test. A data/code ID collision fails `Registry` construction.
- [x] A roster with `ice_veins` (test build) builds a hook whose `ID()` is `ability:ice_veins:<playerId>`, whose spec has `factory: abilities.code.ice_veins` and the version, and whose events carry `source: ability:ice_veins`.
- [x] A code ability that panics is disabled for the rest of the game (E8.1) and the game completes.
- [x] An unknown ability ID on a roster fails setup with an error that names the player and the ability.
- [x] Replay builds the same code ability from `games.hooks`, and the event stream is identical.
- [x] `abilities` rows exist for every registered code ability after `cmd/seed`.

## Test plan

- Unit tests for the registry (duplicates, collisions, unknown IDs) and the kit helpers (proc roll consumption).
- An engine integration test with the `ice_veins` fixture across several seeds.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
