# E5.1 — Hub core

| Field | Value |
|---|---|
| **Epic** | E5 — Realtime / SSE |
| **Milestone** | M2 |
| **Points** | 5 |
| **Depends on** | E2.5, E5.2 |
| **Blocks** | E5.3, E5.4, E5.5, E5.6, E14.1, E14.2, E3.5, E6.7 |
| **Plan refs** | §4.2, §7.1, §10.5, §11.3, §11.5, §11.6, §11.7, §17 (Realtime row), D3, D7 |
| **Area** | backend |
| **Status** | Done |

## User story

As a game runner, I want to publish each event to an in-process hub that fans it out to every interested SSE viewer without ever blocking me, so that live games keep their pace no matter how many viewers (or how slow they are) are connected.

## Context

**Revised 2026-11-09 (later, E5.3/E5.4):** the stream handlers added `Subscriber.CloseReason()`, `Hub.Done()`, `realtime.EncodeGameFrame` (shared with `Publish`) and the exported `realtime.GameSnapshot`. `Close` is now explicitly safe to call twice (`cmd/server` calls it at HTTP shutdown and again after the games stop).

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/realtime` (`hub.go`, `frame.go`, `ring/ring.go`):
- **`SubscribeGame(id, lastSeq) (*Subscriber, Backlog, error)`** where `Backlog{FromDB *SeqRange, Frames [][]byte}`: `FromDB` (`{After, UpTo}`, inclusive) is the range to read from the store before `Frames`. `SubscribeLive(filter) (*Subscriber, []byte)` returns the snapshot frame.
- **`Subscriber.C`** is a receive-only channel; the hub closes it on drop, unsubscribe, topic expiry or `Close`.
- **Team info:** `Hub.Describe(gameID, GameInfo)` supplies a tile's teams and `scheduledAt` (events carry only team IDs). E3.5 calls it before starting a game.
- **Metrics:** `Stats()` only (game/live subscribers, slow disconnects, frames encoded, active games); no `Metrics` interface yet. E14.1 can poll it or add one.
- **Grace period:** no background goroutine. `Publish` runs `Sweep()` at most once a second, and `Sweep` is exported (tests, shutdown). An expired topic's subscribers are closed.
- **Out-of-order publish** (a seq that doesn't follow the game's latest) is logged and dropped, never panics: the ring requires contiguous seqs.
- **Options:** `Encode` (inject a counting encoder in tests) and `Logger`, besides the listed sizes, `Grace` and `Now`.
- **Tests under `-short`** (CI runs `-race -short`): the 15-game concurrency test uses 200 events a game and the handoff test 200 iterations; full runs use the story's 1,000. The publish-timing limit is relaxed 20× under the race detector.
- Measured: 10,000 publishes ≈ 45 ms; one publish to 500 subscribers ≈ 81 µs.
- Documented in `docs/live-stream.md` ("The hub").

The Realtime Hub (`internal/realtime`) sits between runners and the SSE HTTP handlers (§4.2). Runners call `Publish(env)` for every narrated envelope (§10.1). The hub keeps two kinds of topics (D7):

- **Per-game topics**: full envelopes (§7.1) for the single-game view. Each keeps a ring buffer of the last ~500 pre-encoded frames so reconnecting clients can resume from `Last-Event-ID` (§11.5).
- **One Live topic**: compact summaries (`realtime.Summarize`, [E5.2](E5-02-summary-projection.md)) of every active game, plus a `latest` view per game used to build the snapshot sent on connect.

Each event is **encoded once per topic** (one full frame, one summary frame). The same `[]byte` is then sent to every subscriber (§11.6, §11.7). Publishing is non-blocking: each subscriber has a bounded channel (256). If the channel is full, that subscriber is disconnected (channel closed). The game is never slowed down. The browser's `EventSource` reconnects and gets a fresh snapshot (§10.5).

Hub design from §11.6 (starting point; field types may be refined):

```go
type Hub struct {
    mu     sync.RWMutex
    games  map[string]*GameTopic      // per-game: full envelopes
    live   *LiveTopic                 // all games: summaries
}

type GameTopic struct {
    subs  map[*Subscriber]struct{}
    ring  *ring.Buffer[[]byte]        // pre-encoded SSE frames, indexed by seq
    state GameState
}

type LiveTopic struct {
    subs   map[*Subscriber]struct{}
    latest map[string]LiveGameView    // gameID -> state + recent lines (for snapshots)
}

type Subscriber struct {
    C chan []byte                     // bounded (e.g. 256); full => disconnect
}

func (h *Hub) Publish(env Envelope)
func (h *Hub) SubscribeGame(gameID string, lastSeq int64) (*Subscriber, [][]byte /*backlog or snapshot*/, error)
func (h *Hub) SubscribeLive(filter []string) (*Subscriber, []byte /*snapshot frame*/)
func (h *Hub) Unsubscribe(*Subscriber)
```

SSE message types the hub must produce frames for (§11.3):

| `event:` | Stream | Meaning |
|---|---|---|
| `snapshot` | both | Live: array of all active games (state + last ~5 narration lines each) plus upcoming slot info. Game: current state + last 50 full events. Always the first message after connecting. |
| `play` | both | One game event (summary on Live, full envelope on game stream). |
| `game_start` | both | A game went live: Live Board adds a tile (lineups/pitchers summary). |
| `game_end` | both | Final state; Live Board marks the tile "Final". |
| `slot` | live | Next game-day slot info (start time, matchups) for the countdown between rounds. |

Envelope (§7.1, defined in [E2.5](E2-05-event-emission-and-envelope.md)) fields used here: `gameId`, `seq`, `type`, `importance`, `state` (state **after** the event), `narration`.

## Scope

- [x] `internal/realtime/ring`: generic fixed-capacity ring buffer `Buffer[T]` indexed by `seq`, with `Push(seq int64, v T)`, `Since(afterSeq int64) ([]T, ok bool)` (ok=false when `afterSeq` is older than the oldest retained entry minus one), `Last(n int) []T`, `OldestSeq()`, `LatestSeq()`.
- [x] `internal/realtime/frame.go`: SSE framing helpers. `EncodeFrame(event string, id *int64, data []byte) []byte` produces `id: <seq>\nevent: <name>\ndata: <json>\n\n`. Data must be single-line JSON (no raw newlines). Live frames carry **no** `id:` line.
- [x] Event-name mapping: envelope `type == "game_start"` -> `game_start`, `type == "game_end"` -> `game_end`, everything else -> `play`.
- [x] `Hub` with `Publish`, `SubscribeGame`, `SubscribeLive`, `Unsubscribe`, `PublishSlot(SlotInfo)` and `Close()`.
- [x] `Publish`: create the game topic lazily on first event. Encode the full frame once (game topic, into ring + all game subs) and the summary frame once (live topic, to all live subs whose filter matches). Update `GameTopic.state` and `LiveTopic.latest[gameID]` (state + last 5 narration lines, status `live`/`final`, team info captured from `game_start`).
- [x] Non-blocking fan-out: `select { case sub.C <- frame: default: drop(sub) }`. `drop` removes the subscriber and closes its channel exactly once (`sync.Once`), and increments a slow-disconnect counter.
- [x] `SubscribeGame(gameID, lastSeq)`, atomically under the topic lock (so there is no gap or overlap between backlog and live frames):
  - `lastSeq < 0` (no `Last-Event-ID`): return a `snapshot` frame (current state + last 50 full envelopes) as the backlog.
  - `lastSeq` covered by the ring: return the ring frames with `seq > lastSeq`.
  - `lastSeq` older than the ring: return a typed result telling the caller to fetch `(lastSeq, ringOldest)` from the DB (DB fallback is implemented in [E5.4](E5-04-game-stream-endpoint.md)), plus the full ring as the trailing backlog.
  - Unknown/inactive game: return `ErrGameNotLive` (the handler decides what to do).
- [x] `SubscribeLive(filter)`: register the subscriber and build the `snapshot` frame from `latest` (filtered by game IDs when `filter` is non-empty) and the last `SlotInfo`.
- [x] Topic lifecycle: on `game_end`, keep the game topic for a grace period (configurable, default 2 min) so late resumers still get the tail. Keep the Live `latest` entry as a "Final" tile until the next `PublishSlot` / next round starts (§15.3 lifecycle), then evict.
- [x] `Close()`: closes every subscriber channel (used by graceful shutdown, [E5.5](E5-05-streaming-server-config.md) / [E14.2](E14-02-graceful-shutdown.md)). Publishing after `Close` is a no-op.
- [x] Expose a `Stats()` snapshot (subscribers per stream type, slow disconnects, frames encoded, active topics) or accept a small `Metrics` interface with a no-op default so [E14.1](E14-01-metrics-dashboards.md) can wire Prometheus without the hub importing it.
- [x] Hub constructor options: subscriber buffer size (default 256), ring size (default 500), snapshot event count (default 50), live lines per game (default 5), clock injection for the grace period (tests).

## Out of scope

- HTTP handlers, keepalive, `retry:` ([E5.3](E5-03-live-stream-endpoint.md), [E5.4](E5-04-game-stream-endpoint.md)).
- DB fallback reads (E5.4 using the store query from [E6.5](E6-05-event-log-pagination.md)).
- The summary projection itself ([E5.2](E5-02-summary-projection.md)); the hub just calls it.
- Who publishes `slot` messages (scheduler, [E11.4](E11-04-scheduler-service.md)); the hub only exposes `PublishSlot`.
- Multi-instance fan-out via NATS/Redis (§11.8). This is a future scaling path, **not a story** in this backlog.

## Technical notes

- **Packages / files:** `internal/realtime/hub.go`, `internal/realtime/topic.go`, `internal/realtime/frame.go`, `internal/realtime/ring/ring.go`.
- **Interfaces:** the runner should depend on a narrow interface, for example `type Publisher interface { Publish(Envelope) }`, so `runner` tests can use a fake. The engine must never import `realtime`.
- **Locking:** a hub-level `RWMutex` for the topic maps, plus a per-topic mutex for subscriber sets and ring. Encode **outside** the subscriber loop but inside the topic lock, so ring order equals publish order. Never do blocking sends while holding a lock.
- **Ordering:** per-game publish order is the runner's order (one goroutine per game). Across games, frames interleave. Ordering is only guaranteed within a game (§11.5).
- **Snapshot frame for the game stream:** `id: <latestSeq>` so the browser's next `Last-Event-ID` resumes after it. Data `{"state": <state>, "events": [<last 50 envelopes>], "status": "live"|"final"}`.
- **Live snapshot data:** `{"games": [LiveGameView...], "slot": SlotInfo|null}`. The exact `LiveGameView` JSON is shared with E5.3 and the TS type in E5.2/E7.1a.
- **Gotcha:** closing a channel the handler is selecting on is fine (`ok == false`). Sending on a closed channel panics, so drop/unsubscribe must remove the sub from the set under lock **before** closing.
- **Gotcha:** `Publish` gets called by up to `maxConcurrentGames` (e.g. 50) goroutines concurrently. The live topic is a shared hot spot, so keep its critical section tiny.

## Acceptance criteria

- [x] `Publish` never blocks: a test with one subscriber that never reads plus 10,000 publishes completes in < 100 ms, and that subscriber's channel is closed after 256 buffered frames.
- [x] Encode once: with 1 and with 1,000 subscribers, the encoder is called exactly once per topic per event (2 encodes per event: full + summary). Verify with an injected counting encoder.
- [x] All subscribers of a topic receive the **same** `[]byte` backing array (pointer equality check in test).
- [x] A slow subscriber being dropped does not affect delivery to other subscribers of the same topic (they receive all frames in order).
- [x] Ring buffer: after 600 events, `SubscribeGame(id, 150)` returns exactly frames 151..600. `SubscribeGame(id, 50)` reports DB fallback needed for seq 51..100 plus the ring 101..600.
- [x] `SubscribeGame(id, -1)` returns a single `snapshot` frame with the current state and the last 50 envelopes.
- [x] Backlog/live handoff: concurrently publishing while subscribing never produces a gap or duplicate seq (run with `-race`, 1,000 iterations).
- [x] `SubscribeLive([]string{"G1","G3"})` only receives frames for G1 and G3. The snapshot only lists those games.
- [x] Live snapshot contains every active game with its latest state and at most 5 recent narration lines, plus the last slot info.
- [x] `game_start` / `game_end` envelopes are framed with `event: game_start` / `event: game_end`. All other types use `event: play`.
- [x] After `Close()`, all subscriber channels are closed and further `Publish` calls are no-ops (no panic).
- [x] `go test -race ./internal/realtime/...` passes.

## Test plan

- Unit tests for `ring.Buffer` (wraparound, `Since` edge cases at oldest-1/oldest/latest, empty buffer).
- Unit tests for `EncodeFrame` (exact bytes, no `id:` when nil, JSON with embedded newlines rejected or escaped).
- Hub tests with fake subscribers: snapshot contents, resume ranges, filter, slow-subscriber disconnect, encode-once counter, lifecycle (grace period with fake clock), `Close`.
- Concurrency test: 15 publisher goroutines × 1,000 events, 50 subscribers, assert per-game in-order delivery with `-race`.
- Benchmark `BenchmarkPublish_500Subs` to feed [E5.6](E5-06-sse-load-test.md) expectations.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
