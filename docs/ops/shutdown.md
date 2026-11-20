# Graceful shutdown (E14.2)

The server stops cleanly on `SIGTERM` or `SIGINT` (Ctrl-C): nothing already played is lost, every game that was running stays `in_progress`, and the next start carries each one on from where it stopped.

## The sequence

Producers stop before consumers, all inside one deadline, `SHUTDOWN_TIMEOUT` (default 25 s):

1. **`/readyz` answers 503** (check `draining`) from the first moment, so a proxy or orchestrator stops sending new traffic. `/healthz` stays 200 until the process exits: it says the process is alive.
2. **The scheduler and the demo stop.** Nothing new starts, and there is no catch-up.
3. **Every game stops** at its next event boundary (a paced wait ends at once) and flushes its event writer. The game's row is not touched: it stays `in_progress`, which is what recovery looks for. Each logs `game stopped` with its last `seq`.
4. **The hub closes**, which ends every SSE stream.
5. **The HTTP server drains** its other requests. The streams are already closed: `http.Server.Shutdown` never waits out an SSE handler by itself, which is why the order matters.
6. **The database closes**, checkpointing the WAL into the main file.

It ends with one line, `shutdown complete`, with `games_stopped`, `duration` and `clean`. The exit code is 0, or 1 if a step failed.

A step that fails or runs out of time is logged as `shutdown step failed` (with the step: `scheduler`, `games`, `http` or `store`), and the sequence goes on. That is safe: a game that couldn't flush loses only the events it hadn't stored, and recovery replays the game from its seed and stored setup to the last stored event, deterministically, then carries on. A **second signal** while this runs exits at once with code 1.

## What viewers see

Their streams end. `EventSource` reconnects after its `retry` delay (3 s). Until the server is back they get connection errors. After it is back, a Live Board client gets a fresh snapshot, and a game page resumes from its `Last-Event-ID` with no gap.

## What the next start does

`cmd/server` finds the games left `in_progress` and resumes each: season games through the scheduler (live within their slot, fast after it), the rest as live exhibitions. Each continues at `seq + 1`, and the finished log is the one an uninterrupted game would have produced. See `internal/games/recover.go`.

## Deploying

A deploy is stop, then start. With one SQLite file and one writer, two servers must never run against the same database, so there is no rolling deploy.

- **Docker Compose:** `stop_grace_period: 30s`, longer than `SHUTDOWN_TIMEOUT`, so Docker waits for the sequence instead of sending `SIGKILL`.
- **Kubernetes:** `terminationGracePeriodSeconds: 30`.
- **Fly.io:** `kill_timeout = 30` in `fly.toml`, with `kill_signal = "SIGTERM"` (the default).
- **systemd:** `TimeoutStopSec=30`.
- Whatever the platform, keep its grace period above `SHUTDOWN_TIMEOUT`. A normal shutdown takes tens of milliseconds; the timeout is only for a game or a request that is stuck.

Try it: start a server with `DEMO_GAMES=3` and send it `SIGTERM` (`docker compose -f deploy/docker-compose.yml kill -s SIGTERM server` for the stack), then start it again and watch `recovered games left in progress`.

## Tested

`cmd/server/shutdown_test.go` runs the whole scenario in-process: 5 live games, 50 stream viewers, the sequence in under 5 s, every stream ended, no goroutines left behind, every game `in_progress` with a contiguous stored log that is a prefix of an uninterrupted run of the same seed, then recovery to the full log, event for event.
