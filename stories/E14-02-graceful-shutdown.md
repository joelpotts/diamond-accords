# E14.2 — Graceful shutdown

| Field | Value |
|---|---|
| **Epic** | E14 — Ops & Hardening |
| **Milestone** | M4 |
| **Points** | 2 |
| **Depends on** | E3.2, E3.4, E5.5, E6.2, E11.4, E0.7, E5.1 |
| **Blocks** | — |
| **Plan refs** | §10.1, §10.4, §10.5, §11.6 (server settings), §18 (Deploy) |
| **Area** | backend |
| **Status** | Done |

## User story

As an operator deploying a new version mid-season, I want the server to shut down cleanly on SIGTERM by stopping the scheduler, flushing every game's buffered events and closing all streams, so that no events are lost and every in-progress game resumes exactly after restart.

## Context

**Revised 2026-11-20 (implemented):** how the code differs from the text below. Sequence and deploy notes: [docs/ops/shutdown.md](../docs/ops/shutdown.md).
- **Most of it already existed.** E3.2, E3.4, E5.5 and E11.4 gave `Manager.Shutdown` (runners stop at an event boundary, flush, and leave the game `in_progress`), the hub, the scheduler and recovery. What E14.2 added is the order, the deadline and the rest: `cmd/server/shutdown.go` (`shutdownPlan.run`); the old code shut the HTTP server down first and only then stopped the scheduler and the games, so late events could be produced after the streams had closed.
- **`SHUTDOWN_TIMEOUT`** (default 25 s, validated) replaces the hard-coded 10 s. The whole sequence shares one deadline.
- **Readiness:** a `draining` readiness check, not a separate flag on the handler; `/healthz` is untouched.
- **A second signal** exits with code 1 through `forceExitOnSignal`; the first no longer uses `signal.NotifyContext` (its `stop` would restore the default action, which would end the process with the signal's code rather than 1).
- **Summary line** has `games_stopped`, `duration` and `clean`. There is no `events_flushed`: the flush happens inside each game's writer, which doesn't report a count; a game logs its last `seq` when it stops. A failed flush is logged by the runner (`sink flush failed`, with the game and `seq`), with no pending count for the same reason.
- **No `games.shutdown_at`** (optional): the log lines are enough.
- **No goleak:** it isn't a dependency of the project; the test compares `runtime.NumGoroutine` before and after instead.
- **Compose** `stop_grace_period` is 30 s (it was 15 s); Kubernetes, Fly.io and systemd values are in the docs.
- **Verified** with the in-process test (5 games, 50 viewers, under 5 s, `-race`, 5 runs) and by hand: a real server with 3 demo games exited on `SIGTERM` in about 10 ms with `clean=true`.

§18: "Graceful shutdown: stop scheduler, flush runner buffers, mark in-progress games for recovery." §11.6: "make graceful shutdown close all subscriber channels." Crash recovery (§10.4, [E3.4](E3-04-crash-recovery.md)) finds games with status `in_progress`, reads the last persisted `seq`, re-creates the engine from the stored setup, fast-forwards to `seq`, then continues live. Viewers' `EventSource` connections reconnect (`retry: 3000`) and get a fresh snapshot (Live) or resume via `Last-Event-ID` (game stream).

So a graceful shutdown only needs to guarantee: (1) no new games start, (2) every event already produced is flushed, (3) games stay `in_progress` so recovery picks them up, (4) the HTTP server exits within the orchestrator's grace period (Docker default 10 s; configure 30 s).

Pieces this story orchestrates:
- Scheduler stop ([E11.4](E11-04-scheduler-service.md)).
- Runner manager `StopAll(ctx)` ([E3.2](E3-02-runner-manager-concurrency.md)): each runner stops at the next event boundary (timer select on ctx, §10.2) and calls `EventWriter.Flush` ([E6.2](E6-02-copy-event-writer.md)).
- Stream close via `RegisterOnShutdown(hub.Close)` ([E5.5](E5-05-streaming-server-config.md)).

## Scope

- [x] `cmd/server`: `signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)`. On signal, run the shutdown sequence with an overall deadline `SHUTDOWN_TIMEOUT` (default 25 s):
  1. Flip readiness: `/readyz` returns 503 immediately (so the proxy/orchestrator stops routing new traffic).
  2. Stop the scheduler (no new game starts, no catch-up).
  3. `runnerManager.StopAll(ctx)`: cancel each runner's context. Each runner finishes the event it is on (never mid-batch persistence of a half-applied `Next()` batch), flushes its writer, and exits **without** changing game status (stays `in_progress`). Wait for all with the deadline.
  4. `hub.Close()` closes subscriber channels, so stream handlers return (writing `: shutdown`).
  5. `httpServer.Shutdown(ctx)` drains normal requests.
  6. Close the store (`store.Close()`: reader pool, then the writer, which checkpoints the WAL into the main DB file). Log a summary (`games_stopped`, `events_flushed`, `duration`).
- [x] If a runner's flush fails or the deadline expires: log an error with `game_id` and pending count. Recovery regenerates unflushed events deterministically, so this is safe but logged.
- [x] Optionally record `games.shutdown_at`/a log line for diagnostics. Do **not** set a new status. Recovery keys off `in_progress` (§10.4).
- [x] Second signal during shutdown: exit immediately (code 1) after logging.
- [x] Docker: `stop_grace_period: 30s` in compose. Document Kubernetes `terminationGracePeriodSeconds` if relevant.
- [x] `docs/ops/shutdown.md`: sequence, timeouts, what viewers see, how recovery resumes.

## Out of scope

- Recovery itself ([E3.4](E3-04-crash-recovery.md)).
- Stream-level timeout and close mechanics ([E5.5](E5-05-streaming-server-config.md)).
- Zero-downtime / multi-instance rolling deploys (§11.8, future, not a story). With a single SQLite file and one writer, two server instances must never run against the same DB file, so a deploy is stop-then-start.

## Technical notes

- **Packages / files:** `cmd/server/main.go`, `cmd/server/shutdown.go`, `internal/runner/manager.go` (`StopAll`), `internal/league/scheduler.go` (`Stop`).
- **Order matters:** stop producers (scheduler, runners) before consumers (hub, HTTP). Closing the hub first would let runners publish into a closed hub (it is a no-op, but events would be missing for viewers until restart).
- **Gotcha:** `http.Server.Shutdown` does not wait for hijacked/streaming handlers to "become idle". It waits for active connections, and SSE handlers never become idle, so the hub must close streams first (via `RegisterOnShutdown` or explicitly before `Shutdown`).
- **Gotcha:** runners in a paced `time.Timer` wait must select on `ctx.Done()` (E3.1 AC: cancellation within 100 ms).

## Acceptance criteria

- [x] With 5 live games and 50 SSE viewers, SIGTERM exits with code 0 in < 5 s.
- [x] After shutdown, for every game, `max(seq)` in `game_events` equals the last seq the runner published (no unflushed events lost). Verified in an integration test.
- [x] All 5 games remain `in_progress`. After restart, recovery resumes each one at `seq+1` with events identical to an uninterrupted run (determinism check against a reference run of the same seed).
- [x] `/readyz` returns 503 from the first moment of shutdown. `/healthz` stays 200 until exit.
- [x] No goroutine leaks reported by `goleak` in the shutdown test. A second SIGTERM forces immediate exit.
- [x] Viewers: live stream clients reconnect after restart and receive a snapshot. Game stream clients resume with no gaps (covered by the E5.4 resume tests plus this restart scenario).

## Test plan

- Integration test (`storetest.New(t)`, temp-file DB): start server in-process, run games in live mode at a high speed multiplier, trigger shutdown via context cancel, assert DB state, restart, assert recovery and determinism.
- Manual: `docker compose kill -s SIGTERM server` during exhibition games, then `docker compose up server`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
