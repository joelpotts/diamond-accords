# E3.2 — Runner manager & concurrency limit

| Field | Value |
|---|---|
| **Epic** | E3 — Game Runner |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E3.1 |
| **Blocks** | E3.4, E3.5, E11.4, E11.7, E14.1, E14.2 |
| **Plan refs** | §4.2, §10.1, §10.5, §11.7, §13.1, §13.3, §15.1 (admin runner status), §18 |
| **Area** | backend |
| **Status** | Done |

## User story

As an operator, I want one manager that owns every running game, enforces a maximum number of concurrent games and lets me pause, resume, re-speed or abort any of them by ID, so that the server stays within its capacity and admin controls and the scheduler have a single entry point.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/runner/manager.go`:
- **No semaphore channel.** A game holds a slot exactly while it is in the `runners` map; capacity is `len(runners) >= max`, checked together with the duplicate check under the one mutex. Same guarantees, one less structure to keep in sync.
- **The factory runs under the manager lock**, so a game is never in the map without its runner. Factories must stay cheap (build engine and narrator, no I/O).
- **Status type:** `List`/`Get` return `runner.Status` (`GameID`, `Mode`, `State`, `LastSeq`, `Pace`, `StartedAt`). It has `LastSeq` (not `Seq`) and a typed `State` (`running`, `paused`, `finished`, `aborted`, `failed`). E3.2 first returned a `GameStatus{Status; Mode}` wrapper; E3.3 moved `Mode` into `runner.Status` and removed it.
- **Admin `Abort` marks the game `aborted`** through a new `Lifecycle.MarkAborted(ctx, gameID)`, a status of its own (decided 2026-11-09, over reusing `failed`): deliberate, needs no attention, never recovered by E3.4 or counted in standings. Engine errors and panics still go to `MarkFailed` with the error text as reason. Context cancellation (`Shutdown`) marks nothing; those games stay `in_progress` for E3.4. A later admin "restart" action (resume or replay an aborted season game) is left to E11.7.
- **`OnFinished` always gets the game ID:** `Run` returns an empty `GameResult` on error, so the manager sets `res.GameID` before calling back.
- **`Mode`** is a string type (now in `mode.go`, E3.3: `ModeLive`, `ModeFast`, `ModeHeadless`). The factory passes it into `runner.Options.Mode`.
- **Extras:** `Running() int`. `Metrics.StartRejected` reasons are `at_capacity`, `already_running`, `shutting_down`. `NewManager`'s first parameter is `maxGames`.
- Not wired into `cmd/server` yet (E3.5 does that, with a factory that creates each game's `store.EventWriter`).

**Revised 2026-11-06:** a runner that fails is marked `failed` through `Lifecycle.MarkFailed` (defined in E3.1). It used to call an undefined `MarkSuspended`, which collided with rain suspension (rain is removed, README working assumption 11).

§10.5: "One goroutine per live game. A `runner.Manager` owns all runners, keyed by game ID, with a bounded semaphore (`maxConcurrentGames`, e.g. 50). Runners communicate with the hub through a non-blocking publish (hub buffers per subscriber; slow clients are disconnected, not the game)."

Normal peak load is 15 concurrent live games (§13.1, §11.7). The semaphore protects against catch-up bursts (fast mode, §13.3) and admin mistakes.

Callers:
- **Scheduler** ([E11.4](E11-04-scheduler-service.md)) expects this interface:
  ```go
  type RunnerStarter interface {
      Start(ctx context.Context, setup engine.Setup, mode runner.Mode, pace float64) error // ErrAtCapacity when full
      Pause(gameID string) error; Resume(gameID string) error; SetSpeed(gameID string, m float64) error
  }
  ```
  It must not block when the manager is full: it leaves the game `scheduled` and retries next tick.
- **Admin endpoints** ([E3.5](E3-05-exhibition-game-endpoint.md), [E11.7](E11-07-admin-season-controls.md)) and the admin runner status view (§15.1).
- **Recovery** ([E3.4](E3-04-crash-recovery.md)) and **graceful shutdown** ([E14.2](E14-02-graceful-shutdown.md): "stop scheduler, flush runner buffers, mark in-progress games for recovery").

`runner.Mode` is defined by [E3.3](E3-03-run-modes.md). Until E3.3 merges, accept `Mode` as a type with only `Live` implemented and let E3.3 fill in the rest (the two stories touch different files).

## Scope

- [x] `Manager` with a map `gameID → *handle` guarded by a mutex, and a semaphore (buffered channel of size `maxConcurrentGames`).
- [x] `Start(ctx, setup, mode, pace) error`: non-blocking acquire. Returns `ErrAtCapacity` if full and `ErrAlreadyRunning` if the game ID is active. On success it builds the runner via a `Factory` (so tests inject fakes), starts one goroutine, and returns immediately.
- [x] `StartResume(ctx, setup, fromSeq, mode, pace)` hook for E3.4 (same slot/duplicate rules; the factory receives the resume seq).
- [x] Per-game controls: `Pause`, `Resume`, `SetSpeed`, `Abort(gameID) error` returning `ErrNotFound` for unknown IDs.
- [x] `List() []Status` and `Get(id) (Status, bool)`, using `Runner.Status()` (E3.1), sorted by game ID for stable output.
- [x] Completion: when a runner's `Run` returns, release the slot, remove the handle, then invoke `OnFinished(GameResult, error)` callbacks (the scheduler's `GameFinished`, §4.3). Callback panics are recovered and logged.
- [x] Failure handling: if `Run` returns a non-abort error or panics, call `Lifecycle.MarkFailed(ctx, gameID, reason)` (status `failed`, E3.1) so the game is visible to admins and not silently stuck `in_progress`. There is no automatic retry. Process crashes are covered by E3.4 instead.
- [x] `Shutdown(ctx) error`: refuse new starts (`ErrShuttingDown`), cancel every runner's context, wait for all goroutines (bounded by `ctx`). Runners flush on cancel (E3.1). Their games stay `in_progress` so E3.4 resumes them on the next start.
- [x] Metrics hook: a small `Metrics` interface (`GamesRunning(n)`, `StartRejected(reason)`) with a no-op default, so E14.1 wires Prometheus ("live games" metric, §18) without the runner importing it.

## Out of scope

- Mode-specific wiring (no publish in fast mode, no persistence in headless): [E3.3](E3-03-run-modes.md).
- Deciding which games to start and when: [E11.4](E11-04-scheduler-service.md).
- Distributed runners across instances: post-v1 (§11.8).

## Technical notes

- **Packages / files:** `internal/runner/manager.go`, `internal/runner/manager_test.go`.
- **Interfaces / types:**
  ```go
  var (ErrAtCapacity, ErrAlreadyRunning, ErrNotFound, ErrShuttingDown = errors.New(...)...)
  type Factory func(setup engine.Setup, mode Mode, pace float64, fromSeq int64) (*Runner, error)
  type Manager struct { /* mu, runners map[string]*handle, sem chan struct{}, wg sync.WaitGroup */ }
  func NewManager(max int, f Factory, lc Lifecycle, log *slog.Logger, opts ...ManagerOption) *Manager
  func (m *Manager) Start(ctx context.Context, setup engine.Setup, mode Mode, pace float64) error
  func (m *Manager) OnFinished(fn func(GameResult, error))
  func (m *Manager) Shutdown(ctx context.Context) error
  type Status struct { GameID string; Mode Mode; State string; Seq int64; Pace float64; StartedAt time.Time }
  ```
- **Config:** `MAX_CONCURRENT_GAMES` (default 50; shared with E11.4).
- **Gotchas:**
  - The runner goroutine must use a context derived from the manager's root context, **not** the HTTP request's context: an admin request that starts a game returns immediately and its context is cancelled.
  - Check-and-insert for duplicates and the semaphore acquire must happen under one lock so two concurrent `Start(id)` calls cannot both succeed.
  - Release the slot before calling `OnFinished`, so a callback that starts the next game (scheduler) does not see a false `ErrAtCapacity`.

## Acceptance criteria

- [x] With `max = 2`, a third `Start` returns `ErrAtCapacity` immediately (no blocking, < 1 ms); after one game finishes, a new `Start` succeeds.
- [x] Two concurrent `Start` calls for the same game ID: exactly one succeeds, the other returns `ErrAlreadyRunning` (`-race`, 1,000 iterations).
- [x] `Pause`/`Resume`/`SetSpeed`/`Abort` reach the right runner; unknown IDs return `ErrNotFound`.
- [x] `List()` reports every running game with its state and last seq.
- [x] `OnFinished` is called exactly once per game with the result; the slot is free at that time.
- [x] A runner that returns an engine error causes `MarkFailed` (status `failed`) and frees its slot; other games keep running.
- [x] `Shutdown` with 10 fake runners returns after all goroutines exit; each runner's sink was flushed; later `Start` returns `ErrShuttingDown`.
- [x] 50 concurrent fake games at pace 0 complete under `-race` without deadlock.

## Test plan

- Unit tests with a fake `Factory` producing runners backed by scripted fake engines and fake ports (from E3.1).
- Race and stress test (`go test -race -count=20 ./internal/runner -run Manager`).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
