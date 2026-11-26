# E8.5 — Hook set persistence on game record

| Field | Value |
|---|---|
| **Epic** | E8 — Hooks & Modifiers |
| **Milestone** | M3 |
| **Points** | 2 |
| **Depends on** | E8.1, E6.1, E3.1, E3.4 |
| **Blocks** | E9.2, E9.3, E10.1, E10.3, E10.4, E10.5, E11.4 |
| **Plan refs** | §2 (D3, D10), §6.1, §8.6, §10.4, §12.1 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: two new hook kinds, `team` (E21.3) and `gear` (E20.3); the setup snapshot gains `gear` and `teamAbilities` fields (omitempty).

## User story

As an operator replaying or recovering a game, I want the exact hook set (IDs, versions, parameters) stored on the game record so that replays and crash recovery rebuild the same hooks and reproduce the game byte for byte.

## Context

**Revised 2026-11-11 (implemented):** differences from the text below.
- **The stored form (`hooks.Manifest`):** `{"formatVersion": 1, "hooks": [spec, ...]}`, specs sorted by (priority, ID), params normalized to plain JSON. Games stored before this story have `"[]"`, which reads as no hooks.
- **Specs name definitions generically.** A spec has `definition` (a key) and `definitionHash`, rather than ability-specific `abilityId`/`owner` fields. The definitions live in `setup_snapshot.definitions`, keyed `ability:<id>` or `flavor`, rather than `setup_snapshot.abilities` and `.flavor`. One mechanism serves abilities, flavor events and anything later. Definition hashes ignore whitespace.
- **Registry:** `hooks.Register(name, version, fn)`, so the version belongs to the factory. `hooks.BuildAll` refuses with `ErrHookSetMismatch` when:
  - a factory is unknown;
  - a factory's version differs (exact match);
  - a definition is missing, or its hash differs;
  - a built hook's ID, priority, or version (`Versioned`, optional) differs from its spec.
- **Planning lives in `games`, not the runner**, since the runner receives ready setups:
  - `Builder.Planner` (a `HookPlanner` interface) decides a new game's specs and definitions;
  - `Builder.Prepare` plans, or takes a stored manifest, then always builds through `BuildAll`;
  - `Prepared.Rows()` gives the stored forms.
  - **No planner is configured yet**, so games still have no hooks. E10.5 (global events) and E9 (roster abilities) provide planners, and the exhibition default set arrives with E10.5.
- **When the set is written:**
  - at game creation for exhibitions, and in `SetGameSetup` (now with `hooks`) for `run`, next to the snapshot and engine version, as they're written today;
  - `run` uses a stored set if there is one, and plans otherwise;
  - `replay` of a failed game clears `hooks` (`ResetFailedGameRow`) and plans again.
- **Recovery** rebuilds from `games.hooks` and the snapshot. It marks the game failed with `hook_set_mismatch: <detail>` (an unparseable set too), reported like `engine_version_mismatch`.
- **Fingerprint:** `setup_snapshot.hookSetHash` (sha256 of the manifest JSON) is set when a game has hooks. The service and the recoverer log `game hooks` with the hook IDs and the hash when a game starts.
- **API:** `GET /games/{id}` has `hooks: [{id, kind, version}]` for everyone, empty when none; params and factories aren't served to anyone. TypeScript type and fixtures updated.
- **Tests:**
  - The recovery test uses a test hook rather than weather, wind and abilities (none exist yet). It exercises everything those would: its own RNG, custom events, flags, modifiers, params, and a stored definition.
  - "Editing the YAML after the start" is simulated by changing the planner's definition between the start and the recovery.

**Revised 2026-11-11:** the global hooks are now `weather` (the pregame wind, E10.1), `wind` (E10.3) and `flavor` (E10.4), so the example below uses them. Flavor definitions are snapshotted like ability definitions (`setup_snapshot.flavor`). Crash recovery is built (E3.4, `internal/games/recover.go`): it marks a game that can't be rebuilt as `failed` with a reason (`engine_version_mismatch`, `no_setup_snapshot`). A hook-set mismatch follows the same pattern instead of a bare error. The `games.hooks` column exists with default `'[]'`. Games stored before this story have `'[]'`, meaning no hooks.

§8.6: "The runner builds a game's hook list: global hooks (from season config) + ability hooks (from roster snapshot) + test/debug hooks. The list (IDs + versions) is stored on the game record so replays reconstruct the same set."

D10 already snapshots rosters, `seed` and `engine_version` per game. The hook set is the missing input. Without it, a recovered game (E3.4, §10.4) could rebuild with a different weather config or ability definition and diverge. That divergence is a determinism-bug flag, not something to accept.

The schema column already exists in §12.1 (as created in SQLite by E6.1; storage moved to SQLite on 2026-11-06, README assumption 10):

```sql
games(id TEXT PRIMARY KEY, ..., seed INTEGER, engine_version TEXT, schema_version INTEGER,
      hooks TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(hooks)),
      setup_snapshot TEXT NOT NULL CHECK (json_valid(setup_snapshot)), ...) STRICT
```

The `Hook` interface (§8.2) has no version. This story adds an optional `Versioned` interface and a **hook factory registry**, so the runner can build hooks from a serialisable spec rather than from live objects.

### Proposed `games.hooks` format

```json
{
  "formatVersion": 1,
  "hooks": [
    { "id": "weather", "kind": "global", "factory": "gameevents.weather", "version": "1.0.0",
      "priority": 10, "params": {} },
    { "id": "wind", "kind": "global", "factory": "gameevents.wind", "version": "1.0.0",
      "priority": 30, "params": { "ftPerMph": 3.0, "minLaDeg": 10 } },
    { "id": "flavor", "kind": "global", "factory": "gameevents.flavor", "version": "1.0.0",
      "priority": 50, "definitionHash": "sha256:41ab...",
      "params": { "ratePerGame": 1.0, "maxPerGame": 3, "maxActive": 1, "events": { "power_outage": { "enabled": false } } } },
    { "id": "ability:clutch_gene:p_1042", "kind": "ability", "factory": "abilities.data",
      "abilityId": "clutch_gene", "version": 3, "owner": "p_1042",
      "definitionHash": "sha256:9f2c...", "params": {} },
    { "id": "ability:cannon_arm:p_3307", "kind": "ability", "factory": "abilities.code.cannon_arm",
      "abilityId": "cannon_arm", "version": "1.0.0", "owner": "p_3307", "params": {} }
  ]
}
```

- `kind`: `global` | `ability` | `debug`.
- Data abilities store `definitionHash`, a hash of the canonical JSON of the YAML definition. The full definition is copied into `setup_snapshot.abilities` so an edited YAML file can't change a replay.
- The list is stored **sorted by (priority, id)**, the same order as dispatch.

## Scope

- [x] `hooks.Versioned { Version() string }` (optional) and `hooks.Spec` (the JSON shape above) with `Params map[string]any`.
- [x] `hooks.Factories` registry: `Register(factory string, fn func(Spec, BuildEnv) (Hook, error))`. `BuildEnv` gives access to the setup snapshot, e.g. ability definitions. Duplicate factory names panic at init.
- [x] Runner `BuildHookSet(globalCfg, rosterSnapshot, debug) ([]Spec, error)` → `[]Hook`. Specs are the source of truth, and hooks are always built from specs, including for new games. That guarantees live and replay construction take the same path.
- [x] Persist the specs in `games.hooks` when the game moves to `in_progress` (same transaction as `seed`, `engine_version` and `setup_snapshot`). Add a migration only if E6.1 didn't create the column.
- [x] Store the definitions of data-ability instances in `setup_snapshot.abilities[abilityId]`, and the flavor event definitions in `setup_snapshot.flavor` (E10.4).
- [x] Recovery and replay path (E3.4, `internal/games/recover.go`): rebuild hooks from `games.hooks` and `setup_snapshot` before resuming. The `Recoverer` marks the game `failed` with reason `hook_set_mismatch: <detail>` (as it does for `engine_version_mismatch`) if:
  - a factory is unknown,
  - a stored version differs from the registered version (unless a compatible-version map allows it; v1 requires exact match),
  - a stored `definitionHash` doesn't match the snapshot definition.
- [x] Include a hash of the hook-set JSON in the game's determinism fingerprint (logged at start and stored in `setup_snapshot.hookSetHash`).
- [x] Exhibition games (E3.5) use the default global hook set from `config/events.yaml` or `sim.yaml` (E10.5) plus the roster abilities. *The plumbing (`Builder.Planner`); E10.5 and E9 supply the planner.*
- [x] `GET /games/{id}` (E6.7) includes `hooks: [{id, kind, version}]`. Parameters are omitted for non-admins (proposal).

## Out of scope

- The contents of the global hook config and per-season tuning: E10.5.
- Ability definitions and loader: E9.1. Code registry: E9.2.
- Rebuilding games recorded under an older engine version (cross-version replay). Replays use the stored narration and events (E7.8).

## Technical notes

- **Packages / files:** `internal/hooks/spec.go`, `internal/hooks/factory.go`, `internal/runner/hookset.go`, `internal/store` (sqlc query `SetGameStartInfo` gains `hooks`), `queries/games.sql`.
- **Gotchas:**
  - Canonical JSON (sorted keys) is needed for stable hashes. Use a small canonicaliser; don't hash `json.Marshal` of maps, since key order isn't defined for nested `map[string]any` in other encoders.
  - Factory construction must be pure and deterministic. No reading files at build time on the replay path: everything comes from the snapshot.
  - Debug and test hooks are allowed in exhibitions only (`kind: debug`) and are always stored, so a debug exhibition replays too.

## Acceptance criteria

- [x] Every game that starts has a non-null `games.hooks` with `formatVersion`, sorted specs, and versions for all hooks.
- [x] Recovery test: start a game with the weather, wind and flavor hooks and two ability hooks, kill it mid-game, then restart. *With a test hook doing what those would (they don't exist yet).* Hooks are rebuilt from `games.hooks`, and the continued event stream is identical to an uninterrupted run (event type and payload hash per `seq`).
- [x] Editing `content/abilities/*.yaml` after a game started doesn't change the replay or recovery of that game (the definition comes from `setup_snapshot`).
- [x] An unknown factory or a version mismatch on recovery marks the game `failed` with `hook_set_mismatch: …`. The game isn't silently continued, and the recovery report (`RecoveryReport`, outcome `failed`) and logs flag it.
- [x] The same inputs produce the same `hookSetHash`. Changing any param changes it.
- [x] Determinism: building from specs vs from live hook objects yields identical event streams (100 seeds).

## Test plan

- Unit: spec JSON round-trip, canonical hash stability, factory registry validation.
- Integration (`storetest.New(t)`, temp-file DB): start game → persist → read back → rebuild → compare. A crash-recovery scenario extending the E3.4 test.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
