# E5.3 — Live stream endpoint `GET /stream/live`

| Field | Value |
|---|---|
| **Epic** | E5 — Realtime / SSE |
| **Milestone** | M2 |
| **Points** | 5 |
| **Depends on** | E5.1, E5.2, E0.7 |
| **Blocks** | E5.5, E5.6, E7.1a, E7.1b, E7.1d, E11.4 |
| **Plan refs** | §11.1, §11.2, §11.3, §11.4, §11.5, §11.6 (handler sketch), §15.3, D7 |
| **Area** | backend |
| **Status** | Done |

## User story

As a Live Board viewer, I want one SSE connection that gives me a snapshot of every active game and then streams their events, so that the whole board updates live and rebuilds itself after any reconnect.

## Context

**Revised 2026-11-09 (later, E7.1a):** the Live stream's `game_start` also carries `away`, `home` and `scheduledAt` (from `hub.Describe`, omitted when unknown), so a viewer can draw a tile for a game that starts after it connected. Other events are unchanged.

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/api` (`sse.go`, `stream_live.go`), together with E5.4.
- **Hub interface:** handlers depend on one `api.StreamHub` (`SubscribeLive`, `SubscribeGame`, `Unsubscribe`, `Done`) in `Deps.Hub`, rather than separate `LiveSubscriber`/`GameSubscriber` interfaces. The routes exist only when `Deps.Hub` is set.
- **Hub additions (E5.1):** `Subscriber.CloseReason()` (`slow`, `ended`, `shutdown`, `unsubscribed`) for the disconnect log, and `Hub.Done()`, closed by `Close`, which ends handlers not subscribed to anything.
- **Some E5.5 work done here:** `SSE_KEEPALIVE` (20s) and `SSE_WRITE_TIMEOUT` (10s) are in `internal/config`. Every write sets its own deadline. `cmd/server` registers `srv.RegisterOnShutdown(hub.Close)`, so open streams don't hold shutdown to its timeout (measured: 0.11 s with streams open). The `http.Server` timeouts, proxy samples and TLS are still E5.5.
- **No-flusher check:** the handler flushes the headers before writing any stream byte. If that returns `http.ErrNotSupported`, it responds with a JSON 500. `middleware.statusWriter.FlushError` now records a 200 only when the flush succeeds, so the log shows the 500.
- **Disconnect reasons logged:** `client_gone`, `slow`, `ended`, `shutdown`, `write_error`.
- **Docs:** the stream is documented in `docs/live-stream.md` (Endpoints), which already held the summary and snapshot formats; `docs/events.md` and `docs/api.md` link to it.
- **Leak check:** no `goleak` dependency. The cancel test checks that the hub's subscriber count drops to 0, and the slow-client test that the handler returns.
- **Keepalive test** allows 300 ms for 3 keepalives at 50 ms (the story said 200 ms), for the race detector.

`GET /api/v1/stream/live` is the Live Board's only data feed (§11.2). It carries **compact summaries** ([E5.2](E5-02-summary-projection.md)) of every active game, interleaved. Browsers allow ~6 HTTP/1.1 connections per domain, so the Live Board must never open one stream per game (§11.1).

Reconnect rules (§11.5): there is **no resume** on the live stream. Every (re)connect gets a full `snapshot` first, then live events. Events for different games interleave, and ordering is only guaranteed within a game. The client applies an event only if `seq > lastSeq[gameId]`, which also handles overlap between snapshot and live events. Because there is no resume, live frames carry **no `id:` line**, so the browser never sends `Last-Event-ID` for this stream.

Message types on this stream (§11.3): `snapshot` (first message: all active games with state + last ~5 narration lines, plus upcoming slot info), `play`, `game_start`, `game_end`, `slot`, and the comment `: keepalive` every ~20 s. `retry: 3000` is sent once at the start.

Handler sketch from §11.6:

```go
func (a *API) streamLive(w http.ResponseWriter, r *http.Request) {
    rc := http.NewResponseController(w)
    w.Header().Set("Content-Type", "text/event-stream")
    w.Header().Set("Cache-Control", "no-cache")
    w.Header().Set("X-Accel-Buffering", "no") // disable nginx buffering

    sub, snapshot := a.hub.SubscribeLive(splitGames(r.URL.Query().Get("games")))
    defer a.hub.Unsubscribe(sub)

    fmt.Fprint(w, "retry: 3000\n\n")
    w.Write(snapshot)
    rc.Flush()

    keepalive := time.NewTicker(20 * time.Second)
    defer keepalive.Stop()
    for {
        select {
        case <-r.Context().Done():
            return
        case frame, ok := <-sub.C:
            if !ok { return } // hub dropped a slow subscriber
            w.Write(frame)
            rc.Flush()
        case <-keepalive.C:
            fmt.Fprint(w, ": keepalive\n\n")
            rc.Flush()
        }
    }
}
```

## Scope

- [x] Route `GET /api/v1/stream/live` on the E0.7 `ServeMux`, handler in `internal/api/stream_live.go`.
- [x] Headers: `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `Connection: keep-alive` (HTTP/1.1 only), `X-Accel-Buffering: no`.
- [x] Write `retry: 3000\n\n`, then the snapshot frame (`event: snapshot`), and flush **immediately**, before any game event.
- [x] Forward hub frames (`play`, `game_start`, `game_end`, `slot`) as received. Return when the channel is closed (slow-subscriber drop or hub close) or the request context is done.
- [x] Keepalive comment `: keepalive\n\n` every 20 s (interval injectable for tests).
- [x] Optional filter `?games=a,b,c`: split, trim, dedupe, cap at 50 IDs. Invalid (empty after trim) means no filter. Same handler, filtered subscription.
- [x] Per-write deadline via `rc.SetWriteDeadline(time.Now().Add(writeTimeout))` before each write, after clearing the server-level deadline at the start (details in [E5.5](E5-05-streaming-server-config.md); implement the hook here).
- [x] If the `ResponseWriter` does not support flushing (`rc.Flush()` returns `http.ErrNotSupported`), respond 500 with the E0.7 error format before writing any stream bytes.
- [ ] `slot` message: `data: {"gameDay":N,"startsAt":"RFC3339","matchups":[{"gameId","away","home","scheduledAt"}]}`, produced by `hub.PublishSlot` (called by [E11.4](E11-04-scheduler-service.md); in M2 nothing calls it and the snapshot has `"slot": null`). *Not done as written: the slot shape is `{gameDay?, startsAt, games: [{g, away, home, scheduledAt?}]}` (teams as `TeamInfo`, see the E7.1d note), and nothing publishes one until E11.4.*
- [x] Structured log on connect/disconnect (`stream=live`, duration, reason: client_gone / slow / shutdown). Do not log per frame.
- [x] Document the stream in `docs/events.md` (Live stream section, message types, examples). (documented in `docs/live-stream.md`, linked from `docs/events.md`)

## Out of scope

- Hub internals ([E5.1](E5-01-hub-core.md)) and summary format ([E5.2](E5-02-summary-projection.md)).
- Server timeouts, HTTP/2 and proxy config ([E5.5](E5-05-streaming-server-config.md)).
- Frontend consumption ([E7.1a](E7-01a-use-live-stream-and-live-board-store.md)).
- Generating slot data (scheduler, [E11.4](E11-04-scheduler-service.md)).
- Authentication: the stream is public (viewers are spectators).

## Technical notes

- **Packages / files:** `internal/api/stream_live.go`, `internal/api/sse.go` (shared helpers with E5.4: header setup, keepalive loop, write-with-deadline).
- **Interfaces:** the handler depends on `type LiveSubscriber interface { SubscribeLive([]string) (*realtime.Subscriber, []byte); Unsubscribe(*realtime.Subscriber) }` for testability.
- **Frame format:** exactly
  ```
  event: play
  data: {"g":"S1-G0457","seq":183,...}

  ```
  with no `id:` line. Keepalive is a comment line starting with `:`.
- **Gotcha:** any gzip/compression middleware must skip `text/event-stream`, or flushes are buffered. Logging middleware that wraps the `ResponseWriter` must implement `Unwrap()` so `http.ResponseController` can find the `Flusher`.
- **Gotcha:** do not wrap this route with `http.TimeoutHandler`. It does not support flushing.

## Acceptance criteria

- [x] `curl -N http://localhost:8080/api/v1/stream/live` with 3 exhibition games running shows `retry: 3000`, one `snapshot`, then interleaved `play` events from all 3 games.
- [x] `httptest` test parses the `text/event-stream` body into (event, id, data) records: the first record is `retry`, the second is `event: snapshot`, and no record carries an `id:` field.
- [x] Snapshot lists every active game (and Final games of the current round) with state and ≤ 5 narration lines. With `?games=G1,G2` it lists only those two, and only their events follow.
- [x] Reconnect: closing and reopening the connection yields a fresh full snapshot reflecting the current state.
- [x] Keepalive: with a 50 ms test interval and no events, ≥ 3 `: keepalive` comments arrive within 200 ms. In production config the interval is 20 s.
- [x] Slow subscriber: a client that stops reading is disconnected by the hub, the handler returns, and the subscriber count drops. Other clients are unaffected.
- [x] Client disconnect (context cancel) unsubscribes within 100 ms (no goroutine leak; checked with `goleak` or the goroutine count).
- [x] `game_start` and `game_end` events arrive with `event: game_start` / `event: game_end`.

## Test plan

- `httptest.NewServer` + a fake hub publisher: SSE parser helper in `internal/api/ssetest` (reused by E5.4 and E5.6) that reads frames with a deadline.
- Tests: snapshot first, interleaving, filter, keepalive, slow-subscriber drop, cancel cleanup, no-flusher 500.
- Manual: `curl -N` against `make dev` with exhibition games ([E3.5](E3-05-exhibition-game-endpoint.md)).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
