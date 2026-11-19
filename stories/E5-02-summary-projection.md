# E5.2 — Summary projection

| Field | Value |
|---|---|
| **Epic** | E5 — Realtime / SSE |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E2.5 |
| **Blocks** | E5.1, E5.3, E7.0, E7.1a, E7.10 |
| **Plan refs** | §7.1, §7.2, §11.3, §11.4, §15.2, D7 |
| **Area** | backend + frontend (types) |
| **Status** | Done |

## User story

As a Live Board viewer, I want each game event condensed to a small summary message so that one connection can carry every active game at low bandwidth.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/realtime/summary.go`:
- **Team info:** envelopes carry team IDs only, so `LiveGameView`'s `away`/`home` (`TeamInfo{id, abbrev, colors}`) and `scheduledAt` come from a `realtime.GameInfo` the caller gives the hub before the game starts (E5.1 `Hub.Describe`), not from `game_start`. `realtime.TeamInfoFrom(domain.Team)` converts.
- **Names:** the hub builds each game's `NameLookup` from `lineups_announced` (`shortName`: last name or nickname). `Summarize` accepts a nil lookup (empty `bat`/`pit`).
- **Extra types:** `LiveSnapshot{games, slot}`, `SlotInfo{startsAt, games}`, `SlotMatchup`; `StatusLive`/`StatusFinal` constants.
- **TS type test:** the Go test generates `web/src/types/liveSummary.sample.ts` (typed `LiveSummary[]`, checked by `vue-tsc`) from the goldens with `-update`, and fails when it's stale; `web/src/types/__tests__/liveSummary.spec.ts` compares it with the JSON fixtures. Same pattern as `events.sample.ts`. The sample is in `.prettierignore`.
- **Fixtures** cover every MVP event type (reserved types have no payload to summarise yet); a test fails if a type lacks one or a fixture matches no type.
- **Docs:** the format is in a new `docs/live-stream.md`, because `docs/events.md` is generated from the events package.
- Measured: p95 ≈ 220 bytes per summary over a simulated game (limit 400).

The Live stream (`GET /api/v1/stream/live`) multiplexes all active games onto one SSE connection (D7, §11.1). Each event is reduced to a compact summary by a **pure** projection `realtime.Summarize(Envelope) Summary`, unit-tested and versioned alongside the event schema. A TypeScript type mirrors it (§11.4). Target bandwidth: ~15 games × ~1 event/sec ≈ 15 messages/sec ≈ 4–6 KB/s per viewer.

Example from §11.4:

```
event: play
data: {"g":"S1-G0457","seq":183,"t":"hit","imp":2,"txt":"Rivera lines one into the left-center gap!","s":{"inn":6,"half":"T","b":1,"st":2,"o":1,"bases":[1,0,0],"score":[3,2],"bat":"Rivera","pit":"Okafor","pc":78}}
```

| Key | Meaning |
|---|---|
| `g` | game ID |
| `seq` | per-game sequence (client dedupes per game) |
| `t` | event type (envelope `type`, unchanged) |
| `imp` | importance 0–3 (drives tile highlight and "Around the League" ticker) |
| `txt` | narration |
| `s` | minimal state: `inn` inning, `half` `"T"`/`"B"`, `b` balls, `st` strikes, `o` outs, `bases` occupied flags `[1B,2B,3B]` as 0/1, `score` `[away, home]`, `bat`/`pit` batter and pitcher display names, `pc` pitch count |

The source envelope (§7.1) has `state` = state **after** the event, e.g. `{"inning":6,"half":"top","outs":1,"balls":1,"strikes":2,"bases":["p_1001",null,null],"score":{"away":3,"home":2},"batterId":"p_1042","pitcherId":"p_2210"}`.

## Scope

- [x] `internal/realtime/summary.go`: `type Summary` and `type SummaryState` with the JSON tags above, plus `const SummaryVersion = 1`.
- [x] `Summarize(env Envelope, names NameLookup) Summary`. It is pure (no I/O, no clock). `NameLookup` resolves player IDs to display names (last name, or nickname if configured). The hub fills it from the `game_start` / `lineups_announced` payloads (see gaps below).
- [x] Map `half` `"top"/"bottom"` -> `"T"/"B"`, `bases` IDs -> 0/1 flags, `score` object -> `[away, home]`.
- [x] `pc`: current pitcher's pitch count from `state.pitchCount` (requires the field in the E2.5 state snapshot; see gaps). Omit if absent.
- [x] Build `LiveGameView` (used in snapshots and `game_start`): `{g, status:"live"|"final", away:{id,abbrev,colors}, home:{...}, s:SummaryState, lastSeq, lines:[...last 5 txt], scheduledAt}`.
- [x] Marshal so that `omitempty` drops empty `txt` (routine events without narration) but keeps zero counts (`b:0` must be present). Use explicit non-pointer ints without `omitempty` for state.
- [x] `web/src/types/liveSummary.ts`: `LiveSummary`, `LiveSummaryState`, `LiveGameView`, `LiveSnapshot`, `SlotInfo` mirroring Go.
- [x] Golden JSON fixtures in `internal/realtime/testdata/summary/*.json` (envelope in, summary out) for at least one event of every type in §7.2. A Vitest test type-checks the same fixtures against the TS types.
- [x] Document the summary format in `docs/events.md` (Live stream section).

## Out of scope

- Hub fan-out and framing ([E5.1](E5-01-hub-core.md)).
- Client reducer consuming summaries ([E7.1a](E7-01a-use-live-stream-and-live-board-store.md)).
- `?games=` filter (handled by E5.1/E5.3).

## Technical notes

- **Packages / files:** `internal/realtime/summary.go`, `internal/realtime/summary_test.go`, `web/src/types/liveSummary.ts`.
- **Interfaces:**
  ```go
  type NameLookup interface{ DisplayName(playerID string) string }
  type SummaryState struct {
      Inn   int    `json:"inn"`
      Half  string `json:"half"`
      B     int    `json:"b"`
      St    int    `json:"st"`
      O     int    `json:"o"`
      Bases [3]int `json:"bases"`
      Score [2]int `json:"score"`
      Bat   string `json:"bat"`
      Pit   string `json:"pit"`
      PC    int    `json:"pc,omitempty"`
  }
  type Summary struct {
      G   string       `json:"g"`
      Seq int64        `json:"seq"`
      T   string       `json:"t"`
      Imp int          `json:"imp"`
      Txt string       `json:"txt,omitempty"`
      S   SummaryState `json:"s"`
  }
  ```
- **Gotcha:** keep the summary free of hidden attributes and payload internals (EV/LA not needed). The Live Board only shows state and text.
- **Gotcha:** `importance` for "big plays" (lead change, walk-off, ability triggers) is decided by the engine/narrator, not here. Summarize passes `importance` through unchanged.
- **Plan gap:** §11.4 shows a single-argument `Summarize(Envelope)`, but the envelope state carries only IDs, not display names or pitch count. This story adds the `NameLookup` argument. It also asks [E2.5](E2-05-event-emission-and-envelope.md) to include `pitchCount` (current pitcher) in `state`. If E2.5 prefers to put display names in `state`, drop `NameLookup`.

## Acceptance criteria

- [x] Unit test per event type in §7.2 (golden in/out) passes. Adding an event type without a fixture fails a coverage test that iterates the event catalog.
- [x] The §11.4 example envelope produces exactly the §11.4 example JSON (byte-for-byte after key ordering).
- [x] Typical summary payload (`data:` JSON) is ≤ 400 bytes. The test asserts p95 ≤ 400 bytes over a full simulated game's events (use an E2.8 / simcli seed or recorded fixture).
- [x] `Summarize` is deterministic and pure: same input gives identical bytes. No imports of `net`, `os`, `time`.
- [x] Zero values are serialized for `b`, `st`, `o` (not omitted).
- [x] TS types compile against all golden fixtures (`vitest` type test or `tsc --noEmit` over fixture imports).

## Test plan

- Table-driven Go tests over `testdata/summary/*.json`. `-update` flag regenerates goldens.
- Size test over a recorded game (fixture from [E7.0](E7-00-mock-sse-fixture-server.md) or a simcli run).
- Frontend: `web/src/types/__tests__/liveSummary.test.ts` imports the fixtures and asserts shape.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
