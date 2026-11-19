# E11.7 — Admin season controls

| Field | Value |
|---|---|
| **Epic** | E11 — League & Season |
| **Milestone** | M4 |
| **Points** | 3 |
| **Depends on** | E11.1, E11.2, E11.3, E11.4, E0.7, E3.5, E7.10, E3.2, E3.3, E10.5 |
| **Blocks** | E14.5 |
| **Plan refs** | §10.2, §10.3, §13.1, §13.3, §14, §15.1 (`/admin`) |
| **Area** | backend / frontend |
| **Status** | To do |

## User story

As an admin, I want REST endpoints and a simple admin panel to create, start, pause, resume, speed up and fast-forward a season, and to force-run a single game, so that I can operate a Monday-to-Friday season without touching the database.

## Context

**Revised 2026-11-19 (planned, from E11.4):** the service is `league.SeasonScheduler` (in `cmd/server`'s `gameServices.scheduler`). Its methods take a context: `Start(ctx, season)`, `Pause`, `Resume`, `SetPace(ctx, season, m)`, `ForceRun(ctx, gameID, mode)`, `FastForwardRemaining(ctx, season)`, plus `GamesBehind()`. Errors to map: `league.ErrBadTransition` (409), `league.ErrTeamBusy` and `league.ErrGameNotScheduled` (409), `league.ErrNotSeasonGame` and `league.ErrBadPace` (400), `store.ErrNotFound` (404). Seasons are created with `league.CreateSeason(..., CreateOptions{Scheduler: league.ScheduleWith(schedule.Games, log)})` (E11.3).

**Revised 2026-11-19 (planned):** the default season is 20 teams × 114 games, Monday to Friday, no games on Saturday or Sunday (see E11.1). The create endpoint and form accept `restDays` and validate with the same config rules; `startsAt` must be a Monday-style playing slot. Pause, resume and fast-forward only matter on playing days; what happens on Saturday and Sunday is undecided and out of scope.

**Revised 2026-11-06:** there are no postponed games (no rain, README working assumption 11). Broken games are `failed` (E3.1 `Lifecycle.MarkFailed`, E6.4); this story lets admins list them and replay them from the start (E3.5). They are never retried automatically.

**§13.3 Admin controls:** "start/pause season, adjust speed, force-run a game, run remaining games in fast mode."

**§14 REST API.** Base path `/api/v1`, JSON. Admin routes require `Authorization: Bearer <ADMIN_TOKEN>`. The token middleware comes from [E0.7](E0-07-http-server-skeleton.md) and is hardened later by E14.5.

| Method | Path | Description |
|---|---|---|
| POST | `/admin/seasons` | Create season (generate league/schedule) |
| POST | `/admin/seasons/{id}/start` · `/pause` · `/resume` | Season control |
| POST | `/admin/games/{id}/run?mode=live\|fast` | Run a single game |

§14 has no endpoint for "adjust speed" or "run remaining in fast mode", although §13.3 asks for both. This story **adds** `/speed`, `/fast-forward` and `/status` (marked *added* below).

**Error format (§14):** `{ "error": { "code": "not_found", "message": "…" } }`.

**Pacing (§10.2).** "Global speed multiplier per season (e.g. `1.0` live, `0` fast mode for backfills/tests)." The multiplier scales `displayMs`, so 0 means unpaced. Use the same semantics as `Runner.SetSpeed` in E3.1.

**Modes (§10.3):** live = paced + broadcast + persisted; fast = unpaced + persisted + not broadcast.

**Season status machine** (from E11.1): `draft → scheduled → running ⇄ paused → completed`.

## Scope

- [ ] `POST /api/v1/admin/seasons`
  - Body: optional `SeasonConfig` overrides (name, seed, startsAt, teams, gamesPerTeam, slotLength, restDays, paceMultiplier, …).
  - Validates (E11.1), then creates the league structure, schedule and slots (E11.1–E11.3) in one transaction.
  - Returns `201 {id, status:"scheduled", gameDays, totalGames, startsAt, endsAt, scheduleReport}`.
  - An invalid config returns `422` with code `invalid_config` and the validation messages.
- [ ] `POST /api/v1/admin/seasons/{id}/start`: `scheduled → running`. If `startsAt` is in the past, the scheduler's catch-up behaviour (E11.4) applies. The response says how many games are behind.
- [ ] `POST /api/v1/admin/seasons/{id}/pause`: `running → paused`. No new games start, and active runners pause.
- [ ] `POST /api/v1/admin/seasons/{id}/resume`: `paused → running`. Time spent paused is **not** added to the schedule. Games now overdue follow the E11.4 catch-up rule. Document this.
- [ ] *(added)* `POST /api/v1/admin/seasons/{id}/speed` with body `{ "paceMultiplier": 0.5 }`. Updates `seasons.config.paceMultiplier` and applies it to active runners (`SetSpeed`) and future starts. The value must be `>= 0`.
- [ ] *(added)* `POST /api/v1/admin/seasons/{id}/fast-forward` with body `{ "throughGameDay": 40 }` or `{}` for all remaining. Runs those games in fast mode in game-day order, respecting the per-team ordering guard. Returns `202` with a count.
- [ ] `POST /api/v1/admin/games/{id}/run?mode=live|fast`: extend E3.5's handler for **season** games. A force-run game must be `scheduled`, and its teams' earlier games must all be finished, otherwise `409 invalid_state`. It then goes through the same atomic claim and `PrepareSetup` (E11.4) as a scheduled start, so the snapshot and ordering rules are the same.
- [ ] *(added)* `GET /api/v1/admin/seasons/{id}/status` returns status, current game-day, next slot time, live/fast/queued game counts, games behind, failed count and paceMultiplier.
- [ ] *(added)* `GET /api/v1/admin/games?status=failed` (optional `seasonId`) lists failed games: `id`, `seasonId`, `gameDay`, teams, `failureReason`, `endedAt`. There is no automatic retry. An admin can replay a failed game from the start with E3.5's `POST /admin/games/{id}/replay`; force-running it with `run` returns `409 game_failed`.
- [ ] **Transition semantics:**
  - Repeating the current state is a `200` no-op (for example, `start` on a running season).
  - Illegal transitions return `409 invalid_state`.
  - An unknown season returns `404 not_found`.
  - A missing or invalid token returns `401 unauthorized`.
- [ ] **Frontend:** a "Season" panel on `/admin` (next to the E7.7 exhibition launcher):
  - a create form with a few key fields (teams, gamesPerTeam, slotLength, rest days, start time, seed);
  - start, pause and resume buttons enabled according to status;
  - a pace multiplier input and a fast-forward action with confirmation;
  - the status card from `/status`, polled every 10 s;
  - a "Failed games" list (from the endpoint above) with each game's reason and a **Replay** button (confirmation dialog, then E3.5's replay endpoint), shown only when there are any.

  It uses the API client from E7.10 and sends the admin token from the existing admin settings.
- [ ] Log every admin action with `slog` (`season_id`, action, actor = "admin").

## Out of scope

- Hardened auth (multiple admins, rotation, audit trail): E14.5.
- Editing schedules or rosters by hand.
- Postseason controls (§13.4, stretch).
- Public season read endpoints (`GET /seasons`, `/schedule`, `/standings`): E12.6.

## Technical notes

- **Packages / files:** `internal/api/admin_seasons.go`, `internal/api/dto/admin_season.go`, `web/src/views/admin/SeasonControls.vue`, `web/src/api/admin.ts`.
- **Interfaces / types:** handlers call `league.Service` (`CreateSeason`, `Start`, `Pause`, `Resume`, `SetPace`, `FastForward`, `ForceRun`, `Status`) and never the store directly. Register the routes with Go 1.22+ `ServeMux` patterns, for example `mux.Handle("POST /api/v1/admin/seasons/{id}/start", adminOnly(h.start))`.
- **Gotchas:**
  - Season creation for the default 20 × 114 (and a 30 × 162 league) must finish in a few seconds (E11.2 budget), so it can run synchronously.
  - Status changes must be persisted (`seasons.status`) before the scheduler acts. The scheduler reads status from the DB on every tick, so a restart keeps the paused or running state.
  - Do not expose hidden attributes in any admin season DTO (only `/admin/players/{id}/attributes` does that).

## Acceptance criteria

- [ ] `POST /admin/seasons` with the dev config returns 201. The DB then contains the season (`scheduled`) and the expected game count. A second identical call creates a second, independent season.
- [ ] An invalid config (for example `teams: 31` with 2×3 divisions) returns 422 `invalid_config` in the §14 error format.
- [ ] Start, then pause, then resume behaves as specified. While paused, no `games` row changes to `in_progress`, and active runners emit no events. After resume, events continue at the same `seq` with nothing lost.
- [ ] `start` on a running season returns 200 with no change. `resume` on a `scheduled` season returns 409 `invalid_state`.
- [ ] `/speed` with `0.5` halves `displayMs` delays for active and future games. A negative value returns 422.
- [ ] `/fast-forward` with `throughGameDay: N` leaves every game up to day N `final` (or `failed`, if a game broke). Games after N are untouched. Standings are consistent: total W equals total L equals the number of final games.
- [ ] Force-running a season game whose team has an unfinished earlier game returns 409. A valid force-run starts exactly one runner with a populated `setup_snapshot`.
- [ ] All admin endpoints return 401 without a valid bearer token.
- [ ] The frontend panel shows the season status and its buttons work against the dev server. A Vitest test covers enabling and disabling buttons by status.

## Test plan

- Go `httptest` handler tests with a fake `league.Service` for status codes, error format and auth.
- Integration (`storetest.New(t)`, temp-file DB): create, start, fast-forward and complete a dev season through the HTTP API.
- Vitest: `SeasonControls.vue` button state and form validation. Optional Playwright smoke test of the admin flow.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
