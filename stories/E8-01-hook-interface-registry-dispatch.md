# E8.1 — Hook interface, registry, phase dispatch

| Field | Value |
|---|---|
| **Epic** | E8 — Hooks & Modifiers |
| **Milestone** | M3 |
| **Points** | 5 |
| **Depends on** | E2.1, E2.2, E2.3, E2.4, E2.5, E2.9 |
| **Blocks** | E8.2, E8.3, E8.4, E8.5, E9.1, E9.2, E10.1, E10.3, E10.4 |
| **Plan refs** | §2 (D5, D6), §4.2, §6.1, §6.2, §6.6, §8.1, §8.2, §8.6, §16 |
| **Area** | engine |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: `activeTag` gains `team_active:<id>` for team abilities (E21.3).

## User story

As an engine developer, I want a hook interface and a deterministic phase dispatcher so that abilities, the wind and flavor events can plug into every phase of a game without anyone editing the core engine.

## Context

**Revised 2026-11-11 (implemented):** differences from the text below.
- **Package layout ([ADR 0012](../docs/adr/0012-hooks-package-below-engine.md)):** `internal/hooks` imports only `engine/state`, `engine/events` and `domain`; `engine` imports `hooks`. Lint enforces it (`hooks-below-engine`), and `engine-purity` plus the clock and global-random bans now cover `internal/hooks`. The purity test walks both directories.
- **`Context.State` is a `state.GameState` copy**, made per hook call, instead of a separate `ReadOnlyState` type. Changing it changes nothing (tested).
- **Capabilities are methods**, not func fields; hook code calls them the same way. `SetFlag` works. `AddModifier`, `Emit` and `Interrupt` are accepted and dropped until E8.2 and E8.3, and `Override` returns false until E8.4. Their value types (`CustomEvent`, `Modifier`, `Interruption`, `OutcomeOverride`) live in `hooks` for now; E8.2 may move them to a leaf package.
- **`Actors.Batting`** (an int, `state.Away` or `state.Home`) replaces `BattingSide state.Side`, since the state has no `Side` type and `BattingSide` already means a batter's hand in the engine.
- **Dispatch:** an immutable `hooks.Set` plus a per-game `hooks.Dispatcher`, which holds the RNG streams, the disabled hooks and the diagnostics. The engine calls it through a `hooks.Call` (phase, event, actors, a state view, an apply callback) rather than `Set.Dispatch`.
- **New `FieldingAttempt` phase site** in the engine, after `ball_in_play`, once for the fielder the table picks.
- **`OnEvent`** fires after every emitted event, once it has its seq and state. `custom` matches every custom event and `custom:<subtype>` one subtype (unit-tested with a stand-in payload, since custom events arrive with E8.3). `events.Emitter.Emit` now returns the event.
- **Flags** are `GameState.Flags` (JSON values; numbers read back as float64), deep-copied by `Clone`. They are **not** in the envelope `state`: `StateSnapshot` holds plain values only, and nothing needs flags on the wire yet.
- **Runner:** after each beat it logs new diagnostics (`hook failed`, with `hook_id`, `phase` and `event_type`): an error for a panic, a warning for a returned error.
- **Constants and version:** `hooks.maxEmitsPerInvocation: 8` and `hooks.maxCustomEventDepth: 3` are in `config/sim.yaml`. E8.3 counts and enforces them when custom events exist. Being in the version hash, they changed the engine version (`0.2.0+7c283f285aec` → `0.2.0+500af99fb39c`). All five golden games were checked to be identical apart from that string, then updated, along with the other version pins and the generated docs. Games left in progress under the old version are marked failed on recovery (`engine_version_mismatch`).
- **Performance** (Apple M1): a game with no hooks makes exactly as many allocations as before (2,925), and its time is within about 3% (687–693 µs against 673 µs). An early version took the event's address in `emit`, which moved every event to the heap (+9%); the hook path now has its own function. Ten no-op hooks on every phase take about 4.7 ms a game (`BenchmarkGameTenNoopHooks`).
- **Also fixed:** `TestCapacityLeavesNoOrphan` (`internal/games`) was flaky. It could catch the first game before its runner marked it in progress, and the check now ignores that game.

**Revised 2026-11-11:** weather and random events are now the wind (E10.1, E10.3) and **flavor events** (E10.4, E10.6), which run as one global hook, `flavor`. The examples below use it in place of the old `crowd_surge` hook and `crowd_roar` subtype. `Actors` gains each player's side (home or away) because the abilities in [ability-catalog.md](../ability-catalog.md) depend on it (Home Cooking, Fan Favorite). The import-cycle decision goes in `docs/adr/` (E0.6), as the next ADR number.

Decision **D6** says abilities and random events extend the engine through a **Hooks + Modifiers pipeline**. Hooks are registered for a game and the engine calls them at fixed **phases**. This story builds the skeleton: the interface, the `Context` handed to hooks, the registry and the dispatcher, with the plan's safety rules. Modifiers (E8.2), event injection and interruptions (E8.3) and outcome overrides (E8.4) are capabilities on the `Context` that later stories fill in. In this story they may be stubs that record requests.

### Phases (§8.1)

```
GameStart → InningStart → PlateAppearanceStart → BeforePitch → PitchResolved
→ ContactMade → BallInPlay → FieldingAttempt → PlayResolved → RunScored
→ PlateAppearanceEnd → InningEnd → GameEnd
```

Plus `OnEvent(type)`, which fires after any event of a given type is emitted ("every time X happens…"). The order is fixed: it's the order the events are emitted in.

Where they sit in the pitch pipeline (§6.2): `BeforePitch` comes before the pre-pitch chaos rolls (random steal and pickoff attempts, E2b.5; random bunt attempts, E2b.6). `PitchResolved` is the plan's "AfterPitch hooks" and runs after the pitch result is known. `ContactMade` runs after a fair `BattedBall{ExitVelo, LaunchAngle, SprayAngle}` is generated and before its outcome is resolved. `BallInPlay` and `FieldingAttempt` run inside the BIP pipeline (§6.4). With the MVP lookup table (E2.4), `FieldingAttempt` fires once, for the fielder the table picks. `PlayResolved` runs after the play's outcome is applied. `RunScored` runs once per run.

### Hook interface and Context (§8.2)

```go
package hooks

type Phase int

type Hook interface {
    ID() string
    Phases() []Phase
    Priority() int                  // lower runs first; ties broken by ID (determinism)
    Handle(hc *Context) error
}

type Context struct {
    Phase    Phase
    State    engine.ReadOnlyState     // never mutate directly
    Event    *engine.Event            // event that triggered this (if any)
    Actors   Actors                   // batter, pitcher, fielder, runner involved
    RNG      *rand.Rand               // this hook's own stream
    // capabilities
    Emit        func(engine.CustomEvent)            // inject an event (narrated like any other)
    AddModifier func(engine.Modifier)               // temporary stat changes
    SetFlag     func(key string, v any)             // hook-scoped persistent state
    Interrupt   func(engine.Interruption)           // pacing pause (Delay, E8.3)
    Override    func(engine.OutcomeOverride) bool   // limited, validated outcome changes
}
```

### Rules for hooks (§8.2, enforced by the engine)

1. Hooks **cannot** mutate state directly. They request changes through capabilities, and the engine validates each request (for example, it cannot set outs to 4).
2. Each phase invocation has a cap on injected events, and hooks triggered by custom events have a recursion-depth limit. The caps are enforced in E8.3. This story defines the constants and where they are counted.
3. Hook panics are recovered and logged, and the hook is disabled for the rest of the game. The game continues.

### Determinism (§6.6, D5)

Each hook gets its own RNG stream, `hook:<hookID>`, from the E2.1 `RNG.Stream(name)`. Adding or removing a hook therefore changes only its own rolls, though its effects may legitimately change outcomes downstream. Dispatch order is `(Priority asc, ID asc)`. It must never depend on map iteration or registration order.

### Lifecycle (§8.6)

The runner builds each game's hook list from global hooks (season config), ability hooks (roster snapshot) and test/debug hooks, then passes it in `engine.Setup.Hooks`. Persisting that list is E8.5.

## Scope

- [x] `internal/hooks`: `Phase` enum with all 13 phases plus `PhaseOnEvent`, `String()` and a parser (`ParsePhase("PlateAppearanceStart")`, and `"OnEvent(home_run)"` → `PhaseOnEvent` plus the event type) for use by E9.1.
- [x] `Hook` interface exactly as in §8.2. Optional interface `EventFilter { EventTypes() []string }` for hooks that declare `PhaseOnEvent`. Custom subtypes are matched as `custom:<subtype>`.
- [x] `Context` as in §8.2, plus an `Actors` struct (`Batter`, `Pitcher`, `Fielder`, `Runner` as `PlayerID`, zero value = not involved, plus `BattingSide`, home or away).
- [x] `Registry`/`Set` built from `[]Hook`: rejects empty or duplicate IDs, validates phases, and precomputes per-phase sorted slices (priority, then ID).
- [x] Dispatcher called by the engine at every phase site in the pitch, PA, inning and game loops, and after every emitted event (for `OnEvent`).
- [x] Per-invocation request buffer: capability calls are recorded during `Handle` and applied after it returns, in call order. If `Handle` returns an error or panics, the buffer is discarded, so no partial effects are applied.
- [x] Panic recovery: `recover()` around `Handle`. Mark the hook disabled for this game and record a `Diagnostic{HookID, Phase, Seq, Message}` exposed via `Game.Diagnostics()`. The runner logs it with `slog` (`game_id`, `hook_id`) because the engine itself does no I/O.
- [x] Returned error (no panic): record a diagnostic, discard that invocation's requests, and keep the hook enabled.
- [x] `SetFlag` writes to `GameState.Flags` under a hook-scoped key `"<hookID>/<key>"`. Values must be JSON-serialisable scalars, maps or slices, which is validated. Flags are visible to all hooks through `State`.
- [x] Per-hook RNG stream `hook:<ID>`, created lazily on first use and kept for the whole game.
- [x] `engine.ReadOnlyState`: a read-only view (interface or value copy) of `GameState` that cannot reach internal pointers (bases, maps).
- [x] Resolve the `hooks` ↔ `engine` import cycle (see Technical notes) and record the decision as the next ADR in `docs/adr/` (see its README).
- [x] Constants in `config/sim.yaml`, part of the engine version hash: `hooks.max_emits_per_invocation` (default 8), `hooks.max_custom_event_depth` (default 3).
- [x] `docs/hooks.md`: phases, ordering, rules, and a sample hook.

## Out of scope

- Modifier application and effective attributes: E8.2.
- Emit, recursion enforcement and interruptions: E8.3.
- Outcome override validation: E8.4.
- Persisting the hook list on the game record: E8.5.
- Abilities (E9.x), the wind and flavor events (E10.x).
- Scripted hooks via `gopher-lua`: a future idea in the plan (§3), with no story.

## Technical notes

- **Packages / files:** `internal/hooks/{phase.go,hook.go,context.go,registry.go,dispatch.go}`. Dispatch call sites go in `internal/engine` (pitch, BIP and state loop).
- **Import cycle:** in the plan, `hooks.Context` references `engine.ReadOnlyState` and `engine.Setup` references `[]hooks.Hook`, which is a cycle. Proposal: move the shared value types (`ReadOnlyState`, `Event`, `CustomEvent`, `Modifier`, `Interruption`, `OutcomeOverride`) into leaf packages (`internal/engine/state`, `internal/engine/events`). `hooks` imports those, and the top-level `engine` package imports `hooks`. Enforce with depguard (§16).
- **Interfaces / types:**
  ```go
  type Actors struct { Batter, Pitcher, Fielder, Runner domain.PlayerID; BattingSide state.Side }
  type Diagnostic struct { HookID string; Phase Phase; Seq int64; Panic bool; Message string }
  func NewSet(hs []Hook) (*Set, error)
  func (s *Set) Dispatch(ph Phase, ev *events.Event, actors Actors) // engine-internal
  ```
- **Gotchas:**
  - Sort with `sort.SliceStable` on `(Priority, ID)`. Never range over a map when dispatching.
  - Don't create an RNG for disabled hooks. A disabled hook consumes no further rolls.
  - Performance: dispatch runs about 300 pitches × several phases per game. Precompute per-phase slices and skip empty phases cheaply. A game with zero hooks must not slow down by more than 5% (benchmark).
  - `OnEvent` fires after the event has its `seq` and post-state, so hooks see the same state the envelope carries.

## Acceptance criteria

- [x] Hooks registered for a phase run in ascending `Priority`. Ties run in lexicographic `ID` order. This holds regardless of input slice order (test with shuffled inputs over 100 permutations).
- [x] Duplicate hook IDs or an empty ID make `engine.New` return an error.
- [x] Every phase in §8.1 fires at least once in a normal 9-inning game. A recording test hook observes the sequence, and per-PA order matches §8.1.
- [x] `OnEvent(home_run)` fires exactly once per `home_run` event and never for other types. `OnEvent(custom:flavor_event)` matches only that custom subtype.
- [x] A hook that panics at its first invocation is disabled. The game still completes, `Game.Diagnostics()` has one entry with `Panic: true`, none of the panicking invocation's requests are applied, and the hook is not called again.
- [x] A hook that returns an error has its requests from that invocation discarded and is still called at later phases.
- [x] `State` cannot be used to mutate the game. A test that type-asserts or modifies the returned view leaves the engine state unchanged.
- [x] **Determinism:** the same seed and the same hook set give a byte-identical event stream over 100 seeds (E2.9 harness).
- [x] **RNG isolation:** adding a no-op hook that draws from its own RNG at every phase but requests nothing leaves the event stream byte-identical to the run without it.
- [x] A game with an empty hook list is byte-identical to the pre-E8 golden files, or the golden-file update is deliberate and reviewed. *Updated deliberately: only the engine version string changed (new hook constants).*
- [x] `SetFlag("count", 2)` from hook `flavor` is readable as `State.Flags()["flavor/count"]` in later phases and appears in the envelope state where flags are exposed. *Readable in later phases (and by later hooks in the same phase); not in the envelope, which exposes no flags yet.*

## Test plan

- Unit (`internal/hooks`): ordering, tie-breaks, phase parsing (`OnEvent(...)`), registry validation, panic and error isolation with a buffered-request discard.
- Engine integration: a recording hook over a full seeded game asserts phase order. Determinism and RNG-isolation tests are added to the E2.9 harness (`go test ./internal/engine/... -run Determinism`).
- Benchmark: `BenchmarkGameNoHooks` against `BenchmarkGameTenNoopHooks`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
