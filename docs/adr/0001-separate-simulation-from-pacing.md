# 0001. Separate simulation from pacing

- **Status:** Accepted
- **Date:** recorded 2026-11-10 (decided in the plan)
- **Plan refs:** §2 (D1), §6.1, §10.1–10.3, §17

## Context

Games are watched live, one event every second or so. They're also played thousands at a time for calibration (§17), replayed after a crash (§10.4) and run in tests. If the simulation itself waited between events, every one of those would be slow, and the engine would need a clock, which makes it harder to test and to keep deterministic.

## Decision

The engine (`internal/engine`) produces a game's events as fast as the CPU allows, with no notion of time. A separate **runner** (`internal/runner`) takes those events and releases them at the display pace: each event's `display_ms` (from `RUNNER_PACING_*`) times the game's pace. The runner has a **fast** mode that skips the waits (§10.3).

## Consequences

- The engine must not import clocks, sleeps, timers, I/O, network or the server packages. `.golangci.yml` enforces it (depguard bans the packages; forbidigo bans `time.Now`, `time.Sleep` and the rest in `internal/engine`), and `internal/engine/purity_test.go` checks the imports.
- Calibration (`make calibrate`, `simcli`) plays whole seasons in seconds. Tests need no fake clock for the engine.
- Pacing is a presentation knob: `DEMO_PACE`, `RUNNER_PACING_*` and the per-game pace change nothing about the outcome.
- The runner owns everything time-related: persisting events before publishing them, the hub, recovery (E3.4). Its tests use an injected clock.
- A game is "being played" for 15 minutes while its events were computed in milliseconds. Nothing may assume the engine runs at viewing speed.

## Alternatives considered

- **A ticking simulation** (the engine advances one step per timer tick): simpler to explain, but ties outcomes to wall time, makes calibration impossibly slow and tests flaky.
- **Precompute the whole game, then stream it:** the runner effectively does this per step; generating lazily keeps hooks (§8) able to react to live state later.
