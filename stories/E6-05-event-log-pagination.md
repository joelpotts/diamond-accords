# E6.5 — Event log REST pagination

| Field | Value |
|---|---|
| **Epic** | E6 — Persistence |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E6.1, E0.7 |
| **Blocks** | E5.4, E7.8 |
| **Plan refs** | §7.1, §11.5, §14, §15.1 (Replay), D3 |
| **Area** | backend |
| **Status** | Done |

## User story

As a replay viewer or analyst, I want to page through a game's stored event log by sequence number, so that I can replay or analyze any game without a live stream.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **400 errors use `bad_request`** (the code E0.7 standardised and every endpoint uses), not `invalid_argument`. The message names the parameter.
- **Envelopes are re-encoded**, not written as raw `payload`/`state` from the DB. `store.ListEventsAfter` decodes rows and `encoding/json` encodes the envelope, exactly as the game stream does, so a page's events are byte-identical to the stream's frames (tested). A 200-event page takes about 2–6 ms.
- **`inning=`:** resolved with `FirstSeqOfInning` (`SELECT min(seq) ... WHERE inning = ?`, either half), and it overrides `after`. An inning not yet reached gives an empty page.
- **Status:** the response's `gameStatus` is the stored status.
- **ETag:** the weak ETag is `W/"<id>-<after>-<limit>-<count>"`, on any page of a final game.
- **Hidden data:** the hidden-data test skips the envelopes' contents: a pitch's `velocity` and `game_start`'s `seed` are public event data (docs/events.md), not the hidden attributes of the same names.
- **Interface:** `GameReader` (E6.7) gained `ListEventsAfter` and `FirstSeqOfInning`, both on `*store.Store`.
- **No OpenAPI spec exists;** the endpoint is documented in `docs/api.md`.

REST (§14): `GET /api/v1/games/{id}/events?after=&limit=` returns the paginated event log (replay). Pagination is **cursor-based on `seq`** for events (`limit/offset` elsewhere). Errors use `{ "error": { "code": "not_found", "message": "…" } }` (E0.7).

The Replay view (§15.1, [E7.8](E7-08-replay-mode.md)) loads events via REST and feeds them through a client-side pacer. The same store query (`ListEventsAfter`) powers the DB fallback of the game stream ([E5.4](E5-04-game-stream-endpoint.md)).

Each item is the full envelope (§7.1), identical in JSON to the game-stream `data:`:

```json
{ "gameId": "2026-S1-G0457", "seq": 183, "type": "ball_in_play", "category": "play", "importance": 2,
  "simTime": { "inning": 6, "half": "top", "pitchOfPA": 4 },
  "payload": { ... }, "state": { ... },
  "narration": "Rivera turns on a 1-2 slider ...", "displayMs": 2500, "source": "engine",
  "tags": ["rbi_opportunity", "two_strikes"] }
```

## Scope

- [x] Handler `GET /api/v1/games/{id}/events` in `internal/api/game_events.go`.
- [x] Query params:
  - `after` (int ≥ 0, default 0): return events with `seq > after`.
  - `limit` (1..1000, default 200).
  - Optional `inning` (int ≥ 1) to start at the first event of that inning, for the replay inning scrub. It is resolved to an `after` cursor via `SELECT min(seq)-1 ... WHERE inning=$`.
- [x] Response:
  ```json
  { "gameId": "…", "events": [Envelope, ...], "nextAfter": 400, "hasMore": true, "gameStatus": "final" }
  ```
  `nextAfter` is the last returned seq (null when empty). `hasMore` comes from fetching `limit+1`.
- [x] Errors: unknown game -> 404 `not_found`. Bad `after`/`limit`/`inning` -> 400 `invalid_argument` with a message naming the parameter.
- [x] Caching: for `final` games, a full page is immutable, so send `Cache-Control: public, max-age=86400` plus a weak `ETag` (gameId+after+limit+count). For in-progress games, send `Cache-Control: no-store`.
- [x] Store query `ListEventsAfter(ctx, gameID, after, limit)` (from [E6.1](E6-01-games-and-events-schema.md)) returning envelopes via `RowToEnvelope`. Expose it on a `store.EventReader` interface reused by E5.4.
- [x] Document the endpoint in the OpenAPI spec (if adopted) and `docs/api.md`.

## Out of scope

- Client pacer and scrubbing UI ([E7.8](E7-08-replay-mode.md)).
- Game metadata and box score ([E6.7](E6-07-game-read-endpoints.md)).
- Bulk export for analysis ([E6.6](E6-06-parquet-export.md)).

## Technical notes

- **Packages / files:** `internal/api/game_events.go`, `internal/store/events.go`, `queries/game_events.sql`.
- **Gotcha:** for in-progress games, the newest events (up to 20 events / 5 s) may not be flushed yet. That is acceptable. Live viewers use the stream.
- **Gotcha:** write the JSON with `payload`/`state` as `json.RawMessage` straight from the DB. Do not unmarshal and re-marshal (performance and byte stability).
- **No hidden attributes:** envelopes contain only IDs and visible event data. Confirm that no payload type embeds hidden attributes (debug-mode modifier dumps, §8.3, must be stripped or disabled for public responses).

## Acceptance criteria

- [x] For a stored 600-event game, paging with `limit=200` from `after=0` yields exactly 3 pages (seq 1..200, 201..400, 401..600), then a 4th call returns `events: []`, `hasMore: false`.
- [x] Each returned envelope is JSON-equal to the envelope published live (round-trip fixture).
- [x] `limit=0`, `limit=5000`, `after=-1`, `after=abc` -> 400 `invalid_argument`. Unknown game -> 404 `not_found`. Both use the E0.7 error shape.
- [x] `inning=7` starts at the first event of the 7th inning.
- [x] p95 latency < 50 ms for a 200-event page on the dev DB (index scan on the PK).
- [x] Final game responses include `Cache-Control` and `ETag`. `If-None-Match` returns 304.

## Test plan

- Handler tests with a fake `EventReader` (pagination math, validation, error shapes).
- Integration test (`storetest.New(t)`, temp-file DB, plain `go test`) for the query and the round-trip.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
