# E16.5 — Dev cycle and admin controls

| Field | Value |
|---|---|
| **Epic** | E16 — Persistent League Foundation |
| **Milestone** | M5 |
| **Points** | 3 |
| **Depends on** | E16.4 |
| **Blocks** | — |
| **Plan refs** | M5 plan §2 (the dev cycle config), §13 (Admin: cycle status, "run next step now", failed steps) |
| **Area** | backend / frontend |
| **Status** | Done |

> **Revised 2026-12-01 (planned):** E16.4 shipped `Cycle.Status` (`CycleStatus` with `Persistent`, `RetryAt` and `Recent []StepRecord`), `Cycle.Tick` (safe to call from handlers) and `league.Backoff`. `make league-season` already runs the persistent league on the cycle with `LEAGUE_CYCLE` for the config path; the dev cycle config can plug into it.

## User story

As a developer and admin, I want a whole week of the persistent league squeezed into half an hour on my machine, and an admin panel that shows where the cycle is, what failed and lets me push it on, so that I can watch Monday-to-Monday locally and fix a stuck weekend without touching the database.

## Context

**Revised 2026-12-01 (implemented):** differences from the text below.

- **E16.4's `CycleStatus` changed:** `WaitingFor` now uses this story's words (`games`, `paused`, `time`, `nothing`; E16.4 had `season`, `time` and `""`), and it gained `SeasonStatus` and `CanAdvance`. `CycleDeps.Dev` gates `Advance`.
- **One step runner:** `Tick`, `Advance` and `Retry` share `Cycle.execute` (claim, step, done row; failure recorded) under the tick lock. A failure comes back wrapped in the new `league.ErrStepFailed`, which the API maps to 500 `step_failed`; ticks swallow it as before (recorded and backing off).
- **Advance:** before season 1 it creates it; with games left it fast-forwards them through the scheduler; a paused season or a failing step is `ErrNothingToDo` (409). An early next season starts at the current slot, which in the dev cycle can be the same slot the season before started in; its `next_season` row still records the planned time.
- **Retry** runs the step only when it is due apart from its backoff (checked with the backoff cleared); otherwise 409 with what it waits for.
- **Without a cycle** (or a status that isn't persistent), `GET /admin/cycle` is exactly `{"enabled": false}`. Error messages drop the `league: ` and `nothing to do: ` prefixes (`"no step is failing"`).
- **The panel:** each time shows UTC with the local time on a line under it (two side-by-side columns were cut off at 375 px); the first step is called "First season" in the history; Advance is hidden, not disabled, outside dev, with a "Dev only" note next to it in dev. Admin actions are logged by the cycle (`admin action`, `actor=admin`, `season_id`, `step` or `fast_forward_games`).
- **Manual runs** (ports 18123/18124 and Vite 5181, scratch databases): one dev-cycle server left alone; another advanced through the API: fast-forward (30 games), the close by itself once they finished, Audit, Reveal, S2, then fast-forward again. The server left alone ran the dev week by itself: S1 at 13:42 UTC, its games done and closed at 14:01, the Audit at 14:06, the Reveal at 14:09 and S2 at 14:12:00 UTC, 30 minutes after S1. Screenshots of the panel at 375 and 1280 px: no horizontal scroll on the page or in the times table, no animation classes.

E16.4 runs the weekly cycle in the server. A real week takes a week, which is no use for development. This story ships a dev cycle (6 teams, short slots, a weekend of minutes), a `make` target to run it, and the admin endpoints and panel section: the cycle's status, a dev-only "advance" and a retry for a failed step.

**Product decisions (already made):**

- A **dev cycle config** squeezes everything into minutes (6 teams, short slots, a short Audit and Reveal) so it can be watched locally (M5 plan §2).
- Admin: cycle status, a "run next step now" control (**dev only**), and failed-step reporting (M5 plan §13).
- A simple, static UI: no animations or transitions (not even `animate-pulse`), a pointer cursor on every clickable element, side panels never stretch to long lists.
- Admin routes need the bearer token (E0.7, E11.7). The admin panel is one page with one token prompt (`web/src/views/AdminView.vue`).
- Never run anything on `:8080` or against `data/baseball.db` (the user's server and league).

**Decision (the dev week):** 6 teams × 10 games with 2-minute slots: 10 game-days, 20 minutes of games at pace 0.1 (a game takes about 1.5 minutes). The Audit is 4 minutes after the last game-day's slot ends (24 minutes into the "week"), the Reveal 3 minutes later (27), the next season 3 minutes after that (30). The plan's "5-minute slots" would make a dev week 100 minutes; 2 minutes matches `config/season.dev.yaml`. `simcli schedule` schedules 6 teams × 10 games over 10 game-days for seeds 1-5 (checked while writing this story).

**Decision (advance):** `POST /admin/cycle/advance` exists only with `APP_ENV=dev` (anything else: 403 `dev_only`). It does the next thing at once: while the season is running it fast-forwards the remaining games (E11.4's `FastForward(season, 0)`; the close follows when they finish); otherwise it runs the next step now, ignoring its time but never the order. A next season advanced early starts at the current slot instead of its planned time, so later times move with it. Results don't depend on times (seeds come from the season number), only timestamps do.

**Decision (retry in every environment):** E16.4 retries a failed step by itself with a backoff (up to an hour). `POST /admin/cycle/retry` re-runs the failing step now, in any environment, but only if it is already due; it never skips time. After fixing the cause (a bad content file, a full disk), an admin doesn't have to wait an hour.

### How it works today

- **E16.4:** `league.Cycle` with `Tick`, `Wake`, `Status(ctx) (CycleStatus, error)`, `Healthy`; `CycleConfig` loaded from `CYCLE_CONFIG_PATH` (default `config/cycle.default.yaml`); `cycle_steps` holds done and failed steps with attempts and the last error; failures back off `min(1m × 2^(attempts−1), 1h)`. The cycle runs only on a file league (`league.BootResult.Mode` `seeded` or `file`, E16.2).
- **E16.1/E16.2:** `config/league.dev.yaml` (6 teams, 2 leagues of 1 division); `LEAGUE_CONFIG_PATH` (default `config/league.yaml`); the server seeds an empty database from it.
- **Process config:** `Env` (`APP_ENV`, `dev`/`test`/`prod`, default `dev`; `internal/config/config.go:29`, `EnvDev`).
- **Admin API:** `internal/api/admin_seasons.go` registers routes behind `adminOnly` when `Deps.Seasons` is set (`seasonRoutes`, line 37); the service is the `SeasonAdmin` interface (lines 19-29) implemented by `league.Admin`. Errors use `{"error": {"code", "message"}}`; `CodeInvalidState` is 409 (line 35). `docs/api.md` documents the admin routes.
- **Admin panel:** `web/src/views/AdminView.vue` (sections Exhibition, Live games, Season; `SeasonControls` shows once a token is saved). `web/src/components/admin/SeasonControls.vue` polls status every 10 s; its button rules are in `seasonActions.ts`; calls are in `web/src/api/admin.ts` (`getSeasonStatus`, `seasonAction`, `fastForwardSeason`, …); types in `web/src/types/api.ts`. Tests: `web/src/components/admin/__tests__/SeasonControls.spec.ts`, `AdminView.spec.ts`.
- **Make targets:** `demo`, `season` (`Makefile:32-101`) each use their own database (`DEMO_DB`, `SEASON_DB`) and `ADMIN_TOKEN=dev`, `PORT` for the API.

## Scope

### 1. The dev cycle

- [x] `config/cycle.dev.yaml`:

```yaml
# The dev cycle (E16.5): a week in half an hour, for watching locally with
# config/league.dev.yaml (6 teams). 10 game-days of 2 minutes, the Audit 4
# minutes after the last one ends, the Reveal 3 minutes later, the next
# season 3 minutes after that.
anchor: now          # season 1 starts at the current slot
period: 30m
auditAfter: 24m
revealAfter: 27m
season:
  gamesPerTeam: 10
  slotLength: 2m
  seasonDuration: 30m
  restDays: []
  paceMultiplier: 0.1
  maxConcurrentGames: 3
```

  It must pass `CycleConfig.Validate(6, 2, 1)` (a test), and season 1 must schedule for the dev league's seed.
- [x] `make cycle`: a fresh dev database each run unless `NEW=0`, the server and the web dev server, like `make season`:

```make
# The persistent league's weekly cycle in half an hour (E16.5): the 6-team dev
# league, a new database each run (NEW=0 keeps it), the server and the UI.
# /admin (token "dev") shows the cycle and can advance it.
CYCLE_DB ?= data/cycle.db
CYCLE_ENV = DATABASE_PATH=$(CYCLE_DB) ADMIN_TOKEN=dev HTTP_ADDR=:$(PORT) APP_ENV=dev \
	LEAGUE_CONFIG_PATH=config/league.dev.yaml CYCLE_CONFIG_PATH=config/cycle.dev.yaml

cycle:
ifeq ($(NEW),1)
	@rm -f $(CYCLE_DB) $(CYCLE_DB)-wal $(CYCLE_DB)-shm
endif
	@trap 'kill 0' INT TERM EXIT; \
	$(CYCLE_ENV) go run ./cmd/server & \
	VITE_API_TARGET=http://localhost:$(PORT) npm --prefix web run dev & \
	wait
```

  Add `cycle` to `.PHONY`. The server seeds the empty database itself (E16.2), so no seed step is needed.

### 2. Admin endpoints (`internal/api/admin_cycle.go`, `internal/api/dto/admin_cycle.go`)

- [x] A `CycleAdmin` interface in `internal/api` (`Status`, `Advance`, `Retry`), implemented by `*league.Cycle`; `Deps.Cycle` is set by `cmd/server` only when the cycle runs. Routes, all behind `adminOnly`:

| Method | Path | Result |
|---|---|---|
| GET | `/api/v1/admin/cycle` | 200 the status below. Without a cycle (random league): 200 `{"enabled": false}` |
| POST | `/api/v1/admin/cycle/advance` | dev only. 202 `{"action": "fast_forward", "games": 24}` while the season runs; 200 `{"action": "step", "step": "audit", "state": "audited"}` after running a step. 403 `dev_only` outside `APP_ENV=dev`. 409 `invalid_state` if a step is failing (retry it first) or nothing can advance (the season is paused). 404 `not_found` without a cycle |
| POST | `/api/v1/admin/cycle/retry` | 200 `{"step": "audit", "state": "audited"}` when the failing step now succeeds; 409 `invalid_state` when nothing is failing or the step isn't due; 500 `step_failed` with the new error when it fails again (the failure is recorded as usual) |

- [x] The status body (`dto.CycleStatus`):

```json
{
  "enabled": true,
  "season": {"id": "S3", "number": 3, "status": "running"},
  "state": "running",
  "times": {"startsAt": "2026-12-14T00:00:00Z", "closeAt": "2026-12-18T18:00:00Z",
            "auditAt": "2026-12-19T00:00:00Z", "revealAt": "2026-12-20T12:00:00Z",
            "nextSeasonAt": "2026-12-21T00:00:00Z"},
  "next": {"step": "close", "dueAt": null, "waitingFor": "games"},
  "failed": null,
  "history": [{"seasonId": "S2", "step": "next_season", "status": "done", "attempts": 1,
               "dueAt": "2026-12-14T00:00:00Z", "doneAt": "2026-12-14T00:00:00Z", "error": null}],
  "canAdvance": true
}
```

  `next.waitingFor` is `games` (close, while games remain), `paused` (the season is paused), `time` (Audit, Reveal, next season before their times) or `nothing` (due now). `failed` is `{"step", "attempts", "error", "lastAttemptAt", "retryAt"}` or null. `history` is the last 20 `cycle_steps` rows, newest first. `canAdvance` is true only in dev. Times are RFC3339 UTC. No lore data, no seeds.
- [x] `league.Cycle` gains:

```go
// AdvanceResult says what Advance did.
type AdvanceResult struct {
	Action string     // "fast_forward" or "step"
	Games  int        // fast_forward: games sent to fast mode
	Step   StepName   // step: the step that ran
	State  CycleState // the state after it
}

// ErrDevOnly: Advance outside APP_ENV=dev. ErrNothingToDo: no failing step to
// retry, or nothing can advance now.
var ErrDevOnly, ErrNothingToDo = errors.New(...), errors.New(...)

// Advance does the next thing now (dev only, CycleDeps.Dev): fast-forwards a
// running season's remaining games, or runs the next step ignoring its time.
func (c *Cycle) Advance(ctx context.Context) (AdvanceResult, error)

// Retry runs the failing step now if it is due; otherwise ErrNothingToDo.
func (c *Cycle) Retry(ctx context.Context) (StepName, CycleState, error)
```

  `CycleDeps.Dev bool` is set from `cfg.Env == config.EnvDev`. Both go through the same locked step runner as `Tick` (claim, step, done row), so a tick and an advance can't run a step twice. Log each call as an admin action (`action`, `actor: "admin"`, `season_id`, `step`), like `league.Admin.action`.
- [x] `docs/api.md`: the three routes, the body, the codes (`dev_only`, `invalid_state`, `step_failed`).

### 3. The admin panel (`web/src/components/admin/CycleControls.vue`)

- [x] A "League cycle" section in `AdminView.vue` above "Season", shown once a token is saved (like `SeasonControls`), hidden entirely when `enabled` is false. It polls `GET /admin/cycle` every 10 s (TanStack Query `refetchInterval`, like `SeasonControls`).
- [x] It shows, as plain text and a small table:
  - the season (`Season 3`) and the state in words: *Playing*, *Closed*, *Audited*, *Revealed*;
  - the week's times (start, close, Audit, Reveal, next season) in UTC and local time;
  - the next step and what it waits for (*Waiting for the games to finish*, *Paused: resume the season to finish it*, *Due Sat 19 Dec 00:00 UTC*, *Due now*);
  - a failing step, when there is one, in a red-bordered box: step, attempts, the error text, the next automatic retry, and a **Retry now** button (confirmation with `window.confirm`);
  - the history, the last 20 steps in a table inside a box with a fixed maximum height and its own scroll (`max-h-64 overflow-y-auto`), so the panel never stretches;
  - **Advance** (only when `canAdvance`): the label says what it will do (*Fast-forward the remaining games*, *Run the Audit now*, …), with a confirmation.
- [x] Rules in `web/src/components/admin/cycleActions.ts` (pure, unit-tested): the state label, the "waiting for" sentence, the Advance label and whether Advance and Retry are enabled. Calls in `web/src/api/admin.ts`: `getCycleStatus`, `advanceCycle`, `retryCycleStep`. Types in `web/src/types/api.ts`: `CycleStatusDTO`, `CycleAdvanceDTO`.
- [x] Static and accessible: no transitions or spinners (a "Loading…" text), `cursor-pointer` on every button, `scope="col"` on table headers, the error box has `role="alert"`. A 403/409/500 from an action is shown as the server's message, as `SeasonControls` does.

### 4. Docs

- [x] `docs/league.md`: the dev cycle (timings, `make cycle`, advance and retry). `README.md`: `make cycle` next to `make season`.

## Out of scope

- The steps' contents (E18.2, E18.4, E19.6, E21.1, E21.3) and the offseason pages (E23.1).
- Editing cycle times from the panel: change the config file and restart.
- Hardened admin auth: E14.5.

## Technical notes

- **Packages / files:** `config/cycle.dev.yaml`, `Makefile`; `internal/league/cycle.go` (`Advance`, `Retry`, `Dev`); `internal/api/admin_cycle.go`, `internal/api/dto/admin_cycle.go`, `internal/api/server.go` (`Deps.Cycle`); `cmd/server/main.go`; `web/src/components/admin/CycleControls.vue`, `cycleActions.ts`, `__tests__/`; `web/src/views/AdminView.vue`; `web/src/api/admin.ts`; `web/src/types/api.ts`; docs.
- **Determinism:** advancing changes only times (`startsAt`, `At`), never seeds or results: a season's seed comes from its number (E16.3).
- **Admin-only data:** `last_error` texts may contain internal details; they are only on admin routes.
- **Vue conventions:** `<script setup lang="ts">`, `defineOptions({ name: 'CycleControls' })`, `computed` over watchers, a comment naming the story. Re-read files after `npm --prefix web run format`/`lint`.

## Acceptance criteria

- [x] `config/cycle.dev.yaml` validates for the dev league, and a fake-clock test runs two full dev weeks (S1 → S3) through `Tick` alone.
- [x] `make cycle` starts a server that seeds `data/cycle.db` with 6 teams and starts Season 1 at the current slot; within 30 minutes Season 2 starts by itself (manual check, on a free port, never 8080).
- [x] `GET /admin/cycle` returns the body above on a file league and `{"enabled": false}` on a random league; 401 without the token.
- [x] In dev, `advance` on a running season fast-forwards its games (202 with a count) and, once they finish, each further `advance` runs close, audit, reveal and next season in order; with `APP_ENV=prod` it returns 403 `dev_only`.
- [x] With a step made to fail (an injected `StepFunc` error), the status shows `failed` with the error and the retry time; `retry` returns 500 `step_failed` while it still fails and 200 once fixed; `retry` with nothing failing returns 409.
- [x] The panel: labels and button state by status are unit-tested (`cycleActions.spec.ts`); `CycleControls.spec.ts` covers the failing box and Retry, Advance hidden outside dev, the confirmations, the history box's height cap, and that the section is absent when `enabled` is false. Requests go to `/api/v1/admin/cycle*` with the token.
- [x] Screenshots at 375 and 1280 px show no horizontal scroll and no animation classes.

## Test plan

- `go test ./internal/league -run 'Cycle' -count=1`; `go test ./internal/api -run 'Cycle' -count=1` (a fake `CycleAdmin` for codes, auth, error format; one integration test with the real cycle on `storetest.New(t)`).
- Web: `npm --prefix web run type-check`, `test:unit -- --run`, `check:lint`, `check:format`, `build-only`, `test:e2e`.
- Look at the page: `make cycle PORT=18123` with Vite on 5181 (`VITE_API_TARGET=http://localhost:18123 npx vite --port 5181 --strictPort`), screenshots with a throwaway Playwright config at 375 and 1280 px.
- Always: `gofmt -l cmd internal`, `go vet ./...`, `go build ./...`, `go test ./... -count=1`, `go test -race -short -count=1 ./...`, `make lint`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
