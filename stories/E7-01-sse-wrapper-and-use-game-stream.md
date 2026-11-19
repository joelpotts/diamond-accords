# E7.1 — `sse.ts` wrapper + `useGameStream`

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E7.10, E7.0, E2.5, E5.4 |
| **Blocks** | E7.1a, E7.8, E7.9, E12.5 |
| **Plan refs** | §7.1, §11.2, §11.3, §11.5, §15.2, §17 |
| **Area** | frontend |
| **Status** | Done |

## User story

As a viewer of a single game, I want the page to receive every event in order, without duplicates and recovering from dropped connections, so that the feed and scoreboard are always correct.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below. Built together with E7.1a.
- **No E7.0 mock:** it isn't built, so `/__mock/skip` wasn't used. Instead, a throwaway Vitest run used Node's `EventSource` against the real Go server (E5.4) with a live exhibition at pace 0.02. One `play` event was dropped on purpose. The store detected exactly one gap and reopened with `?lastEventId=<the previous seq>`. It finished `final` with contiguous seqs and no duplicates, and the Live Board tile ended on the same seq. The Playwright version waits for E7.9's page.
- **`createSseConnection(url, handlers, opts)`:**
  - Handlers are passed as one typed object (`SseHandlers<M>`, keyed by event name) instead of an `on()` method.
  - It also returns `parseErrors`.
  - `opts.params()` supplies the query for the first connection and the wrapper's own retries, so a retry after the browser gives up resumes from the store's `lastSeq`. `reopen(params)` overrides it for that one connection.
  - Backoff: 1 s, 2 s, 5 s, 10 s, then every 30 s; a successful open resets it.
  - Messages from a replaced connection are ignored.
- **Store status** is `'pregame' | 'live' | 'final' | 'failed' | 'aborted'`, adding the two terminal statuses the server's snapshot can report.
- **`applySnapshot(snap, seq?)`:** `lastSeq` is the snapshot's SSE id when given (a scheduled game's snapshot has id 0 and no events), else its latest event.
- **`markFinal()`** takes no argument, since `applyEvent` already sets `final` on `game_end`.
- **`events`** is a `shallowReactive` array (the envelopes themselves aren't made reactive), capped at 1000.
- **`byInning`** groups by half-inning, keyed `"6-top"`.
- **Pinia ids** are `game:<id>`, defined lazily per game. `disposeGameStore` calls `$dispose`, deletes the state, and runs when the stream's scope ends, unless `useGameStream(id, { disposeStore: false })` (for replay).
- **Gap-loop protection:** the same `lastSeq` gapping twice in a row reopens without `lastEventId`, for a snapshot, and logs a warning.
- **Types:**
  - envelopes are the generated `EngineEvent` (E7.10 note);
  - the snapshot is `GameStreamSnapshot` from `src/types/api.ts`;
  - the message map is `GameStreamMessages` in `useGameStream.ts`.
- **Test helpers:** `src/test/fakeEventSource.ts` (`open`, `emit`, `fail`, `instances`, `urls()`) and `src/test/envelopes.ts`.

D7 (§2): SSE for all live delivery. The browser's native `EventSource` reconnects automatically and sends `Last-Event-ID`, which the server maps onto the event `seq`.

**§15.2:**
- `src/realtime/sse.ts`: a thin wrapper around `EventSource` with typed listeners per `event:` name, connection status (`connecting` / `open` / `reconnecting`), JSON parsing, and closing on unmount.
- `useGameStream(gameId)` opens `/api/v1/stream/games/{id}`, dedupes by `seq`, and detects gaps, reopening the connection to force a `Last-Event-ID` resume.
- `useGameStore` (Pinia), one per game. **The same store powers live and replay** (replay feeds stored events through a client-side pacer, [E7.8](E7-08-replay-mode.md)).

**Game stream protocol (§11.2–§11.5):**
- Messages: `snapshot` (first message after connect: current state + last 50 full events), `play` (one full envelope, SSE `id: <seq>`), `game_start`, `game_end`, comment `: keepalive` (~20 s), `retry: 3000` at start.
- On reconnect the server reads `Last-Event-ID` and replays from its ring buffer (~500 events) or the DB. If the gap is too large it sends a `snapshot` instead.
- Client rule: apply an event only if `seq > lastSeq`. If `seq > lastSeq + 1`, there is a gap, so close and reopen the `EventSource` to force a resume.

Envelope fields used here (§7.1): `gameId`, `seq`, `type`, `importance`, `state` (state **after** the event: inning, half, outs, balls, strikes, bases, score, batterId, pitcherId), `narration`, `displayMs`, `source`, `tags`, `payload`. Types come from `web/src/types/events.ts` ([E7.10](E7-10-app-shell-and-api-client.md)).

Build and test against the mock server [E7.0](E7-00-mock-sse-fixture-server.md). The real endpoint is [E5.4](E5-04-game-stream-endpoint.md).

## Scope

- [x] `web/src/realtime/sse.ts`: `createSseConnection(url, handlers, opts)` returning `{ status: Ref<SseStatus>, close(), reopen(params?) }`.
  - `SseStatus = 'connecting' | 'open' | 'reconnecting' | 'closed'`.
  - Typed handlers: `on<K extends string>(event: K, fn: (data: Msg[K], lastEventId: string) => void)`. Parse `data` as JSON. On a parse error, log it, count it and skip the message without throwing.
  - Map `EventSource` states: `onopen` → `open`. `onerror` with `readyState === CONNECTING` → `reconnecting`. `readyState === CLOSED` (the browser gave up, e.g. HTTP 4xx/5xx or wrong content type) → wrapper-level retry with backoff (1 s, 2 s, 5 s, max 30 s) and status `reconnecting`. After `close()` → `closed`.
  - Injectable `EventSource` constructor (for tests).
- [x] `web/src/stores/game.ts`: `useGameStore(gameId)` (Pinia store id `game:<id>`):
  - state: `lastSeq`, `state: GameStateSnapshot | null`, `events: Envelope[]` (chronological, capped at 1000 with the oldest dropped; feed and line score keep their own aggregates), `status: 'pregame' | 'live' | 'final'`, `mode: 'live' | 'replay'`.
  - actions: `applySnapshot({state, events})` (replaces everything, sets `lastSeq` to the max seq), `applyEvent(env)` returns `'applied' | 'duplicate' | 'gap'` (applies only if `seq === lastSeq + 1`. If `seq <= lastSeq` it is a duplicate and ignored. If `seq > lastSeq + 1` it returns `gap` and does not apply), `markFinal(env)`, `reset()`.
  - getters: `latest`, `byInning`, `currentBatterId`, `currentPitcherId`.
- [x] `web/src/realtime/useGameStream.ts`: `useGameStream(gameId: Ref<string> | string)` creates the connection, routes `snapshot`/`play`/`game_start`/`game_end` into the store, and on `gap` calls `reopen({ lastEventId: store.lastSeq })`. It exposes `{ status, store }`, closes on `onScopeDispose`, and re-subscribes when `gameId` changes.
- [x] Resume parameter: reopening appends `?lastEventId=<lastSeq>`, because a newly constructed `EventSource` cannot set the `Last-Event-ID` header (only the browser's own auto-reconnect sends it). Coordinate with E5.4 so the server accepts the query parameter as a fallback for the header. E7.0 already does.
- [x] Track a metric-like counter in the store (`gapsDetected`, `duplicatesIgnored`) for debugging and tests.

## Out of scope

- Live Board stream and store: [E7.1a](E7-01a-use-live-stream-and-live-board-store.md).
- Rendering (scorebug, feed, etc.): [E7.2](E7-02-scorebug.md) to [E7.6](E7-06-line-score-box-score.md), composed in [E7.9](E7-09-live-game-page.md).
- Replay pacing: [E7.8](E7-08-replay-mode.md).

## Technical notes

- **Packages / files:** `web/src/realtime/sse.ts`, `web/src/realtime/useGameStream.ts`, `web/src/stores/game.ts`, tests in `web/src/realtime/__tests__/` and `web/src/test/fakeEventSource.ts` (reused by E7.1a).
- **FakeEventSource:** a test double with `emit(event, data, id?)`, `fail(readyState)`, `open()`, and a record of constructed URLs, so tests can assert the reopen URL.
- **Snapshot vs. events overlap:** after a resume the server may resend events already applied. The duplicate rule handles that. A fresh `snapshot` always replaces store state wholesale (it is authoritative).
- **Gap loop protection:** if two consecutive reopens produce the same gap, fall back to reopening without `lastEventId` (forcing a snapshot) and log a warning.
- **Pinia per-game store:** use a factory `defineStore(\`game:${id}\`, …)` or a single store keyed by id. Either is fine, but disposal must free events when the user leaves the page (`store.$dispose()` on unmount unless replay reuses it).
- **Gotchas:** never use deep watchers over `events`. Push into the array and let components read slices. Keep `applyEvent` pure enough to unit-test without a component.

## Acceptance criteria

- [x] Duplicates: feeding seq 1,2,3,2,3,4 results in exactly 4 applied events and `duplicatesIgnored === 2`.
- [x] Gap: feeding seq 1,2,5 does not apply 5, and reopens the connection once with `lastEventId=2` in the URL. Feeding 3,4,5 after that brings the store to `lastSeq === 5` with no duplicates.
- [x] A `snapshot` arriving after events replaces the state and sets `lastSeq` to the snapshot's last seq.
- [x] Status transitions `connecting → open → reconnecting → open` are reflected in `status` when the fake source errors and recovers. `close()` sets `closed` and no further reconnects happen.
- [x] A malformed JSON `data` line does not throw and does not change store state.
- [x] Unmounting the component that called `useGameStream` closes the `EventSource` (no leaked connections across route changes).
- [ ] Against E7.0: open a game stream, call `/__mock/skip` to cause a gap, and the store recovers to contiguous seqs (Playwright or a manual check documented in the PR). *Not done: E7.0 was cancelled. Gap recovery was checked against the real server instead (a dropped event, then a reopen with `?lastEventId=`; see the note), and is covered by the `useGameStream` unit tests.*
- [x] Matches §17: "game feed gap detection" covered by Vitest with a mocked `EventSource`.

## Test plan

- Vitest unit tests for `sse.ts` (status mapping, JSON parsing, backoff timing with `vi.useFakeTimers()`), `stores/game.ts` (apply/duplicate/gap/snapshot), and `useGameStream` (wiring, reopen URL, dispose on unmount) using `FakeEventSource`.
- Playwright (in E7.9's suite) against E7.0: `/__mock/disconnect` and `/__mock/skip` recover without a page refresh.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
