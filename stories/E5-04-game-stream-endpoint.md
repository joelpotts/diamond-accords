# E5.4 — Game stream endpoint `GET /stream/games/{id}`

| Field | Value |
|---|---|
| **Epic** | E5 — Realtime / SSE |
| **Milestone** | M2 |
| **Points** | 5 |
| **Depends on** | E5.1, E0.7, E6.1, E6.5 |
| **Blocks** | E5.5, E5.6, E7.1, E7.9 |
| **Plan refs** | §7.1, §10.4, §11.2, §11.3, §11.5, §11.6, D3, D7 |
| **Area** | backend |
| **Status** | Done |

## User story

As a viewer of a single game, I want a stream of full event envelopes that resumes exactly where I left off after a disconnect, so that the play-by-play never loses or repeats an event.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/api/stream_game.go` (sharing `sse.go` with E5.3).
- **`EventReader`** is `GameStatus`, `LastSeq` and `ListEventsAfter`, all on `*store.Store` (the first two are new, in `internal/store/events.go`), instead of `GetGame`. `Deps.Events` must be set with `Deps.Hub`.
- **One encoder:** `realtime.EncodeGameFrame(env)` builds stored frames, and the hub's `Publish` uses the same code, so a test checks they are byte-identical. `realtime.GameSnapshot` is the snapshot shape (`state` is a pointer: null before the first event).
- **`SSE_REPLAY_LIMIT`** (default 1000) is in `internal/config`.
- **Paths logged:** `snapshot`, `ring`, `db` and `db+snapshot`. A stream that waited for its game and then followed it logs both, e.g. `db+snapshot>ring`.
- **Snapshot status:** a snapshot built from the store says `scheduled`, `live` (for `in_progress`), `final`, `failed` or `aborted`.
- **Waiting for a game:** `scheduled` games, and `in_progress` games not in the hub, poll the hub every second (`Deps.StreamPoll`) with no 60 s limit. Every 10th poll also rechecks the stored status. A game that finished without the hub (fast mode) or failed is then sent from the store, and the stream goes to keepalives.
- **Republished games:** if a game reappears in the hub behind what the viewer already has (crash recovery republishing from seq 1, E3.4), frames the viewer has are skipped (`pump`'s `skipThrough`). The race detector found this case, and `TestResumeAfterRestart` now covers it deterministically.
- **Store gaps:** if the store doesn't have the whole gap yet (unflushed or missing events), the stream ends with reason `db_incomplete` rather than skip events. The client reconnects from the last seq it got.
- **Too far behind with the game in the hub:** the handler unsubscribes and subscribes again with `-1` to get the hub's snapshot.
- **Story's numbers:** in the DB-fallback acceptance test, resuming from 100 with 800 events and a 500-event ring gets 200 events from the store (101–300) and 500 from the ring, not 301.
- **Tests** (`internal/api/stream_test.go`, real hub through the real middleware):
  - an in-memory `EventReader` for most paths;
  - the real SQLite store for the DB fallback;
  - a reconnect-while-publishing test (2,000 events, a ring of 50, reconnecting after a varying number of events) checking each seq arrives once and in order, under `-race`.

`GET /api/v1/stream/games/{id}` streams **full envelopes** (§7.1) for one game. The SSE `id` is the event `seq`, so the browser's `EventSource` sends `Last-Event-ID: <seq>` automatically on reconnect (§11.1, D7).

Reconnect rules (§11.5):
- The server reads `Last-Event-ID` and replays from the game's in-memory ring buffer (last ~500 events), or falls back to the DB. If the gap is larger than the replay limit, it sends a `snapshot` instead.
- The client detects a gap (`seq > lastSeq + 1`) and closes/reopens the `EventSource` to force a resume ([E7.1](E7-01-sse-wrapper-and-use-game-stream.md)).

Message types (§11.3): `snapshot` (current state + last 50 full events; always first when there is no resume), `play`, `game_start`, `game_end`, `: keepalive` every ~20 s, `retry: 3000` once at the start.

Hub API used (§11.6, [E5.1](E5-01-hub-core.md)):

```go
func (h *Hub) SubscribeGame(gameID string, lastSeq int64) (*Subscriber, [][]byte /*backlog or snapshot*/, error)
```

E5.1 returns one of: snapshot backlog (no `Last-Event-ID`), ring backlog, "DB range needed (lastSeq, ringOldest) + ring backlog", or `ErrGameNotLive`. Because of D3 (event sourcing), every event is stored in `game_events` ([E6.1](E6-01-games-and-events-schema.md)) and readable via the cursor query from [E6.5](E6-05-event-log-pagination.md) (`ListEventsAfter(gameID, after, limit)`).

Crash recovery (§10.4): after a server restart, viewers reconnect with `Last-Event-ID`. The ring is empty until the runner fast-forwards and republishes, so the DB fallback is what makes resume work across restarts.

## Scope

- [x] Route `GET /api/v1/stream/games/{id}` in `internal/api/stream_game.go`. Reuse the SSE helpers from E5.3 (headers, `retry: 3000`, keepalive 20 s, per-write deadlines, flush).
- [x] Parse `Last-Event-ID` header (and `?lastEventId=` query fallback for manual testing). Missing or invalid means "no resume" (`lastSeq = -1`).
- [x] Every frame for this stream is `id: <seq>\nevent: <play|game_start|game_end>\ndata: <envelope JSON>\n\n`. The snapshot frame has `id: <latest seq>` and `data: {"status","state","events":[...last 50]}`.
- [x] Resume paths:
  1. **Ring hit:** write backlog frames (seq > lastSeq), then live frames.
  2. **DB fallback:** subscribe first (live frames buffer in the 256 channel), then read `(lastSeq, ringOldest)` from the store in pages of ≤ 500. Encode each as a frame, then write the ring backlog, then live frames. No gap and no duplicate.
  3. **Gap too large:** if `latestSeq - lastSeq > SSE_REPLAY_LIMIT` (default 1000), send a `snapshot` instead of replay.
- [x] Game lookup when the hub says `ErrGameNotLive`:
  - Unknown game ID (not in `games`): `404` with E0.7 error JSON `{"error":{"code":"not_found","message":"game not found"}}`. This happens before any stream bytes.
  - `scheduled` game: send a snapshot with `status:"scheduled"` and no events, then wait. The topic is created lazily (subscribe-before-start), so `game_start` arrives when the game goes live.
  - `final` game: build the snapshot from the DB (final state + last 50 events), or replay from `Last-Event-ID` from the DB, then keepalives only. The client is expected to close. Replays of finished games use REST ([E6.5](E6-05-event-log-pagination.md), [E7.8](E7-08-replay-mode.md)).
  - `in_progress` but not in the hub (recovery in progress): serve DB events after `lastSeq`, then subscribe when the topic appears (poll the hub every 1 s up to 60 s, or the hub supports lazy topics).
- [x] Handler returns on channel close (slow drop / shutdown) or request context done.
- [x] Log connect/disconnect with `game_id`, `stream=game`, resume path taken (`snapshot|ring|db|db+snapshot`).

## Out of scope

- Client-side gap detection and reopen ([E7.1](E7-01-sse-wrapper-and-use-game-stream.md)).
- Event pagination REST endpoint itself ([E6.5](E6-05-event-log-pagination.md)); this story only reuses its store query.
- Server timeout and proxy config ([E5.5](E5-05-streaming-server-config.md)).
- NATS JetStream-based resume for multi-instance deployments (§11.8). This is a future scaling path, not a story.

## Technical notes

- **Packages / files:** `internal/api/stream_game.go`, `internal/api/sse.go`, `internal/store/events.go` (reuse `ListEventsAfter`).
- **Interfaces:**
  ```go
  type GameSubscriber interface {
      SubscribeGame(gameID string, lastSeq int64) (*realtime.Subscriber, realtime.GameBacklog, error)
      Unsubscribe(*realtime.Subscriber)
  }
  type EventReader interface {
      ListEventsAfter(ctx context.Context, gameID string, after int64, limit int) ([]events.Envelope, error)
      GetGame(ctx context.Context, gameID string) (store.Game, error)
  }
  ```
- **Envelope from DB:** must be byte-equivalent to the live frame (same fields, same JSON). This relies on E6.1 storing everything needed to rebuild the envelope (`category`, `displayMs`, `tags`, `simTime`). Use one shared `realtime.EncodeGameFrame(env)` for both paths.
- **Gotcha:** the buffered event writer ([E6.2](E6-02-copy-event-writer.md)) flushes every 20 events / 5 s, so the newest events may not be in the DB yet. That is fine because they are in the ring. The DB path only needs events **older** than the ring's oldest entry.
- **Gotcha:** while reading from the DB, live frames accumulate in the 256-slot channel. Keep DB pages fast. If the channel overflows, the client is dropped and simply reconnects with a newer `Last-Event-ID`.
- **Config:** `SSE_REPLAY_LIMIT` (default 1000), `SSE_KEEPALIVE` (default 20s).

## Acceptance criteria

- [x] Every frame on this stream has `id:` equal to the envelope `seq`. The `httptest` parser verifies `id`, `event`, `data` for each record, and that `data` parses as an envelope.
- [x] No `Last-Event-ID`: first record after `retry` is `event: snapshot` with state + ≤ 50 events, then live events with `seq > snapshot id`.
- [x] **Disconnect/reconnect loses and duplicates no events:** a test client reads 100 events, disconnects, 50 more are published, and it reconnects with `Last-Event-ID: <last>`. The union of received seqs is contiguous 1..150 with no duplicates. Covered for ring, DB-fallback and DB+ring-handoff cases.
- [x] DB fallback: with a ring size of 500 and 800 published (and persisted) events, resume from seq 100 returns 101..800 in order (301 from the DB, 500 from the ring).
- [x] Gap > `SSE_REPLAY_LIMIT` produces a `snapshot` instead of replay.
- [x] Unknown game returns `404` JSON (E0.7 format) with `Content-Type: application/json`. The `final` game stream sends a DB snapshot.
- [x] After a simulated restart (empty hub, events in the DB), reconnecting with `Last-Event-ID` resumes from the DB without loss.
- [x] Keepalive every 20 s (test with an injected short interval). `retry: 3000` is the first line.
- [x] Client cancel cleans up the subscription (goroutine leak check).

## Test plan

- `httptest` integration with the real hub + fake `EventReader` (in-memory) for all resume paths.
- Integration test for the DB fallback using the real store query against a temp-file DB (`storetest.New(t)`, plain `go test`).
- Race test: publish concurrently while a client reconnects repeatedly. Assert contiguity (`-race`).
- Manual: `curl -N -H 'Last-Event-ID: 120' localhost:8080/api/v1/stream/games/<id>`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
