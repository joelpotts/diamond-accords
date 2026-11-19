# E6.7 — Game read endpoints (live, detail, box score) *(added)*

| Field | Value |
|---|---|
| **Epic** | E6 — Persistence |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E0.7, E6.1, E6.3, E6.4, E1.6 (E5.1 optional, for live state) |
| **Blocks** | E7.6, E7.9, E7.8, E5.6, E7.5 |
| **Plan refs** | §5.2 (no hidden attributes over API), §12.1, §14, §15.1, D3, D10 |
| **Area** | backend |
| **Status** | Done |

## User story

As a frontend developer, I want REST endpoints for the list of live games, a game's metadata/final state/line score, and its box score, so that the Live Game page and box score views can load data that is not on the stream.

## Context

**Revised 2026-11-10 (later, for E7.5/E7.6):**
- `GET /games/{id}` gained `lineups` (from the game's `lineups_announced` event, with each player's current visible ratings via `ListVisibleRatings`) and `asOfSeq`. `/boxscore` gained `asOfSeq`.
- `store.EventsBoxScore` now returns a `store.EventsScore` (box, state and last seq).
- The leak test allows a `ratings` object, but only with visible-rating keys: `power` is both a visible rating and a hidden attribute's name.

**Revised 2026-11-10 (implemented):** differences from the text below.
- **Files:**
  - `internal/api/games.go` (handlers, the `GameReader` and `LiveStateProvider` interfaces, the 2 s box cache);
  - `internal/api/dto/games.go`;
  - `queries/games_read.sql`;
  - `internal/store/games_read.go`.
- **Store types:** the store returns public types only (`GameInfo`, `TeamRef`, `PlayerName`), never `db.Game`. Its read queries list columns explicitly, so `setup_snapshot` is never selected.
- **Queries:** `ListLiveGames`, `GetGameWithTeams`, `GetLatestEventState` and `ListPlayerNames` (`sqlc.slice`). The existing `ListBattingLines`/`ListPitchingLines`/`ListFieldingLines` are reused rather than new `Get*Lines`.
- **Team LOB added to `final_state`** (`store.FinalState.LOB`, `{away, home}`). The box score's team totals need it, and it's counted per half-inning from the events, not as the sum of the batters' LOB, so it couldn't be rebuilt from the line tables. `ReplaceLines` (`recompute-stats`) now also rewrites a final state that differs from a fresh one, so `recompute-stats --all` fills it in for older games. `Store.WriteDB()` was added for a test that needs raw SQL.
- **Box score sources:** final games read the line tables. Every other status with events (in progress, failed, aborted) is scored from the stored events (`partial: true`), at most once per 2 s per game. `totals` also includes `sh` and `e`.
- **Detail:** besides the fields above it has `partial`.
  - `decisions` is null unless final.
  - `score` and `state` are null before the first event.
  - `rhe` is null for scheduled games.
  - **No `weather`:** weather doesn't exist yet (E10.1).
- **`/games/live`:** `half` is `"top"`/`"bottom"`; `score`, `inning` and `outs` are null before the first event. In-progress games the manager isn't running (left by a crash) are listed too, from their stored state.
- **PlayerRef `displayName`** follows the engine's lineup rule: `First Last`, or `First "Nickname" Last`.
- **Caching:** final detail and box score get `Cache-Control: public, max-age=3600`, an `ETag` (the first 12 bytes of the body's SHA-256), and 304 on a matching `If-None-Match`. Everything else is `no-store`.
- **Tests:** integration tests over the real store (`internal/api/games_test.go`), not fakes with golden JSON. They cover:
  - the final detail against `stats.FromEvents`;
  - the stored box score being byte-identical to one built from the events;
  - in-progress, scheduled and failed games;
  - live-list ordering and the hub overlay (a fake `LiveStateProvider`);
  - 404s;
  - a leak test walking every key of every response against the attribute registry, `seed` and `setup_snapshot`;
  - the 2 s cache.
- **Checked manually** against a running server with 3 fast exhibitions, while live and once final.
- **TypeScript types:** `LiveGamesResponse`, `GameDTO`, `BoxScoreDTO` and their parts in `web/src/types/api.ts`, plus `qk.liveGames()`.

The plan's REST table (§14) lists these routes, but no §19.2 story owns them:

| Method | Path | Description |
|---|---|---|
| GET | `/api/v1/games/live` | Currently live games |
| GET | `/api/v1/games/{id}` | Game metadata, final state, line score |
| GET | `/api/v1/games/{id}/boxscore` | Box score |

Consumers: [E7.6](E7-06-line-score-box-score.md) (line score & box score), [E7.9](E7-09-live-game-page.md) (Live Game page composition), [E7.8](E7-08-replay-mode.md) (replay header), and the load test ([E5.6](E5-06-sse-load-test.md)) for discovering game IDs. Errors use the E0.7 format `{ "error": { "code": "not_found", "message": "…" } }`. Data access goes through sqlc queries.

Data sources:
- `games` ([E6.1](E6-01-games-and-events-schema.md)) joined with `teams` ([E1.6](E1-06-reference-data-schema.md)).
- `games.final_state` written by [E6.4](E6-04-end-of-game-transaction.md), containing state + `lineScore` + `rhe` + `decisions`.
- `batting_lines`, `pitching_lines`, `fielding_lines` (E6.4) joined with `players` for names.
- For **in-progress** games: compute from persisted events with `stats.FromEvents` / `stats.LineScore` ([E6.3](E6-03-box-score-from-events.md)), optionally overlaid with the hub's latest state (more current than the DB by up to 20 events).

Hard rule (§5.2): the API never exposes hidden attributes. `games.setup_snapshot` contains them and **must never** appear in these responses. Use dedicated DTOs.

**Revised 2026-11-06:** `status` can be `failed` (a broken game, E6.4). Its `failureReason` (e.g. `determinism_mismatch at seq 412`) is **public**: the product owner chose transparency over hiding it.

## Scope

- [x] `GET /api/v1/games/live`: games with `status='in_progress'`, ordered by `scheduled_at` then `id`.
  ```json
  { "games": [ { "id": "S1-G0457", "kind": "season", "seasonId": "S1", "gameDay": 12,
      "status": "in_progress", "scheduledAt": "…", "startedAt": "…",
      "away": { "id": "t_bcn", "abbrev": "BCN", "city": "…", "name": "…", "colors": ["#..","#.."] },
      "home": { ... },
      "score": { "away": 3, "home": 2 }, "inning": 6, "half": "top", "outs": 1 } ] }
  ```
  Score/inning come from the hub's `LiveGameView` when available, else from the latest persisted event's `state`.
- [x] `GET /api/v1/games/{id}`:
  ```json
  { "id": "…", "kind": "season|exhibition", "seasonId": "…", "gameDay": 12, "status": "final",
    "scheduledAt": "…", "startedAt": "…", "endedAt": "…",
    "engineVersion": "…", "schemaVersion": 1,
    "failureReason": "…",   // only when status = "failed"; public by product decision (2026-11-06)
    "away": {TeamRef}, "home": {TeamRef},
    "score": { "away": 5, "home": 4 }, "innings": 10,
    "lineScore": { "away": [0,1,0,...], "home": [...] },
    "rhe": { "away": { "r": 5, "h": 9, "e": 1 }, "home": { ... } },
    "decisions": { "w": PlayerRef, "l": PlayerRef },   // W/L only: one pitcher per team, no saves
    "state": { ...final or latest state... },
    "weather": { ... } }
  ```
  `scheduled` games return metadata with an empty `lineScore` and `state: null`.
- [x] `GET /api/v1/games/{id}/boxscore`:
  ```json
  { "gameId": "…", "status": "final",
    "teams": { "away": { "team": TeamRef,
        "batting": [ { "player": PlayerRef, "order": 1, "pos": "SS",
                       "pa":4, "ab":4, "r":1, "h":2, "d2b":1, "d3b":0, "hr":0, "rbi":1, "bb":0, "so":1,
                       "hbp":0, "sb":0, "cs":0, "sf":0, "lob":2 } ],
        "pitching": [ { "player": PlayerRef, "ip": "9.0", "outs":27, "bf":38, "h":5, "r":2, "er":2,
                        "bb":1, "so":7, "hr":1, "pitches":131, "strikes":84, "decision":"W" } ],   // always exactly one entry
        "fielding": [ ... ], "totals": { ... } },
      "home": { ... } },
    "decisions": { ... } }
  ```
  Final games read from the line tables. In-progress games compute via `stats.FromEvents` over persisted events (`status: "in_progress"`, `partial: true`).
- [ ] `PlayerRef = { id, firstName, lastName, displayName }` and `TeamRef = { id, abbrev, city, name, colors }`. No attributes and no visible ratings here (ratings come from player endpoints, [E12.6](E12-06-league-read-endpoints.md)). *Changed later the same day: `PlayerRef` and `TeamRef` carry neither, but `GET /games/{id}` now includes `lineups` with visible ratings, for E7.5's cards (see the "later" note). Hidden attributes are still never returned.*
- [x] sqlc queries: `ListLiveGames`, `GetGameWithTeams`, `GetBattingLines(game_id)` ordered by `(team_id, batting_order)`, `GetPitchingLines(game_id)` (one per team), `GetFieldingLines(game_id)`, `GetLatestEventState(game_id)`.
- [x] Errors: unknown ID -> 404 `not_found`. Store failure -> 500 `internal` (message is not leaked).
- [x] Caching: final game detail/boxscore `Cache-Control: public, max-age=3600` plus `ETag`. Live/in-progress `no-store`.
- [x] TS types in `web/src/types/api.ts` (or generated from OpenAPI) for all three responses, used by [E7.10](E7-10-app-shell-and-api-client.md)'s API client.

## Out of scope

- Event log pagination ([E6.5](E6-05-event-log-pagination.md)).
- Team, player, season, schedule, standings and leaders endpoints ([E12.6](E12-06-league-read-endpoints.md), [E12.1](E12-01-standings-leaders-queries.md)).
- Season AVG/ERA on box scores and batter/pitcher cards ([E7.5](E7-05-batter-pitcher-cards.md) / E12).
- Spray chart data ([E12.5](E12-05-spray-chart.md)).
- Admin endpoints ([E3.5](E3-05-exhibition-game-endpoint.md), [E14.5](E14-05-admin-auth.md)).

## Technical notes

- **Packages / files:** `internal/api/games.go`, `internal/api/dto/games.go`, `queries/games_read.sql`, `internal/store/games_read.go`.
- **Interfaces:** handlers depend on a `GameReader` interface (store) and an optional `LiveStateProvider` (`LatestView(gameID) (realtime.LiveGameView, bool)`) so tests and M2 builds work without the hub.
- **IP formatting:** `ip = outs/3 + "." + outs%3` (e.g. 19 outs -> `"6.1"`). Compute in the DTO layer.
- **Gotcha:** never `SELECT *` from `games` in these queries, which would risk serializing `setup_snapshot`. Add a test that serializes every DTO and asserts no hidden-attribute key names (from the E1.1 attribute registry) appear.
- **Performance:** in-progress box score recompute reads ≤ ~700 events. That is fine per request, but cache the result for 2 s per game to absorb viewer bursts.

## Acceptance criteria

- [x] With 3 exhibition games running, `GET /games/live` returns exactly those 3 with current scores, sorted by `scheduledAt`.
- [x] For a final game, `GET /games/{id}` returns `lineScore`, `rhe` and `decisions` that equal `stats.FromEvents` over its stored events. `score` equals the `game_end` state.
- [x] `GET /games/{id}/boxscore` for a final game lists batters in lineup order with subs after their slot. Team totals equal Σ lines and match `rhe`.
- [x] For an in-progress game, the box score is computed from events and flagged `partial: true`.
- [x] Unknown ID -> 404 with the E0.7 error JSON for all three endpoints.
- [x] No response contains `setup_snapshot`, `seed`-derived internals, or any hidden attribute name (registry-driven test).
- [x] Final responses carry `Cache-Control`/`ETag`. Live responses carry `no-store`.

## Test plan

- Handler tests with fake `GameReader`/`LiveStateProvider` (golden JSON responses in `internal/api/testdata/games/`).
- Integration test with `storetest.New(t)` (temp-file DB): run a fast-mode exhibition game end to end, then hit all three endpoints.
- Hidden-attribute leak test over all DTOs.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
