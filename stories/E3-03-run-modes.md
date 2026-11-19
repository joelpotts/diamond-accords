# E3.3 — Modes: live / fast / headless

| Field | Value |
|---|---|
| **Epic** | E3 — Game Runner |
| **Milestone** | M2 |
| **Points** | 2 |
| **Depends on** | E3.1, E6.2 |
| **Blocks** | E3.4, E3.5, E11.4, E11.7, E13.1 |
| **Plan refs** | §10.2, §10.3, §13.3, §16 (cmd/simcli), D1 |
| **Area** | backend |
| **Status** | Done |

## User story

As an operator, I want to run a game live (paced, broadcast, persisted), fast (unpaced, persisted, not broadcast) or headless (unpaced, nothing persisted), so that the same runner serves the season, backfills and catch-up, and testing/calibration.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/runner/mode.go` and `nop.go`:
- **`Mode` is a string type**, not an `int`: `ModeLive = "live"`, `ModeFast = "fast"`, `ModeHeadless = "headless"` (E3.2 had already introduced `Mode string` with `ModeLive`). JSON and logs need no custom marshalling; `UnmarshalText` validates through `ParseMode`, whose error names the valid values.
- **Mode is a runner option, not a separate constructor:** `runner.Options.Mode` (empty means live). `runner.New` validates it, forces `Pace = 0` for fast and headless (a pace passed for them is ignored, not rejected), and applies `Deps.ForMode(mode)`. There is no `NewForMode`; the manager's `Factory` passes the mode into `Options`.
- **`ForMode`** replaces unused ports: fast swaps in `NopPublisher`; headless swaps in `NopPublisher`, `NopLifecycle`, and `NopSink` unless the sink is a `*CollectSink`. Headless therefore needs no real ports at all.
- **`Status.Mode` lives on `runner.Status`**, so the manager's `List`/`Get` return `runner.Status` directly (E3.2's `GameStatus` wrapper was removed).
- **`RunHeadless(ctx, setup, lib narration.LibrarySource, nopts narration.Options)`** takes the template library and narration options (the story's signature had no way to narrate). `nopts.Logger`, if set, is also the runner's logger.
- **Headless logs quietly:** the per-game "game started"/"game finished" lines are at debug level in headless mode (calibration runs thousands of games).
- **Narration defaults fix:** narration options that set only a `Logger` still get `narration.DefaultOptions()`; previously any non-zero options struct (even just a logger) disabled anti-repetition and colour.
- **simcli was not switched to `RunHeadless`** (optional in the story): it streams events as they happen and reports the last event on an engine error, which `RunHeadless` (returns at the end) doesn't support.
- Measured: a full headless game takes ~2.9 ms (target < 200 ms).

§10.3:

| Mode | Paced | Broadcast (hub) | Persisted (DB) | Used by |
|---|---|---|---|---|
| **Live** | yes | yes | yes | season games (default), exhibitions |
| **Fast** | no | no | yes | backfills, catch-up after downtime (§13.3 "run remaining games in fast mode"), calibration with persistence, recovery fast-forward (E3.4) |
| **Headless** | no | no | no | `simcli` (E2.8) and calibration (E13.1) |

Pacing (§10.2): "Global speed multiplier per season (e.g. `1.0` live, `0` fast mode for backfills/tests)". With the E3.1 convention `wait = displayMs × pace`, fast and headless force `pace = 0`. Live uses the given pace (default 1.0).

The runner (E3.1) depends on `EventSink`, `Publisher` and `Lifecycle` interfaces. Modes are **wiring presets**: they decide which real implementation or no-op is plugged into each port. The loop itself does not branch on mode except for pacing.

Even in fast mode, narration still runs. The stored event log is the broadcast text (§9.1), and replays of fast-mode games must show narration too.

## Scope

- [x] `type Mode int` with `Live`, `Fast`, `Headless`; `ParseMode(string)` accepting `live|fast|headless` (used by the admin endpoint `?mode=live|fast`, §14); `String()` and JSON marshalling.
- [x] `Deps.ForMode(mode)` / `runner.NewForMode(setup, mode, pace, base Deps)`:
  - Live: real sink, real publisher, real lifecycle, `pace` as given (reject `pace < 0`).
  - Fast: real sink, `NopPublisher`, real lifecycle, `pace = 0`.
  - Headless: `NopSink` (or an in-memory `CollectSink` when the caller wants the events), `NopPublisher`, `NopLifecycle`, `pace = 0`.
- [x] `SetSpeed` on a fast/headless runner returns `ErrNotPaced` (it cannot be switched to live mid-game in v1).
- [x] `Status.Mode` reported by the manager (E3.2).
- [x] Headless convenience: `runner.RunHeadless(ctx, setup) (GameResult, []events.Envelope, error)`. `simcli` may use it to print narrated play-by-play with the same code path as the server.
- [x] Fast mode still triggers `Lifecycle.MarkInProgress` and `Finalize`, so box scores and standings are written (E6.4).

## Out of scope

- Switching a running game between modes (for example live → fast when a slot overruns): not in v1. The scheduler chooses the mode at start (E11.4).
- Recovery's internal fast-forward (no persistence of already stored seqs): [E3.4](E3-04-crash-recovery.md) uses its own sink filter.

## Technical notes

- **Packages / files:** `internal/runner/mode.go`, `internal/runner/nop.go`, `internal/runner/mode_test.go`.
- **Interfaces / types:**
  ```go
  type Mode int
  const ( Live Mode = iota; Fast; Headless )
  func ParseMode(s string) (Mode, error)
  type NopSink struct{}; type NopPublisher struct{}; type NopLifecycle struct{}
  type CollectSink struct { Events []events.Envelope }
  ```
- **Config:** none new. The default live pace comes from the season config (`paceMultiplier`, E11.1) or the request.
- **Gotchas:**
  - Fast mode on a large backfill is CPU-bound. The DB writer (E6.2, ≥ 5k events/sec) is the limit, not the engine. Do not add artificial yields.
  - Headless must not touch the DB at all. Its tests open no store, not even a temp-file one.

## Acceptance criteria

- [x] Live: a fake publisher receives every envelope; fake sink receives every envelope; waits occur.
- [x] Fast: the fake publisher receives **zero** envelopes; the sink receives every envelope; the fake clock never advances; `Finalize` is called once.
- [x] Headless: no sink, publisher or lifecycle calls on the real-port fakes; `RunHeadless` returns all envelopes with narration.
- [x] The same seed produces an identical envelope sequence (including narration) in all three modes, except `displayMs`, which is identical too (unscaled).
- [x] `ParseMode("live"|"fast"|"headless")` works and anything else returns an error naming the valid values.
- [x] A full real-engine game in headless mode completes in < 200 ms on a dev laptop (supports thousands of games per minute, D1).

## Test plan

- Table-driven test over the three modes with recording fakes.
- Cross-mode determinism test comparing envelope slices.
- Benchmark `BenchmarkHeadlessGame`.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
