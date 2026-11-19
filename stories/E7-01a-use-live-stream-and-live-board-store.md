# E7.1a — `useLiveStream` + `useLiveBoardStore`

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 5 |
| **Depends on** | E7.1, E7.10, E5.2, E7.0, E5.3 |
| **Blocks** | E7.1b, E7.1c, E7.1d, E12.2 |
| **Plan refs** | §11.2, §11.3, §11.4, §11.5, §15.2, §15.3, §17, §19.2 (E7.1a) |
| **Area** | frontend |
| **Status** | Done |

## User story

As a Live Board viewer, I want one connection that keeps an accurate, de-duplicated picture of every active game so that the board shows correct scores for all games at once.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below. Built with E7.1.
- **Server change (E5.3):** the Live stream's `game_start` now carries the new tile's `away`, `home` and `scheduledAt`. Before, only the snapshot had team info, so a game starting while a viewer was connected would have had a tile with no teams. On the TypeScript side this is `LiveGameStart`, with all three fields optional; a tile without teams has `away`/`home` `null`. Tested in `internal/realtime` (`TestLiveGameStartCarriesTeams`) and documented in `docs/live-stream.md`.
- **Tile lines:** snapshot lines are text only, because the server's `LiveGameView.lines` are strings. So `TileLine` is `{txt, seq?, t?, imp?}`, and lines from a snapshot have only `txt`.
- **Tile status:** the server never sends `scheduled` (tiles appear at `game_start`), but the type keeps it for E7.1d.
- **Reducer** (`src/stores/liveBoardReducer.ts`):
  - `reduce(state, msg, now)` mutates the state it's given (the store passes its reactive one). New tiles go in with `map.set`; existing ones are updated in place with `Object.assign`.
  - The state also has `pending` (a raw `Map`, at most 10 events per unknown game) and a `staleIgnored` counter.
  - Held events are applied after the game's `game_start`, or after a snapshot that includes the game (only those newer than it).
- **Ordering:** `order` sorts by `scheduledAt` (empty for exhibitions, so they come first), then by game id. Exhibition ids are ULIDs, so that's creation order.
- **`toDisplay(s)`** lives in the reducer module and returns `half: 'top'|'bottom'`, `awayScore`/`homeScore`, boolean bases and `pitchCount`.
- **`useLiveStream()`:**
  - a module-level reference count; the status mirror runs in a detached effect scope;
  - options only count for the call that opens the stream;
  - `liveStreamUsers()` is exposed for tests.
- **Fixture test not added:** it needs E7.0's `three-games.ndjson`. The interleaved, stale, identity and big-plays reducer tests cover the logic, and the real-server run in E7.1's note checked the board against a live game.

D7 (§2) and §11.1: over HTTP/1.1 browsers allow only ~6 connections per domain, shared across tabs. So the Live Board uses **one multiplexed stream for all games**, `GET /api/v1/stream/live`, and never one stream per tile.

**§15.2:**
- `useLiveStream()` opens **one** `EventSource` to `/api/v1/stream/live` and feeds `useLiveBoardStore`. Only one instance per tab (shared via the store, not opened per tile).
- `useLiveBoardStore` (Pinia): `Map<gameId, TileState>` (state, last few narration lines, status `live`/`final`), a capped big-plays ticker list, and next-slot info. A reducer applies `snapshot` / `play` / `game_start` / `game_end` / `slot`, ignoring events with `seq <= lastSeq[gameId]`.

**Live stream messages (§11.3):** `snapshot` (array of all active games: state + last ~5 narration lines each, plus upcoming slot info; always first after connecting), `play` (summary), `game_start` (adds a tile, with lineups/starting pitchers summary), `game_end` (final state, tile shows "Final"), `slot` (next game-day start time and matchups), `: keepalive`.

**Summary payload (§11.4):**

```
event: play
data: {"g":"S1-G0457","seq":183,"t":"hit","imp":2,"txt":"Rivera lines one into the left-center gap!","s":{"inn":6,"half":"T","b":1,"st":2,"o":1,"bases":[1,0,0],"score":[3,2],"bat":"Rivera","pit":"Okafor","pc":78}}
```

| Key | Meaning |
|---|---|
| `g` | game ID |
| `seq` | per-game sequence (client dedupes per game) |
| `t` | event type |
| `imp` | importance 0–3 (drives tile highlight and the "Around the League" ticker) |
| `txt` | narration |
| `s` | inning, half, balls, strikes, outs, bases occupied, score [away, home], batter & pitcher display names, pitch count |

**Reconnect & ordering (§11.5):** no resume on the live stream. Every (re)connect gets a full `snapshot`, then live `play` events. Ordering is guaranteed only within a game. Apply an event only if `seq > lastSeq[gameId]`, which also handles overlap between snapshot and live events. Gaps on the live stream are tolerated (each summary carries full minimal state), so no reopen is needed.

Snapshot / `game_start` / `game_end` / `slot` data shapes are those documented by [E7.0](E7-00-mock-sse-fixture-server.md) in `docs/events.md` and typed in `web/src/types/liveSummary.ts` ([E7.10](E7-10-app-shell-and-api-client.md)). Build entirely against the mock. The real endpoint is [E5.3](E5-03-live-stream-endpoint.md).

## Scope

- [x] `web/src/stores/liveBoard.ts`, `useLiveBoardStore`:
  - `tiles: Map<string, TileState>` where `TileState = { gameId, status: 'scheduled'|'live'|'final', away: TeamMeta, home: TeamMeta, scheduledAt, lastSeq, s: LiveSummary['s'], lines: {seq,t,imp,txt}[] /* cap 5 */, lastImpAt?: number, lastBigPlaySeq?: number }`.
  - `order: string[]`, the tile ids sorted by `scheduledAt` then `gameId` (stable). Recomputed only when tiles are added or removed, never on `play`.
  - `bigPlays: {g, seq, t, imp, txt, inn, half, at}[]`, newest first, cap 20, de-duplicated by `(g, seq)`. Fed by `play` events with `imp >= 2` (UI in [E7.1c](E7-01c-big-plays-ticker.md)).
  - `nextSlot: SlotInfo | null`, `connection: SseStatus`, `snapshotAt: number | null`.
- [x] Pure reducer `web/src/stores/liveBoardReducer.ts`: `reduce(state, msg)` for each message kind, unit-testable without Pinia. The store delegates to it.
  - `snapshot`: rebuild tiles from the snapshot. Keep existing entry objects for games still present (mutate in place so tile components keep their reactive reference), drop games not present, set `lastSeq` from the snapshot, set `nextSlot`. The ticker is not cleared.
  - `play`: ignore if the tile is unknown (log it) or `seq <= lastSeq`. Otherwise update `s`, push the line (cap 5), set `lastSeq`, and on `imp >= 2` set `lastImpAt` and append to `bigPlays`.
  - `game_start`: add the tile (`status: 'live'`), or update it if it exists. Recompute `order`.
  - `game_end`: set `status: 'final'`, apply the final state. The tile stays (removal rules are in [E7.1d](E7-01d-between-rounds-state.md)).
  - `slot`: set `nextSlot`.
- [x] `web/src/realtime/useLiveStream.ts`: singleton per tab. A module-level reference count opens the `EventSource` on the first consumer and closes it when the last consumer unmounts. Uses `sse.ts` from [E7.1](E7-01-sse-wrapper-and-use-game-stream.md). Writes connection status into the store.
- [x] Selector helpers: `useTile(gameId)` returns a computed for that single entry, so components never touch the whole map.

## Out of scope

- Tile and grid rendering and the status indicator: [E7.1b](E7-01b-live-board-page.md).
- Ticker UI and highlight animation: [E7.1c](E7-01c-big-plays-ticker.md).
- Between-rounds display and countdown: [E7.1d](E7-01d-between-rounds-state.md).
- `?games=` favourites filter (optional per §11.2, not planned for v1).

## Technical notes

- **Reactivity for per-tile re-render (§15.3):** store tiles in a `reactive(new Map())` whose values are themselves reactive objects. On `play`, **mutate the existing entry's fields**. Do not `map.set(id, newObject)`, because that triggers the map's iteration dependency and re-renders the grid. The grid iterates `order` (a separate array), and each tile reads only `tiles.get(id)`.
- **Batching:** about 15 messages/s is fine with Vue's scheduler. Do not add debouncing that delays state.
- **Ticker time:** summaries carry no timestamp, so stamp `at = Date.now()` on receipt. On `snapshot`, do not add historical lines to `bigPlays` (it would flood the ticker on every reconnect).
- **Score order:** `s.score` is `[away, home]` and `s.half` is `'T'|'B'`. Convert them in one place (`toDisplay(s)`).
- **Gotchas:** an unknown `g` on `play` can happen if a `game_start` was missed during a reconnect race. Keep the event in a small pending buffer per game (max 10) and apply it after the tile appears, or drop it if the next snapshot covers it.

## Acceptance criteria

- [x] Reducer test with **interleaved** events from 3 games: final tile states equal the last applied summary of each game.
- [x] Reducer test with **duplicated** and stale seqs (snapshot at seq 50, then `play` 49, 50, 51): only 51 is applied.
- [x] Reconnect: a second `snapshot` rebuilds the board, removes games no longer present, and preserves the identity of entry objects for games that remain.
- [x] `bigPlays` contains only `imp >= 2` events, newest first, capped at 20, with no duplicate `(g, seq)`.
- [x] Mounting two components that call `useLiveStream()` creates exactly one `EventSource`. Unmounting both closes it.
- [x] Applying a `play` to game A does not change `order` and does not replace any map entry (asserted by object identity).
- [ ] Against E7.0 (`three-games.ndjson`, 10×), the store ends with all games `final` and scores matching the fixture's final envelopes. *Not done: E7.0 was cancelled. Checked against the real server instead (see E7.1's note); the reducer tests cover the logic.*

## Test plan

- Vitest: reducer tests (table-driven message sequences), store tests, `useLiveStream` singleton and ref-count tests using `FakeEventSource` from E7.1.
- Fixture-driven test: stream all `play` lines from `three-games.ndjson` through the reducer, comparing against `realtime.Summarize` outputs embedded by E7.0.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
