# E3.5 — Exhibition & run-game admin endpoints *(added)*

| Field | Value |
|---|---|
| **Epic** | E3 — Game Runner |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E0.7, E1.6, E3.2, E3.3, E6.1, E6.2, E6.4, E5.1, E1.5 |
| **Blocks** | E7.7, E5.6, E11.7 |
| **Plan refs** | §4.3, §10.3, §12.1, §14, §15.1, §19.1 (M2), D10 |
| **Area** | backend |
| **Status** | Done |

> **Revised 2026-11-26 (planned, M5):** M5: `games.Builder.Build` adds gear bonuses and Prototype abilities to players (E20.1, never on replay paths). Replaying a failed game of a closed season returns `409 season_closed` (E16.4).

## User story

As an admin, I want to start an ad-hoc game between any two teams, or run an existing game, with one authenticated API call, so that I can demo and test live games in M2 without a season or scheduler.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below. Its dependencies E5.2, E5.1, E6.3 and E6.4 were implemented first, the same day.
- **Package `internal/games`** holds the pieces the story put in `internal/runner/setup.go` / `internal/league`: `Builder` (setups from stored teams), `Snapshot` (the `setup_snapshot` JSON: `{away, home, park, rules}`; the seed is its own column and the constants are the running engine's), `Lifecycle` (`runner.Lifecycle` on the store), `NewFactory` (each game gets its own `store.EventWriter`, the shared hub, the store lifecycle) and `Service` (`CreateExhibition`, `Run`, `Replay`, `Runners`).
- **API seam:** handlers take one `api.GameService` interface (`Deps.Games`) instead of `GameStarter`/`GameRecoverer`/`SetupBuilder`. Handler tests use a fake; `internal/games/service_test.go` is the integration test (temp DB, real manager, hub and store).
- **400 errors use `bad_request`** (E0.7's standard code), not `invalid_request`. Extra codes: 409 `game_aborted` (the `aborted` status from E3.2) and 409 `not_running`.
- **No crash recovery yet (E3.4):** `run` on an `in_progress` game the manager isn't running returns 409 `not_running` instead of resuming, and the server doesn't call `RecoverAll` at startup. It logs a warning with the number of games left `in_progress`. The factory refuses `fromSeq > 0`. (Later, 2026-11-10: E3.4 is done. `run` now recovers such a game, the server recovers them all at startup, and 409 `not_running` only happens without a `Recoverer`.)
- **At capacity:** the just-created row is deleted (`DeleteScheduledGame`), so no orphan is left `scheduled`.
- **Mode:** the API accepts `live` and `fast` only; `headless` is 400.
- **Response status:** the 201/202 bodies say `in_progress` as soon as the manager accepted the game; the runner's `MarkInProgress` (conditional on `scheduled`) follows a moment later on its goroutine.
- **Rosters:** exhibitions read the `exhibition` season's rosters (`games.RosterSeason`, the seed command's default); a scheduled season game without a snapshot uses its own season.
- **`run` on a scheduled game** stores the setup it will run with and the current engine version (`SetGameSetup`) before starting.
- **Finalize:** `games.Lifecycle.Finalize` calls `FinishGame` reading the log back from the store (the runner has flushed it), 3 attempts with 500 ms doubling backoff. If all fail, the manager marks the game `failed` (replayable), rather than leaving it `in_progress`.
- **Live Board tiles:** the factory calls `hub.Describe` with the teams for live games.
- **IDs:** `EX-` plus a 26-character ULID generated in-house (no new dependency).
- **Shutdown order** in `cmd/server`: stop HTTP, then `Manager.Shutdown` (games flush and stay `in_progress`), then `hub.Close`, then the store. (Since E5.3/E5.4 the hub is also closed when HTTP shutdown starts, to end open streams.)
- **Not yet verifiable:** `streamUrl` (E5.4) and `gameUrl` (E6.7) point at endpoints that don't exist yet. Live events were checked through the hub in the integration test and with `GET /admin/runners` manually. (Later: `streamUrl` works since E5.4, and `gameUrl` since E6.7, 2026-11-10.)
- Documented in a new `docs/api.md`.

**Revised 2026-11-06 (later):** admins can replay a `failed` game from the start (`POST /admin/games/{id}/replay`, below), and the failure reason is public (E6.7).

**Revised 2026-11-06:** there are no `postponed` or `suspended` games (no rain, README working assumption 11). A broken game is `failed` (`Lifecycle.MarkFailed`, E3.1), and the run endpoint refuses it with 409 `game_failed`.

M2 outcome (§19.1): "Admin starts several exhibition games; the Live Board shows all of them updating on one page, and the single-game view shows the detailed paced feed; game log persisted." The plan's backlog has no story for the backend side of this, so this story adds it. The admin launcher UI ([E7.7](E7-07-admin-exhibition-launcher.md)) calls it.

REST API (§14). Base path `/api/v1`, JSON. "Admin routes require `Authorization: Bearer <ADMIN_TOKEN>`."

| Method | Path | Description |
|---|---|---|
| POST | `/admin/games/{id}/run?mode=live\|fast` | Run a single game |
| POST | `/admin/exhibition` | Ad-hoc game between two teams (great for dev/demo) |

Error format (§14, E0.7): `{ "error": { "code": "not_found", "message": "…" } }`. Admin auth is the `RequireAdmin` middleware from [E0.7](E0-07-http-server-skeleton.md) (constant-time compare; 401 on a missing/wrong token; 503 when `ADMIN_TOKEN` is unset). E14.5 hardens it later.

**D10:** snapshot rosters at game start and record `engine_version` and `seed` per game. The games row (E6.1) has `id text` (exhibitions `EX-<ulid>`), `season_id NULL` for exhibitions, `kind = 'exhibition'`, `status`, `seed INTEGER` (store `int64(seed)`, bit-preserving, since SQLite integers are signed 64-bit), `engine_version`, `schema_version`, `hooks` and `setup_snapshot` (JSON in `TEXT`).

This story is also where M2's **wiring** happens in `cmd/server`: `runner.Manager` (E3.2) with real ports, namely the E6.2 `EventWriter` as `EventSink`, the E5.1 `Hub` as `Publisher`, and a `Lifecycle` backed by E6.4 `FinishGame` plus `MarkInProgress`/`MarkFailed` updates.

## Scope

- [x] **`POST /api/v1/admin/exhibition`**, request:
  ```json
  { "awayTeamId": "t_bcn", "homeTeamId": "t_nyc", "seed": "12345678901234567890", "mode": "live", "pace": 1.0 }
  ```
  `seed` optional (string, because uint64 values over 2^53 lose precision in JS; also accept a JSON number); `mode` optional `live|fast` (default `live`); `pace` optional ≥ 0 (default 1.0, live only).
  - Validate: both teams exist (404 `not_found`), differ (400 `invalid_request`), and have a valid roster/lineup (422 `invalid_roster`).
  - Seed: when absent, generate one with `crypto/rand` (fine outside the engine).
  - Build `engine.Setup` from reference data (E1.6): team snapshots via `engine.NewTeamSnapshot` (the 9 players with hidden attributes and the team's single fixed lineup; the player at P pitches the whole game), home team's park, default `RuleSet`, no hooks in M2 (`hooks = []`), `Version = engine.Version`.
  - In one transaction: insert the games row (`id = EX-<ulid>`, `kind = exhibition`, `season_id NULL`, `status = scheduled`, `scheduled_at = now`, seed, engine_version, `schema_version = events.SchemaVersion`, hooks, setup_snapshot).
  - Start via `Manager.Start(ctx, setup, mode, pace)`. On `ErrAtCapacity` delete the row (or leave it `scheduled`; document which) and return 503 `at_capacity`.
  - Response `201 Created`:
    ```json
    { "gameId": "EX-01J9...", "status": "in_progress", "mode": "live", "seed": "12345678901234567890",
      "streamUrl": "/api/v1/stream/games/EX-01J9...", "gameUrl": "/api/v1/games/EX-01J9..." }
    ```
- [x] **`POST /api/v1/admin/games/{id}/run?mode=live|fast`** (optional `pace` query param):
  - 404 if the game does not exist; 400 `invalid_request` for an unknown mode.
  - `scheduled`: use the stored `setup_snapshot` if present, otherwise build it as above and store it with seed/engine_version before starting. Response 202 `{gameId, status, mode}`.
  - `in_progress` and running in the manager: 409 `already_running`.
  - `in_progress` but not running (left after a failure): resume through E3.4 `Recover(ctx, id, mode, pace)`; 202 on success.
  - `final`: 409 `game_final`. `failed`: 409 `game_failed` (use the replay endpoint below once the cause is understood).
- [x] **`POST /api/v1/admin/games/{id}/replay?mode=live|fast`** (optional `pace`; added 2026-11-06): replays a `failed` game from the start.
  - 404 if the game does not exist; 409 `not_failed` unless its status is `failed`.
  - In one write transaction (E6.4 `store.ResetFailedGame`): delete the game's events, clear `failure_reason`, `ended_at` and `final_state`, set `engine_version` to the running engine's version, and set `status = scheduled`.
  - Start it like `run` above, from the stored `setup_snapshot` (same teams and seed) with the current engine and constants. If the bug was fixed (or the failure was an `engine_version_mismatch`), the game completes; if not, it fails again and is marked `failed` with the new reason.
  - Response 202 `{gameId, status, mode}`. Nothing replays automatically: an admin decides.
- [x] **Optional for E7.7's runner list:** `GET /api/v1/admin/runners` returning `Manager.List()` (game ID, mode, state, seq, pace, started at).
- [x] Wiring in `cmd/server/main.go`: build the manager with real ports, call E3.4 `RecoverAll` at startup (M2 has no scheduler yet), call `Manager.Shutdown` on exit.
- [x] Mount the routes under the admin sub-mux per the pattern E0.7 chose.
- [x] Document the endpoints (request/response/errors) in `docs/api.md` or the OpenAPI spec if it exists.

## Out of scope

- Admin UI: [E7.7](E7-07-admin-exhibition-launcher.md).
- Season start/pause/resume and "run remaining games in fast mode": [E11.7](E11-07-admin-season-controls.md).
- Starter selection, rest and fatigue: not in the game (README assumption 4). Exhibitions and season games use the same fixed 9-player team.
- Hook sets on the game record: [E8.5](E8-05-hook-set-persistence.md).
- Auth hardening, rate limiting: [E14.5](E14-05-admin-auth.md).

## Technical notes

- **Packages / files:** `internal/api/admin_games.go`, `internal/api/admin_games_test.go`, `internal/runner/setup.go` (or `internal/league/setup.go`: a `SetupBuilder` reused by simcli/E11.4), `queries/games_admin.sql`, `cmd/server/main.go`.
- **Interfaces / types:**
  ```go
  type GameStarter interface {   // runner.Manager satisfies (E3.2)
      Start(ctx context.Context, setup engine.Setup, mode runner.Mode, pace float64) error
      List() []runner.Status
  }
  type GameRecoverer interface { Recover(ctx context.Context, id string, mode runner.Mode, pace float64) (runner.RecoveryReport, error) }
  type SetupBuilder interface { Build(ctx context.Context, awayID, homeID string, seed uint64) (engine.Setup, error) }
  type ExhibitionRequest struct { AwayTeamID, HomeTeamID string; Seed *SeedString; Mode string; Pace *float64 }
  ```
- **Config:** `ADMIN_TOKEN` (E0.7), `MAX_CONCURRENT_GAMES` (E3.2).
- **Gotchas:**
  - Start the runner with the manager's root context, never `r.Context()` (it is cancelled when the response is written).
  - `setup_snapshot` must contain everything the engine reads (hidden attributes included). It is admin/internal data and must never be returned by public endpoints.
  - Status transition `scheduled → in_progress` happens in `Lifecycle.MarkInProgress` (with `started_at`). Use a conditional update (`WHERE status = 'scheduled'`) so a double click cannot start the game twice.

## Acceptance criteria

- [x] Without a bearer token, or with a wrong one, both endpoints return 401 in the E0.7 error format; with `ADMIN_TOKEN` unset they return 503.
- [x] A valid exhibition request returns 201 with a `gameId`. The games row has `kind = exhibition`, `season_id NULL`, a seed, `engine_version`, `schema_version` and a non-empty `setup_snapshot`; status becomes `in_progress`; `GET /api/v1/stream/games/{id}` (E5.4) shows paced events.
- [x] Two exhibitions with the same teams and the same explicit seed produce identical event logs (fast mode, compared in an integration test).
- [x] Same team for both sides → 400; unknown team → 404; unknown mode → 400.
- [x] With `MAX_CONCURRENT_GAMES = 1`, a second exhibition returns 503 `at_capacity` and leaves no running orphan.
- [x] `run?mode=fast` on a `scheduled` game returns 202, the game reaches `final` with a box score, and nothing is published to the hub.
- [x] `run` on a running game → 409 `already_running`; on a final game → 409 `game_final`.
- [x] Seeds above 2^63 round-trip through request, DB and response unchanged.

## Test plan

- Handler tests with `httptest` and fakes for `GameStarter`, `GameRecoverer`, `SetupBuilder` and the games store (auth, validation, status codes, body shapes).
- Integration test with `storetest.New(t)` (temp-file DB, plain `go test`): seed a small league (E1.5), start a fast exhibition, wait for `final`, check the row and the events.
- Manual: `curl -X POST -H "Authorization: Bearer $ADMIN_TOKEN" localhost:8080/api/v1/admin/exhibition -d '{"awayTeamId":"…","homeTeamId":"…"}'` then `curl -N` the stream.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
