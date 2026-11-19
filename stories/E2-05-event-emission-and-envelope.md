# E2.5 — Event emission & envelope

| Field | Value |
|---|---|
| **Epic** | E2 — Core Engine MVP |
| **Milestone** | M1 |
| **Points** | 3 |
| **Depends on** | E1.1 |
| **Blocks** | E2.2, E2.3, E2.4, E2.8, E2.9, E3.1, E4.1, E5.2, E6.1, E6.3, E7.0, E2b.1, E2b.3, E2b.4, E2b.5, E2b.6, E2b.7, E4.2, E4.4, E5.1, E6.2, E7.1, E7.10, E8.1, E8.3, E10.1, E12.5 |
| **Plan refs** | §7.1, §7.2, §6.1, §4.3, §11.4, §12.1 (`game_events`, `schema_version`), D3, D4, §19.3 |
| **Area** | engine |
| **Status** | Done |

## User story

As a backend or frontend developer, I want every engine event to come out as a typed payload inside a standard envelope that carries the post-event state so that storage, the SSE hub, narration, stats and the Vue client share one contract, and late joiners never need to recompute state.

## Context

**This envelope is the contract between back end and front end** (README sequencing note, §19.3). Agree it early: E7.0 (mock SSE fixture server) and all of E7 build against it. This story deliberately depends only on the domain IDs (E1.1), not the game state implementation, so it can land first. E2.2 wires the emitter into the engine.

**Event sourcing (D3):** the game log is an ordered list of structured events, and state at any point is a fold over them. Each event also carries a state snapshot. **Structured events plus a separate narration layer (D4):** the engine emits machine-readable events, and the narrator (E4) adds the text.

Envelope (§7.1), wire and storage format:

```json
{
  "gameId": "2026-S1-G0457",
  "seq": 183,
  "type": "ball_in_play",
  "category": "play",
  "importance": 2,
  "simTime": { "inning": 6, "half": "top", "pitchOfPA": 4 },
  "payload": {
    "batterId": "p_1042", "pitcherId": "p_2210",
    "exitVelo": 103.4, "launchAngle": 18.2, "spray": -22.5,
    "hitType": "line_drive", "quality": "solid",
    "zone": "left_center_gap", "fielderId": "p_3307"
  },
  "state": {
    "inning": 6, "half": "top", "outs": 1, "balls": 1, "strikes": 2,
    "bases": ["p_1001", null, null], "score": { "away": 3, "home": 2 },
    "batterId": "p_1042", "pitcherId": "p_2210"
  },
  "narration": "Rivera turns on a 1-2 slider and lines it hard into the left-center gap!",
  "displayMs": 2500,
  "source": "engine",
  "tags": ["rbi_opportunity", "two_strikes"]
}
```

- `source`: `engine`, `hook:<id>` or `ability:<id>`. This lets analysis isolate custom events.
- `importance`: 0 (routine pitch) to 3 (home run, game end). It drives pacing (E3.1) and UI highlighting.
- `state` is the state **after** the event.
- `narration` is filled by the narrator and `displayMs` by the runner (E3.1). **The engine leaves both empty.**

Event type catalog (§7.2, revised 2026-11-05). The plan's `pitching_change`, `pinch_hitter`, `defensive_change` and `mound_visit` types are **removed**: there is no manager AI and no substitution of any kind (README assumption 4). Intentional walks don't exist either; every `walk` is four pitched balls. The **MVP** types this story must define payloads for are in bold. The others are reserved names whose payloads are added by their stories.

| Category | Types |
|---|---|
| Game flow | **`game_start`**, **`lineups_announced`**, `weather_report` (E10.1), **`inning_start`**, **`inning_end`**, **`game_end`** |
| At-bat | **`plate_appearance_start`** |
| Pitch | **`pitch`** (result: `ball`, `called_strike`, `swinging_strike`, `foul`, `in_play`, `hbp`), `pickoff_attempt` (E2b.5) |
| Ball in play | **`ball_in_play`**, **`fielded`**, `throw`, `catch`, **`error`**, `diving_play` (E2b.3/E2b.4) |
| Outcomes | **`strikeout`**, **`walk`**, **`hit`** (single/double/triple), **`home_run`**, **`out`** (ground/fly/line/pop/force/tag/DP), **`sacrifice`** |
| Running | **`runner_advance`**, **`run_scored`**, `stolen_base`, `caught_stealing`, `wild_pitch`, `passed_ball` (E2b.5) |
| Custom | `custom` (with `subtype`, e.g. `crowd_roar`, `animal_on_field`, `ability_triggered`) (E8.3) |

*Removed 2026-11-06 (no rain, README working assumption 11):* the reserved `game_suspended` and `game_resumed` game-flow types, the `rain_*` custom subtypes and the `called` `game_end` reason.

Each type gets a Go struct implementing `Payload` and a JSON schema documented in **`docs/events.md`**. Event schema changes are versioned with **`schemaVersion`** on the game record (`games.schema_version`, §12.1).

**Gaps resolved here (confirm in review):**

1. **Category values.** The example uses `"category": "play"` for `ball_in_play`, while the catalog groups it as "Ball in play". Use the fixed enum `game`, `at_bat`, `pitch`, `play`, `outcome`, `running`, `custom`.
2. **HBP outcome.** The catalog has the `pitch` result `hbp` but no PA-outcome type for it. Add **`hit_by_pitch`** (category `outcome`) so box scores and narration treat it like `walk`. Record this in `docs/events.md`.
3. **Live summary needs.** `realtime.Summarize` (E5.2) needs pitch count (`pc`) and display names. Add **`pitchCount`** (current pitcher's count) to `state`. Display names are *not* added to every event. They come from the `lineups_announced` payload (names, positions, handedness), which the hub and client cache per game.
4. **Seq numbering.** `seq` starts at **1** for `game_start` and is contiguous with no gaps. SSE `id` equals `seq` (§11.2), so `Last-Event-ID: 0` means "from the start".

**Implemented 2026-11-06.** Differences from the scope below:
- **`Bases` is a value type**, `[3]domain.PlayerID`, with custom JSON that writes `null` for an empty base. Snapshots are plain values, so every copy is independent and there are no pointers to share.
- **`game_start.seed` is a JSON string** (`json:",string"`), because seeds exceed JavaScript's 2^53.
- **`LineupsAnnounced` has no `StartingPitchers`:** each team's pitcher is its lineup entry at position `P`. `Hit` has no `PitcherID`, because the post-event state carries it. `RunScored.batterId` is omitted when no RBI is credited.
- **Decoding is strict:** unknown types, reserved types (payload not defined yet) and unknown fields are errors.
- **Importance:** a "lead change" is any change in who leads, including a tying run.
- **One generator, four outputs.** `go generate ./internal/engine/events` writes `docs/events.md`, `web/src/types/events.ts` (generated, not hand-written: a discriminated `EngineEvent` union in which narrowing `type` narrows `payload`), `docs/examples/events-sample.ndjson` and `web/src/types/events.sample.ts`. The last one is the same sample declared `satisfies EngineEvent[]`, so `npm run type-check` fails if Go and TypeScript disagree. Field docs come from `doc:"..."` struct tags, and a test requires one on every field.
- **The stale-file check is a Go test** (`internal/engine/events/gen`) instead of `git diff`, because the repo isn't under git yet. The two generated TypeScript files are in `web/.prettierignore`.

## Scope

- [x] Package `internal/engine/events` (pure):
  ```go
  type Type string        // "pitch", "ball_in_play", ... constants for every catalog type
  type Category string    // game | at_bat | pitch | play | outcome | running | custom
  type Half string        // "top" | "bottom"

  type SimTime struct { Inning int `json:"inning"`; Half Half `json:"half"`; PitchOfPA int `json:"pitchOfPA"` }
  type StateSnapshot struct {
      Inning int `json:"inning"`; Half Half `json:"half"`; Outs, Balls, Strikes int
      Bases [3]*domain.PlayerID `json:"bases"`        // null when empty
      Score struct{ Away, Home int } `json:"score"`
      BatterID, PitcherID domain.PlayerID
      PitchCount int `json:"pitchCount"`
  }
  type Payload interface { EventType() Type }
  type Event struct {
      GameID     string        `json:"gameId"`
      Seq        int64         `json:"seq"`
      Type       Type          `json:"type"`
      Category   Category      `json:"category"`
      Importance int           `json:"importance"`
      SimTime    SimTime       `json:"simTime"`
      Payload    Payload       `json:"payload"`
      State      StateSnapshot `json:"state"`
      Narration  string        `json:"narration,omitempty"` // set by narrator
      DisplayMs  int           `json:"displayMs,omitempty"` // set by runner
      Source     string        `json:"source"`
      Tags       []string      `json:"tags,omitempty"`      // sorted, deduped
  }
  const SchemaVersion = 1
  ```
  The plan calls the wire form "Envelope". Use `type Envelope = Event` (alias) so both names work across packages.
- [x] Payload structs for every **bold** MVP type, with camelCase JSON, e.g.:
  - `Pitch{BatterID, PitcherID, PitchKind, Result, Velocity, InZone bool, Location {X, Z}, CountBefore, CountAfter}`
  - `BallInPlay{BatterID, PitcherID, ExitVelo, LaunchAngle, Spray, HitType, Quality, Zone, FielderID}`
  - `Hit{BatterID, Kind: single|double|triple, FielderID, Zone}`
  - `HomeRun{BatterID, Distance, Zone, RBI}`
  - `Out{BatterID, Kind: ground|fly|line|pop|force|tag|dp, FielderIDs []PlayerID, Zone, OutsOnPlay}`
  - `RunnerAdvance{RunnerID, From, To int /* 0=batter,1..3, 4=home */, Out bool}`
  - `RunScored{RunnerID, ResponsiblePitcherID, BatterID /* credited RBI or "" */, Earned bool}`
  - `Strikeout{BatterID, PitcherID, Swinging bool}`, `Walk{BatterID, PitcherID}`, `HitByPitch{...}`
  - `Error{FielderID, Kind: fielding|throwing}`, `Fielded{FielderID, Position}`
  - `Sacrifice{BatterID, Kind: fly}`
  - `GameStart{AwayTeamID, HomeTeamID, ParkName, Seed, EngineVersion}`
  - `LineupsAnnounced{Away, Home []LineupEntry{PlayerID, DisplayName, ShortName, Position, Bats, Throws}, StartingPitchers}`
  - `InningStart`/`InningEnd{Inning, Half, Runs, Hits, Errors, LeftOnBase}`
  - `PlateAppearanceStart{BatterID, PitcherID, LineupSlot}`
  - `GameEnd{Away, Home int; Innings int; WinnerTeamID; WalkOff bool}`
- [x] Type metadata registry, `events.Catalog []TypeInfo{Type, Category, DefaultImportance, NewPayload func() Payload, Description}`. It is used for (a) JSON decoding (`json.Unmarshal` into the right payload by `type`), (b) default categories and importance and (c) doc generation.
- [x] Importance rules: `events.Importance(ev, prevState) int` with defaults:
  - 0: routine `pitch` results
  - 1: PA outcomes (out, single, walk, K), inning start/end, PA start, runner_advance
  - 2: extra-base hits, `run_scored`, `error`, DP, any event that changes the lead
  - 3: `home_run`, `game_end`, walk-off events

  Make the rules table-driven. They can be overridden for custom events.
- [x] `Emitter` used by the engine (E2.2):
  ```go
  type Emitter struct { /* gameID, nextSeq, snapshot func() StateSnapshot, simTime func() SimTime, buf []Event */ }
  func NewEmitter(gameID string, snap func() StateSnapshot, st func() SimTime) *Emitter
  func (e *Emitter) Emit(p Payload, opts ...EmitOpt) // assigns seq, category, importance, source="engine", post-state
  func (e *Emitter) Drain() []Event                    // events produced in this Next() beat
  ```
  `Emit` must be called **after** the state change it describes. The snapshot function is called at emit time.
- [x] Encoding: `json.Marshal(Event)` produces stable bytes (struct field order, sorted tags, floats rounded at the source, e.g. EV and LA to 0.1). Also provide `events.Decode([]byte) (Event, error)` that returns the typed payload.
- [x] `docs/events.md` generated by `go generate ./internal/engine/events` (a small `cmd`/generator under `internal/engine/events/gen`, allowed I/O since it's a tool and not part of the engine build). It contains the envelope description, a table of every type (category, default importance, description), and per type a JSON example plus a field table (from struct tags and a description map). CI check: regenerate and `git diff --exit-code docs/events.md`.
- [x] TypeScript mirror: generate or hand-write `web/src/types/events.ts` with the envelope and payload union (the plan says "hand-written `events.ts`", §15.2). At minimum, commit a JSON fixture (`docs/examples/events-sample.ndjson`) that E7.0 and the TS types can be validated against.

## Out of scope

- Live summary projection: E5.2.
- Narration text: E4.x.
- `displayMs`: E3.1.
- Payloads for Phase 2 types (steals, pickoffs, WP/PB, bunts, throws, diving plays, weather, custom): their stories (E2b.x, E8.3, E10.x). The catalog lists them as reserved.
- DB persistence: E6.1, E6.2.

## Technical notes

- **Packages / files:** `internal/engine/events/{event,types,payloads,catalog,importance,emitter,decode}.go`, `internal/engine/events/gen/main.go`, `docs/events.md`, `web/src/types/events.ts`.
- **Gotchas:**
  - Payload types are immutable values. Don't put pointers into engine state inside them, or a later state mutation would corrupt an already-emitted event.
  - `StateSnapshot` must be a deep copy. `Bases` uses `*PlayerID`, so allocate new values per snapshot, or use `[3]string` with `""` and custom JSON for `null`.
  - JSON size matters (~1–2 KB/event, §12.2). Avoid redundant fields.
  - `events` must not import `engine` (to avoid an import cycle). `engine` imports `events`.

## Acceptance criteria

- [x] Every MVP type in the table has a payload struct registered in `Catalog`. A test asserts that every `Type` constant has a catalog entry with a category, an example and a description.
- [x] Encode → `Decode` → encode is byte-identical for a sample of every type (round-trip test). Decoding an unknown `type` returns an error.
- [x] Emitting through `Emitter` assigns `seq` 1, 2, 3, … contiguously and attaches a post-event snapshot. A test mutates fake state after emit and verifies the emitted snapshot is unchanged (deep copy).
- [x] The envelope JSON for a sample `ball_in_play` matches the §7.1 shape (field names and nesting), with `narration` and `displayMs` omitted when empty.
- [x] Importance defaults: routine pitch → 0, single → 1, double → 2, home run → 3, game end → 3. A lead-changing `run_scored` → 2. Table test.
- [x] **AC (plan):** the event catalog doc is generated and updated. `go generate` produces `docs/events.md`, and CI fails if it's stale.
- [x] `docs/examples/events-sample.ndjson` exists with at least one event of every MVP type, and it decodes with `events.Decode`.
- [x] The package has no I/O imports (lint).

## Test plan

- Unit tests: round-trips, emitter, importance, catalog completeness.
- Golden JSON per type in `testdata/` with `-update`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
