# Live stream format

Two SSE endpoints serve games to browsers: [the Live stream](#get-apiv1streamlive) (every game, summaries) and [the game stream](#get-apiv1streamgamesid) (one game, full envelopes). Both are public.

The Live Board subscribes to one SSE stream, `GET /api/v1/stream/live` (E5.3), that carries every active game at once (D7). To keep it light (~15 games × ~1 event/sec ≈ 4–6 KB/s), each event is reduced to a compact **summary** by `realtime.Summarize` (`internal/realtime/summary.go`, E5.2). The single-game stream (E5.4) carries full envelopes instead ([events.md](events.md)).

TypeScript mirror: `web/src/types/liveSummary.ts`. Version: `realtime.SummaryVersion` = **1**.

## Summary (`event: play`, `game_start`, `game_end`)

```
event: play
data: {"g":"S1-G0457","seq":183,"t":"hit","imp":2,"txt":"Rivera lines one into the left-center gap!","s":{"inn":6,"half":"T","b":1,"st":2,"o":1,"bases":[1,0,0],"score":[3,2],"bat":"Rivera","pit":"Okafor","pc":78}}
```

| Key | Meaning |
|---|---|
| `g` | game ID |
| `seq` | the event's per-game sequence; clients dedupe on it per game |
| `t` | event type, as in the envelope |
| `imp` | importance 0–3, passed through from the envelope (drives tile highlights and the ticker) |
| `sub` | a custom event's subtype (`flavor_event`, `ability_triggered`, …; E8.3); absent for other events |
| `ab` | on `ability_triggered`, the ability's ID (`clutch_gene`), for the big-plays ticker's chip (E9.4) |
| `rbi` | on `home_run`, the runs it scores (`1`-`4`); absent for other events. `s` is still the state at the home run, before those runs; the ticker adds `rbi` to the batting side's score and folds the `run_scored` events that follow into the home run's entry (E7.1e) |
| `txt` | narration; absent when the event has none |
| `s.inn`, `s.half` | inning, `"T"` or `"B"` |
| `s.b`, `s.st`, `s.o` | balls, strikes, outs: always present, even when 0 |
| `s.bases` | `[first, second, third]`, 1 when occupied |
| `s.score` | `[away, home]` |
| `s.bat`, `s.pit` | batter's and pitcher's display names (last name, or the nickname), from the game's `lineups_announced` |
| `s.pc` | the current pitcher's pitch count; absent when 0 |

On `game_start` the Live stream adds the new tile's `away` and `home` (`{id, abbrev, colors}`) and `scheduledAt`, when the server knows them, so a viewer connected before the game started can draw its tile. Other events never carry them.

The state is the state **after** the event. A typical summary is ~200 bytes (p95 ≈ 220 in a simulated game; the limit is 400).

Golden fixtures, one per event type: `internal/realtime/testdata/summary/<type>.json`, each holding an envelope and its summary. `go test ./internal/realtime -update` regenerates them and the typed TypeScript sample `web/src/types/liveSummary.sample.ts`, which Vitest compares with the fixtures.

## Snapshot (`event: snapshot`)

The first message after connecting: every active game's tile, plus the next slot.

```json
{"games": [LiveGameView, ...], "slot": SlotInfo | null}
```

`LiveGameView`: `{g, status: "live"|"final", away: {id, abbrev, colors}, home: {...}, s: <summary state>, lastSeq, lines: [latest narration, oldest first, at most 5], scheduledAt?}`.

`SlotInfo` (`event: slot`, between game-day rounds): `{gameDay?, startsAt, games: [{g, away, home, scheduledAt?}]}`. The browser counts down to `startsAt`, and the first `game_start` of the slot clears the last round's finals.

## The hub

`realtime.Hub` (`internal/realtime/hub.go`, E5.1) sits between the runners and the SSE handlers. Runners call `Publish(envelope)` for every narrated event; the game-stream handler (E5.4) calls `SubscribeGame`, the Live-stream handler (E5.3) `SubscribeLive`.

- **Encode once:** each event is encoded once for its game topic (the full envelope, `id: <seq>`) and once for the Live topic (the summary, no `id:`). The same bytes go to every subscriber.
- **Never blocks:** each subscriber has a queue of 256 frames. When it's full the subscriber is dropped (its channel closed); the browser's `EventSource` reconnects and gets a fresh snapshot. The game is never slowed.
- **Resuming a game stream:** each game keeps its last 500 frames. `SubscribeGame(id, lastSeq)` returns, under the same lock that orders publishing (so there is no gap and no repeat):
  - with no `Last-Event-ID` (`-1`): one `snapshot` frame, `{"state", "events": [last 50 envelopes], "status"}`, whose `id` is the latest seq;
  - a `lastSeq` the ring still covers: the frames after it;
  - an older `lastSeq`: `FromDB` (the range to read from the stored log first, E5.4), then the whole ring.
  - A game the hub doesn't have returns `ErrGameNotLive`.
- **Team info:** events carry team IDs only, so whoever starts a game calls `Describe(gameID, GameInfo{Away, Home, ScheduledAt})` first, for the Live Board tile.
- **Lifecycle:** after `game_end` a game's topic stays for a 2-minute grace period (late resumers get the tail), then is swept and its subscribers closed. A scheduled game's "Final" tile stays on the Live Board until the next `PublishSlot`. An ad-hoc game's (an exhibition, with no `scheduledAt`) is removed with its topic, since no slot will clear it; the browser drops it on the same 2-minute schedule. `Close()` closes every subscriber (shutdown).

## Endpoints

Both streams share `internal/api/sse.go`:

- **Headers:** `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `X-Accel-Buffering: no` (nginx must not buffer), and `Connection: keep-alive` on HTTP/1.1 only.
- **First line:** `retry: 3000`, so a dropped browser reconnects after 3 s.
- **Keepalive:** a `: keepalive` comment every `SSE_KEEPALIVE` (20 s) on every stream, busy or idle.
- **Write deadline:** the route lifts the API's 30 s request deadline and sets `SSE_WRITE_TIMEOUT` (10 s) before each write instead. A client that stops reading is cut off after 10 s; a stream that keeps flowing can stay open for hours.
- **Ending:** a stream ends when:
  - the client leaves;
  - the hub drops a slow client (queue full);
  - an ended game's topic expires;
  - the server shuts down. `http.Server.RegisterOnShutdown(hub.Close)` ends every stream, so shutdown doesn't wait for them.
- **Logging:** connect and disconnect are logged (`stream`, `reason`: `client_gone`, `slow`, `ended`, `shutdown`, `write_error`, `db_incomplete`; `duration_s`; the game stream adds `game_id`, `last_event_id` and `path`). Individual frames are not logged.
- **No flusher:** a writer that can't flush gets a JSON 500 before any stream byte.

Tests read streams with `internal/api/ssetest`, which parses a body into records (id, event, data, retry, comment) with a deadline.

### `GET /api/v1/stream/live`

The Live Board's only feed (E5.3). It sends `retry`, then the [snapshot](#snapshot-event-snapshot), flushed at once, then [summaries](#summary-event-play-game_start-game_end) of every game as they happen, interleaved: `play`, `game_start`, `game_end` and `slot`. Order is only guaranteed within a game.

- **No resume:** frames carry no `id:`, so the browser never sends `Last-Event-ID`. Every (re)connect starts with a fresh full snapshot. The client applies an event only if `seq > lastSeq[g]`, which also absorbs any overlap between the snapshot and the first events.
- **`?games=a,b,c`:** only those games, in the snapshot and after it. IDs are trimmed and deduplicated, and at most 50 are kept. An empty list means no filter.

```
$ curl -N localhost:8080/api/v1/stream/live
retry: 3000

event: snapshot
data: {"games":[{"g":"EX-01M709J69E...","status":"live","away":{...},"home":{...},"s":{...},"lastSeq":1,"lines":["Welcome to Mexico City, where the Bison host the Badgers."]}, ...],"slot":null}

event: play
data: {"g":"EX-01M709J69E...","seq":2,"t":"lineups_announced","imp":1,"txt":"Here are tonight's lineups ...","s":{...}}
```

### `GET /api/v1/stream/games/{id}`

One game's full envelopes (E5.4, [events.md](events.md)). Each frame's `id:` is the event's `seq`, so `EventSource` sends `Last-Event-ID` when it reconnects. The header can also be given as `?lastEventId=` for curl; anything that isn't a seq counts as none.

```
id: 183
event: play
data: {"gameId":"S1-G0457","seq":183,"type":"hit",...}
```

The event name is `game_start`, `game_end` or `play` (everything else). The snapshot frame is `id: <latest seq>`, `event: snapshot`, `data: {"state", "events": [up to 50 envelopes], "status"}`. `state` is null before the first event, and `status` is `scheduled`, `live`, `final`, `failed` or `aborted`.

What a viewer gets first (`path` in the log):

| Situation | `path` | First frames |
|---|---|---|
| In the hub, no `Last-Event-ID` | `snapshot` | the hub's snapshot |
| In the hub, the ring (last 500) covers `Last-Event-ID` | `ring` | the events after it |
| In the hub, older `Last-Event-ID` | `db` | the gap from the stored log in pages of 500, then the whole ring |
| More than `SSE_REPLAY_LIMIT` (1000) events behind | `snapshot` | a snapshot instead of the replay |
| Not in the hub, no `Last-Event-ID` or too far behind | `db+snapshot` | a snapshot built from the stored log |
| Not in the hub, `Last-Event-ID` given | `db` | the stored events after it |
| Unknown game | — | `404` `{"error":{"code":"not_found",...}}`, before any stream byte |

After the first frames:

- **Live game:** live frames follow, continuing exactly where the backlog ended.
- **Game not in the hub:**
  - `final`, `failed` or `aborted`: keepalives only, and the client is expected to close. Finished games are replayed over REST (E6.5, E7.8).
  - `scheduled`, or `in_progress` but not in the hub (a restart before recovery): the stream checks the hub every second and follows the game from where the viewer is once it appears (`path` becomes e.g. `db>ring`). Every 10 s it also rechecks the stored status, so a game that ran without the hub (fast mode) is sent from the store once it's final.

**No gap, no repeat:**
- **Same bytes:** frames from the store are built by `realtime.EncodeGameFrame`, the hub's own encoder, so they are byte-for-byte the live frames.
- **Unflushed events:** the runner's write buffer only ever holds the newest events, which are in the ring. If the store is still missing part of the gap, the stream ends (`db_incomplete`) rather than skip it, and the client reconnects from what it has.
- **Republished games:** when a game is republished from the start (crash recovery) while a viewer already has later events from the store, the frames the viewer already has are skipped.

```
curl -N -H 'Last-Event-ID: 120' localhost:8080/api/v1/stream/games/<id>
```
