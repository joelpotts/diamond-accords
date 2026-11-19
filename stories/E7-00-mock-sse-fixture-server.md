# E7.0 — Mock SSE fixture server

| Field | Value |
|---|---|
| **Epic** | E7 — Frontend Live Views |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E0.1, E2.5, E5.2 |
| **Blocks** | E7.1, E7.1a, E7.1b, E7.1c, E7.1d, E7.8, E7.9 (as their dev and E2E harness) |
| **Plan refs** | §7.1, §11.2, §11.3, §11.4, §11.5, §17, §19.2 (E7.0), §19.3 |
| **Area** | frontend / infra |
| **Status** | Cancelled |

## Cancelled (2026-11-10)

**Reason:** product decision 2026-11-10. The frontend was built against the real server instead, and what this mock was for is already covered by `make demo` (a real server with live exhibitions always running), the recorded game in `web/src/test/fixtures/` (written by `go test ./internal/games -run TestWebFixture -update`, with the server's box score), and Playwright's `page.route()` mocks of the streams and REST (`e2e/live-board.spec.ts`, `e2e/game-page.spec.ts`).

**Where the surviving bits went:**
- **Recorded fixture:** a full narrated game plus the server's box score, which the web tests use as the "fixture game"; it fails a Go test if it goes stale.
- **Disconnects and gaps:** reconnects are exercised by the Playwright mocks (each response ends, so `EventSource` reconnects), and gap recovery by the `useGameStream` unit tests with `FakeEventSource`.
- **Manual frontend work:** `make demo`.
- **Open acceptance items** in other stories that say "against E7.0" are left unticked, each with a note.

## User story

As a frontend developer, I want a small server that replays a recorded multi-game event file over the real SSE endpoints so that I can build and test the Live Board and Live Game views before the engine, runner and hub exist.

## Context

The plan says (§19.3): "frontend scaffolding & components with mocked event streams (E7) can start once the event envelope (E2.5) is agreed — publish a mock event stream fixture early so frontend work isn't blocked." This story is that fixture plus a replay server.

The mock must speak exactly the wire format of the real streams so the Vue code needs no changes to switch between mock and real backend (only the Vite proxy target changes, see [E7.10](E7-10-app-shell-and-api-client.md)).

**Endpoints to imitate (§11.2):**

| Endpoint | Real story | Payload | Reconnect |
|---|---|---|---|
| `GET /api/v1/stream/live` | [E5.3](E5-03-live-stream-endpoint.md) | compact summary (§11.4) | fresh `snapshot` on every connect, no resume |
| `GET /api/v1/stream/games/{id}` | [E5.4](E5-04-game-stream-endpoint.md) | full envelope (§7.1), `id: <seq>` | resume from `Last-Event-ID` |

**SSE message types (§11.3):** `snapshot` (always first), `play`, `game_start`, `game_end`, `slot` (live only), comment `: keepalive` every ~20 s, and `retry: 3000` once at the start.

**Envelope (§7.1)**, one per fixture event:

```json
{
  "gameId": "2026-S1-G0457", "seq": 183, "type": "ball_in_play", "category": "play",
  "importance": 2, "simTime": { "inning": 6, "half": "top", "pitchOfPA": 4 },
  "payload": { "batterId": "p_1042", "pitcherId": "p_2210", "exitVelo": 103.4, "launchAngle": 18.2,
               "spray": -22.5, "hitType": "line_drive", "quality": "solid",
               "zone": "left_center_gap", "fielderId": "p_3307" },
  "state": { "inning": 6, "half": "top", "outs": 1, "balls": 1, "strikes": 2,
             "bases": ["p_1001", null, null], "score": { "away": 3, "home": 2 },
             "batterId": "p_1042", "pitcherId": "p_2210" },
  "narration": "Rivera turns on a 1-2 slider and lines it hard into the left-center gap!",
  "displayMs": 2500, "source": "engine", "tags": ["rbi_opportunity", "two_strikes"]
}
```

**Live summary (§11.4)**, produced from each envelope by `realtime.Summarize` ([E5.2](E5-02-summary-projection.md)):

```
event: play
data: {"g":"S1-G0457","seq":183,"t":"hit","imp":2,"txt":"Rivera lines one into the left-center gap!","s":{"inn":6,"half":"T","b":1,"st":2,"o":1,"bases":[1,0,0],"score":[3,2],"bat":"Rivera","pit":"Okafor","pc":78}}
```

The plan does not pin down the JSON of the live `snapshot`, `game_start`, `game_end` and `slot` messages. This story proposes them (see Technical notes) and writes them into `docs/events.md` so E5.3 implements the same shapes.

## Scope

- [ ] Define the fixture format (NDJSON, below) and commit at least two fixtures: `three-games.ndjson` (3 overlapping games, staggered starts, at least one home run, one lead change, one walk-off, one pitching change, one `custom` event) and `fifteen-games.ndjson` (15 games, for the Live Board perf AC in E7.1b). Each fixture ends with a `slot` message for the next round.
- [ ] Write a `record` subcommand that builds a fixture from `simcli` JSON output ([E2.8](E2-08-simcli.md)) for N seeds, applying a 0–5 min stagger (§13.2) compressed to seconds. Until E2.8 lands, a hand-written or scripted fixture that validates against the E2.5 envelope is acceptable.
- [ ] `cmd/mockstream` Go server (stdlib only) that replays a fixture in wall-clock time: offset `atMs / speed`, `--speed` 1 (default) or 10, `--loop` to restart after the last message (each loop suffixes game ids with `-L<n>` so client `seq` dedupe does not drop the replayed games), `--addr :8090`.
- [ ] `GET /api/v1/stream/live`: `retry: 3000`, then a `snapshot` of all games currently live (or final in the current round) with their latest state and last ~5 lines, then interleaved `play` / `game_start` / `game_end` / `slot` summaries. Every connect gets a fresh snapshot.
- [ ] `GET /api/v1/stream/games/{id}`: `retry: 3000`; if `Last-Event-ID` header or `lastEventId` query parameter is present and within the already-released events, replay events after it; otherwise send `snapshot` (current state + last 50 envelopes). Then live `play` frames with `id: <seq>`. Send `game_end` at the end. Unknown id gives 404 with the §14 error JSON.
- [ ] Keepalive comment every 20 s (flag-configurable, e.g. `--keepalive 2s` for tests).
- [ ] Minimal REST stubs read from the fixture so detail and replay views work against the mock: `GET /api/v1/games/live`, `GET /api/v1/games/{id}` (teams, rosters with display names and visible ratings, current line score), `GET /api/v1/games/{id}/events?after=&limit=`, `GET /api/v1/games/{id}/boxscore` (static JSON from the fixture's companion file, if present).
- [ ] Fault-injection endpoints for Playwright: `POST /__mock/disconnect` (closes all open streams so `EventSource` reconnects), `POST /__mock/skip?game=&n=` (drops the next n frames of a game on the game stream to create a `seq` gap), `POST /__mock/reset`.
- [ ] `make mock-stream SPEED=10 FIXTURE=...` and `npm run dev:mock` (Vite with `VITE_API_TARGET=http://localhost:8090`).
- [ ] Document the four proposed live message shapes and the fixture format in `docs/events.md`.

## Out of scope

- The real hub, ring buffer, DB fallback and slow-subscriber logic: [E5.1](E5-01-hub-core.md), [E5.3](E5-03-live-stream-endpoint.md), [E5.4](E5-04-game-stream-endpoint.md).
- `?games=` filter on the live stream (optional in §11.2; the mock may ignore it).
- Admin endpoints such as `POST /admin/exhibition`: [E3.5](E3-05-exhibition-game-endpoint.md).

## Technical notes

- **Packages / files:** `cmd/mockstream/main.go`, `cmd/mockstream/fixture.go`, `cmd/mockstream/record.go`; fixtures in `web/fixtures/streams/*.ndjson` (+ optional `*.games.json` for REST stubs).
- **Fixture line format:**
  ```json
  {"atMs":0,"kind":"game_start","gameId":"S1-G0001","data":{"g":"S1-G0001","away":{"id":"t_bcn","abbrev":"BCN","colors":["#0a2240","#e4002b"]},"home":{"id":"t_por","abbrev":"POR","colors":["#004225","#ffd100"]},"scheduledAt":"2026-04-01T18:00:00Z"}}
  {"atMs":1000,"kind":"play","gameId":"S1-G0001","envelope":{ /* §7.1 */ }}
  {"atMs":612000,"kind":"game_end","gameId":"S1-G0001","envelope":{ /* final envelope */ }}
  {"atMs":615000,"kind":"slot","data":{"gameDay":2,"startsAt":"2026-04-01T19:00:00Z","games":[{"g":"S1-G0016","away":"BCN","home":"NYH","scheduledAt":"2026-04-01T19:02:00Z"}]}}
  ```
  `atMs` is cumulative `displayMs` plus stagger. Lines are sorted by `atMs`, and `seq` is strictly increasing per game.
- **Proposed live `snapshot` data:** `{"games":[{"g","status":"live"|"final","away","home","scheduledAt","seq","s":{…§11.4 s…},"lines":[{"seq","t","imp","txt"}]}],"slot":{…}|null}`.
- **Proposed game `snapshot` data:** `{"gameId","state":{…§7.1 state…},"events":[Envelope…]}`. Set `id:` on the snapshot frame to the last included `seq` so the browser's automatic `Last-Event-ID` is correct.
- **Reuse:** call `realtime.Summarize` from E5.2 so the mock and the real hub produce identical summaries. If E5.1 has an SSE frame encoder (`event:`/`id:`/`data:` lines), reuse that too.
- **Gotchas:** set `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `X-Accel-Buffering: no` and flush after each frame. A manually reopened `EventSource` cannot set the `Last-Event-ID` header, which is why the `lastEventId` query parameter fallback exists (see [E7.1](E7-01-sse-wrapper-and-use-game-stream.md)). All clients share one replay clock, so two tabs see the same "live" moment.

## Acceptance criteria

- [ ] `curl -N localhost:8090/api/v1/stream/live` shows `retry: 3000`, a `snapshot`, then interleaved `play` events from at least 3 games, and keepalive comments.
- [ ] Reconnecting to the live stream mid-replay yields a snapshot that reflects the current state of every game.
- [ ] `curl -N -H 'Last-Event-ID: 40' .../stream/games/S1-G0001` delivers seq 41, 42, … with no gaps or duplicates. Without the header it delivers a `snapshot` first.
- [ ] `--speed 10` replays a full fixture game in about a tenth of its 1× duration (±10%).
- [ ] Every `play` summary equals `realtime.Summarize(envelope)` (unit test over the whole fixture).
- [ ] Fixture validation test: every envelope parses into the E2.5 Go type, `seq` is contiguous per game starting at 1, and `atMs` is non-decreasing.
- [ ] `/__mock/disconnect` causes a browser `EventSource` to reconnect within about 3 s. `/__mock/skip` produces an observable `seq` gap on the game stream.
- [ ] `docs/events.md` documents the live `snapshot`/`game_start`/`game_end`/`slot` shapes and the fixture format.

## Test plan

- Go unit tests: fixture parser/validator, replay scheduler with an injected clock (no real sleeping), frame encoding.
- `httptest` tests that parse the `text/event-stream` output for both endpoints, including `Last-Event-ID` resume and the 404 case.
- Manual: `make mock-stream SPEED=10` and `npm run dev:mock`. The frontend stories' Playwright suites (E7.1b, E7.9) run against this server in CI.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
