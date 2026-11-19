# E8.3 — Custom event injection & interruptions

| Field | Value |
|---|---|
| **Epic** | E8 — Hooks & Modifiers |
| **Milestone** | M3 |
| **Points** | 3 |
| **Depends on** | E8.1, E2.5, E3.1 |
| **Blocks** | E9.4, E10.1, E10.4, E10.6, E4b.6, E9.1 |
| **Plan refs** | §5.4, §7.1, §7.2, §8.2, §8.5, §10.2, §12.1 |
| **Area** | engine |
| **Status** | Done |

## User story

As a hook author, I want to inject narrated custom events and request pacing pauses, so that flavor events (a brownout, an escaped specimen on the field) and ability procs appear in the play-by-play and affect pacing.

## Context

**Revised 2026-11-11 (implemented):** differences from the text below.
- **Payload:** `events.Custom`, now a defined catalog type (it was reserved).
  - One flat JSON object: the named keys `subtype`, `narrationKey`, `delayMs` and `displayMsHint`, plus the subtype's own fields.
  - Keys come out sorted, so stored events and replays compare byte for byte.
  - The reserved subtypes live in `events.CustomSubtypes` (`delay`, `flavor_event`, `ability_triggered`, `crowd_frenzy`), shared with narration.
  - The generator gained support for the free-form fields (an "any other key" row and a TypeScript index signature) and per-type notes. It now skips `json:"-"` fields.
- **`hooks.CustomEvent`** is as specified.
- **`hooks.Interruption`** has no `Kind`, since a delay is the only kind. It gains `Importance` (0 means 1) and `NarrationKey`. `Reason` goes into the payload as `reason`.
- **`SourceHook`** names the source of a hook's events and modifiers (abilities: `ability:<id>`).
- **Placement:** events are emitted as the hook call's requests are applied. At a phase point that's just before the engine event of that phase (e.g. before `plate_appearance_start`); after an event, just after it.
  - Their `state` is **the state after the previous event**: they change nothing, and the event log must fold to the same states. *(Fixed in E9.1: they first carried the engine's current state, which at a plate appearance's start already showed the next batter, before any event did. `enginetest.RunGame`'s fold check caught it.)*
- **Limits:**
  - **The emit cap** counts valid events: the first 8 are kept, and the dropped number is reported.
  - **Invalid events** (bad subtype, a reserved field name, importance outside 0-3, an empty tag, a delay of 0, a payload over 2 KB of JSON) are dropped and reported. The call's other requests still apply.
  - **Depth:** engine events are depth 0, and each custom level adds 1. An event deeper than `maxCustomEventDepth` is still emitted, but its OnEvent hooks are skipped and reported.
- **Runner:**
  - `RUNNER_PACING_MAX_DELAY_MS` (30000) caps one custom event's display time.
  - `RUNNER_PACING_MAX_TOTAL_DELAY_MS` (120000) is a game's budget: once spent, each custom event gets at most `RUNNER_PACING_CUSTOM_DEFAULT_MS`. The budget restarts if a game is recovered.
  - The stored `displayMs` stays unscaled. The pace multiplier and fast mode (0) apply when the runner waits, as before. So the "10000 at 2×, 0 in fast mode" criterion is the existing pace handling, not new code.
- **Live summary:** a `sub` field (the subtype) on custom events, not the proposed `st`, which already means strikes in the summary's state. TypeScript type and `docs/live-stream.md` updated.
- **Narration:**
  - keys are tried in the order `narrationKey`, `custom.<subtype>`, `custom` (plain `custom` is now a valid key);
  - reserved subtypes get a `subtype` tag for filters;
  - templates see the payload as `.Payload`;
  - the template fixture holds every reserved subtype's fields (E9.4 and E10.4 add theirs);
  - the baseline's old crowd, animal, fan and outage lines became `custom.flavor_event`;
  - the "nothing emits this key" warning now fires only for unreserved subtypes.
- **Stats:** box scores with and without custom events are identical (tested over 10 games).
- **Engine version unchanged**: no new constants.

**Revised 2026-11-11:** the separate crowd, animal, fan and outage subtypes are replaced by one subtype, `flavor_event`, with `payload.eventId` (E10.4). The reserved list and examples below use it.

**Revised 2026-11-06:** no rain for now (README working assumption 11), and no game is ever stopped early. The `Suspend`, `CallGame` and `Postpone` interruptions, the `game_suspended` event and the `suspended`/`postponed` result statuses are dropped. Custom event injection and `Delay(ms)` pacing pauses (used by flavor events, E10.4) stay.

Two `hooks.Context` capabilities from §8.2 are implemented here:

```go
Emit      func(engine.CustomEvent)   // inject an event (narrated like any other)
Interrupt func(engine.Interruption)  // pacing pause (Delay)
```

### Event shape (§7.1, §7.2)

Injected events use envelope `type: "custom"` with a `subtype` (`flavor_event`, `ability_triggered`, `crowd_frenzy`, …). Their `source` is `hook:<id>` or `ability:<id>`, never `engine`. That lets analysis isolate custom events (§7.1) and is stored in `game_events.source` (§12.1). Like every event, they carry the post-event `state`, an `importance` (0–3) and narration (from the narrator, keyed by the subtype or an explicit `narration_key`; E4b.6 writes the lines, and the E4.4 fallback guarantees coverage).

Example envelope (payload abbreviated):

```json
{ "type": "custom", "category": "custom", "importance": 1, "source": "hook:flavor",
  "payload": { "subtype": "flavor_event", "eventId": "escaped_specimen", "kind": "action", "phase": "start",
               "narrationKey": "flavor.escaped_specimen", "delayMs": 8000, "specimen": "a two-headed squirrel" },
  "displayMs": 8000 }
```

### Rules (§8.2)

- Each phase invocation may inject at most `hooks.max_emits_per_invocation` events (default 8, set in E8.1).
- Hooks triggered by custom events (via `OnEvent(custom:<subtype>)`) run with recursion depth + 1. Above `hooks.max_custom_event_depth` (default 3), `OnEvent` dispatch for that event is skipped.
- Engine-originated events have depth 0.

### Pacing (§10.2)

The runner assigns `displayMs` per event from config. For custom events and delays it uses the value "as specified by hook". The engine stays pure: a hook supplies a number (`DisplayMsHint`), and the runner (E3.1) applies the speed multiplier and fast mode (0).

### Interruptions (proposal for the type)

The only interruption kind is `Delay`: a pacing pause narrated as a custom event (an escaped specimen on the field, a power outage). It never changes game state or ends the game.

## Scope

- [x] `engine.CustomEvent{Subtype string; Payload map[string]any; Importance int; NarrationKey string; DisplayMsHint int; Tags []string}`. `Subtype` must match `^[a-z][a-z0-9_]{1,40}$`. The payload must be JSON-serialisable and is size-capped (proposal: 2 KB).
- [x] Wire `Emit`: requests are buffered during `Handle` (E8.1) and applied in call order after the hook returns. Each becomes an envelope with `type=custom`, `category=custom`, `payload.subtype`, the next `seq`, the post-state, and `source` = `hook:<id>`. Hooks built from abilities (E9.x) report `ability:<abilityId>`. Add an optional `SourceHook { Source() string }` interface so a hook can set its source.
- [x] Insertion point: injected events come **immediately after** the event (or phase point) that triggered the invocation, before any further engine events in that `Next()` batch. Ordering across hooks follows dispatch order (priority, then ID).
- [x] Per-invocation emit cap: requests beyond the cap are dropped deterministically (the first N are kept) and a diagnostic is recorded.
- [x] Recursion depth tracking for `OnEvent` hooks fired by custom events, skipping dispatch past the limit (with a diagnostic).
- [x] `engine.Interruption{Kind; DelayMs int; Reason string; Subtype string; Payload map[string]any}` with one kind:
  - `Delay`: emits a custom event (default subtype `delay`, overridable, e.g. `flavor_event`) with `DisplayMsHint = DelayMs`. Game state is unchanged.
- [x] Runner (E3.1 follow-up): for `custom` events, `displayMs = DisplayMsHint` if it is > 0, else `pacing.custom_default_ms` (proposal: 2000). Then apply the speed multiplier. Cap each delay at `pacing.max_delay_ms` (proposal: 30000) and the total delay at `pacing.max_total_delay_ms_per_game` (proposal: 120000) so a game still fits its hourly slot (§13.1).
- [x] Document the `custom` envelope, the reserved subtypes and the interruption semantics in `docs/events.md`.

## Out of scope

- Hooks that decide when to pause (flavor events): E10.4.
- Any interruption that ends or stops a game early: none (README working assumption 11).
- Narration lines for custom subtypes: E4b.6. Fallbacks: E4.4.
- `ability_triggered` payload conventions: E9.4.

## Technical notes

- **Packages / files:** `internal/engine/events/custom.go`, `internal/engine/interrupt.go`, `internal/hooks/context.go` (capability wiring), `internal/runner/pacing.go`.
- **Reserved subtypes (initial):** `delay`, `flavor_event` (E10.4), `ability_triggered` (E9.4), `crowd_frenzy` (the Moonshot ability, E9.3).
- **Gotchas:**
  - Custom events advance `seq` and may decrement `NEvents(n)` modifiers (E8.2). That is expected and deterministic.
  - Replay and recovery (E3.4) compare event types by `seq`. Custom events are part of the stream and must be reproduced exactly.
  - Summary projection (E5.2) must handle `t: "custom"`. Proposal: put the subtype in `txt` only via narration, or add `st` (subtype) to the summary. Coordinate with E5.2.
  - Stats (E6.3) must ignore `custom` events.

## Acceptance criteria

- [x] A hook that calls `Emit` once at `PlateAppearanceStart` produces exactly one `custom` envelope right after the triggering point, with the correct `subtype`, `source: "hook:<id>"`, the next `seq`, and a post-state equal to the previous event's state. *Right before `plate_appearance_start`, the event of that phase.*
- [x] A hook emitting 20 events in one invocation yields exactly 8 (the default cap) and a diagnostic. The game continues.
- [x] Two hooks that each emit a custom event that triggers the other (A → B → A …) stop after depth 3. No infinite loop, and the game completes.
- [x] `Delay(20000)` produces a custom event with `displayMs = 20000` at 1×, `10000` at 2×, and `0` in fast mode. The state is unchanged. *20000 stored (tested); the pace and fast-mode scaling is the runner's existing wait logic.*
- [x] `Emit` requests from a hook that later returns an error or panics are not emitted (atomic invocation, E8.1).
- [x] Determinism: a game with an emitting hook is byte-identical across runs (100 seeds).

## Test plan

- Unit tests for subtype validation, the emit cap, recursion depth and interruption validation per phase.
- Engine integration tests for a scripted `Delay`.
- Runner test with a fake clock: `displayMs` from the hint, speed multiplier, fast mode and caps.
- Determinism harness entry with an emitting test hook.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
