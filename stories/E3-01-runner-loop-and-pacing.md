# E3.1 — Runner loop & pacing

| Field | Value |
|---|---|
| **Epic** | E3 — Game Runner |
| **Milestone** | M2 |
| **Points** | 5 |
| **Depends on** | E2.1, E2.5, E4.3, E4.4, E0.4 |
| **Blocks** | E3.2, E3.3, E3.4, E8.3, E11.4, E8.5 |
| **Plan refs** | §4.2, §4.3, §6.1, §7.1, §9.1, §10.1, §10.2, §10.5, §13.1, D1, D3, D4 |
| **Area** | backend |
| **Status** | Done |

## User story

As an operator, I want a runner that drives one game from the engine at about one event per second, narrates each event, and hands it to persistence and the live hub, so that viewers watch a paced game while the engine itself stays fast and pure.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/runner`:
- **Narrator interface** takes `prev events.StateSnapshot` (there is no `events.State`). `GameResult.Final` is a `StateSnapshot` too.
- **Deps:** the runner builds its narrator from `Deps.Narration` (a `narration.LibrarySource`) on the game's `narration` RNG stream; `Deps.NewNarrator` and `Deps.NewEngine` override that for tests. Fakes live in `internal/runner/runnertest` (`FakeClock`, `Recorder`, `Script`, `FixedNarrator`).
- **Sink failures:** a failed `Append` is retried after 200 ms and 400 ms; after 3 failures the game fails with `ErrSink`, and the unstored event is never published. A failed flush at `inning_end` is only logged (E6.2's writer keeps the events and retries); a failed final flush fails the game.
- **Pacing interpretation:** the importance ≥ 2 bonus applies to `ball_in_play` (1500 + 1000) and to big play results (`hit`, `out`, `error`, `sacrifice`: 1000 + 1000). `catch` counts as minor. Custom events use a payload `DisplayMsHint() int` method when > 0.
- **`Lifecycle` gained `MarkAborted(ctx, gameID) error`** (added with E3.2): the manager calls it when `Run` returns `ErrAborted`; `MarkFailed` stays for broken games.
- **Extras:** a `failed` runner state; `SetSpeed` returns an error for a negative pace; `Run` errors if seqs aren't contiguous; `Run` may only be called once. Config is `config.RunnerPacing` (`RUNNER_PACING_*`), converted with `runner.PacingFromConfig`.

**Revised 2026-11-06:** games are never suspended or postponed (no rain, README working assumption 11), so `GameResult.Status` is always `final`. A game that breaks (engine error, panic, replay mismatch) is marked `failed` through the new `Lifecycle.MarkFailed` and needs a human; `failed` is not a `GameResult` status.

D1: **separate simulation from pacing.** The engine produces events as fast as the CPU allows; the Runner releases them at ~1/sec. The runner (`internal/runner`) "drives one game: pulls events from engine, narrates, assigns display delays, persists, publishes. Handles pause/resume/recovery and fast mode" (§4.2).

Engine API (§6.1):

```go
func New(setup Setup) (*Game, error)
func (g *Game) Next() ([]Event, error)  // one "beat" (usually one pitch and its consequences); ErrGameOver when finished
func (g *Game) State() GameState
```

"`Next()` producing a small batch keeps the runner simple: it narrates and paces each event in the batch individually."

Loop (§10.1, §4.3):

```
loop until game over
  events := engine.Next()
  for each event:
    narrate(event, state)          -> envelope.narration, envelope.tags  (E4.3 narrator)
    displayMs(event)               -> envelope.displayMs                  (table below)
    sink.Append(envelope)          -> buffered insert (E6.2 implements)
    publisher.Publish(envelope)    -> hub (E5.1 implements), never blocks
    wait(displayMs × pace)         -> time.Timer, responsive to ctx and control
on game end: flush, finalize (final state, box score, standings: E6.4), notify GameFinished
```

**Pacing table (§10.2)**, from config:

| Event | Default |
|---|---|
| pitch (ball/strike/foul) | 1000 ms |
| ball in play → result | 1500 ms + 1000 ms for importance ≥ 2 |
| home run, game end | 3000 ms |
| inning end | 2500 ms |
| delay (custom) | as specified by hook |

"The runner uses a `time.Timer` (not `time.Sleep`) so it stays responsive to context cancellation and control messages. Global speed multiplier per season (e.g. `1.0` live, `0` fast mode for backfills/tests)." Control surface (§10.1): `Pause`, `Resume`, `SetSpeed(multiplier)`, `Abort`.

**Pace semantics (decision for this story):** the multiplier is a **wait multiplier**, matching the season `paceMultiplier` (E11.1: "1.0; 0 = unpaced"): `wait = displayMs × pace`. `1.0` = live, `0.5` = twice as fast, `0` = no waiting. `envelope.displayMs` always stores the unscaled value, so replays (E7.8) can re-pace.

**Narration (D4, §9.1)** is done here, outside the engine, with the narrator from E4.3. Its RNG is the game's `narration` stream (`rng.New(setup.Seed).Stream("narration")`, E2.1), so narration never shifts engine rolls and re-running a game reproduces the same text.

**Dependencies are interfaces.** Persistence (E6.2/E6.4) and the hub (E5.1) are built in parallel and the plan's dependency graph has E3 before E6. The runner therefore depends only on small interfaces defined in `internal/runner`, and this story is built and tested entirely with fakes. Real implementations are wired in `cmd/server` by [E3.5](E3-05-exhibition-game-endpoint.md).

## Scope

- [x] `internal/runner` package with `Runner`, `Deps`, `Options`, and the interfaces below.
- [x] Main loop: create the engine with the setup, create the narrator, then iterate `Next()` and process each event in order (narrate → displayMs → `Sink.Append` → `Publisher.Publish` → wait).
- [x] Pacing config with the table above plus defaults for unlisted types (`defaultMs`, `minorMs` for bookkeeping events such as `runner_advance`, `fielded`, `throw`, `plate_appearance_start`). Custom events use the engine's `DisplayMsHint` if > 0 (E8.3), else `customDefaultMs`.
- [x] Waiting with a single reusable `time.Timer` via an injectable `Clock`, in a `select` on: timer, `ctx.Done()`, control channel.
- [x] Control methods (goroutine-safe, via a channel to the loop goroutine): `Pause()`, `Resume()`, `SetSpeed(pace float64)`, `Abort()`. Pause takes effect at the next wait: the timer is stopped and the remaining duration is kept; Resume continues with the remaining time. `SetSpeed` during a wait rescales the remaining time.
- [x] Flush triggers: call `Sink.Flush` at `inning_end`, at game end, on Pause and on Abort. Size/time thresholds (every 20 events or 5 s, §10.1) are the sink's job (E6.2).
- [x] Game end: on `ErrGameOver`, flush, call `Lifecycle.Finalize(ctx, result)` (E6.4 implements), then `OnFinished(result)`.
- [x] Abort and context cancel: stop processing, flush what was appended, return `ErrAborted` / `ctx.Err()`; never call `Finalize`.
- [x] Engine error (not `ErrGameOver`) or a panic in the loop: recover, log with `game_id` and `seq`, flush, return an error. The manager (E3.2) marks the game `failed` via `Lifecycle.MarkFailed`.
- [x] `Status()` snapshot: game ID, state (`running`/`paused`/`finished`/`aborted`), last seq, pace, started at.
- [x] slog logging with `game_id` and `seq` attributes (§18).

## Out of scope

- Many runners, concurrency limit, lookup by ID: [E3.2](E3-02-runner-manager-concurrency.md).
- Live/fast/headless presets: [E3.3](E3-03-run-modes.md).
- Recovery fast-forward: [E3.4](E3-04-crash-recovery.md).
- Batched event writer, end-of-game transaction, hub: [E6.2](E6-02-copy-event-writer.md), [E6.4](E6-04-end-of-game-transaction.md), [E5.1](E5-01-hub-core.md).
- Hook-driven delay caps per game: [E8.3](E8-03-custom-event-injection-interruptions.md) adds them to this pacing code.

## Technical notes

- **Packages / files:** `internal/runner/runner.go`, `internal/runner/pacing.go`, `internal/runner/clock.go`, `internal/runner/ports.go`, `internal/runner/runner_test.go`.
- **Interfaces / types:**
  ```go
  type EventSink interface {          // E6.2 buffered batched-insert writer implements
      Append(ctx context.Context, env events.Envelope) error
      Flush(ctx context.Context) error
  }
  type Publisher interface {          // E5.1 realtime.Hub implements; must not block
      Publish(env events.Envelope)
  }
  type Lifecycle interface {          // E6.4 end-of-game transaction implements
      MarkInProgress(ctx context.Context, gameID string, startedAt time.Time) error
      Finalize(ctx context.Context, res GameResult) error
      MarkFailed(ctx context.Context, gameID string, reason string) error // engine error, panic, replay mismatch: needs a human
  }
  type Narrator interface {           // E4.3 narration.Narrator satisfies
      Narrate(env events.Envelope, prev events.State) narration.Result // Text, Tags
  }
  type Clock interface { Now() time.Time; NewTimer(d time.Duration) Timer }
  type Timer interface { C() <-chan time.Time; Stop() bool; Reset(d time.Duration) bool }

  type GameResult struct {
      GameID string; Status string /* final */; Reason string
      Final events.State; AwayScore, HomeScore, Innings int; LastSeq int64
      Events []events.Envelope // full log for stats (E6.3) when the caller asks for it
  }
  type Options struct { Pace float64; Pacing PacingConfig; KeepEvents bool }
  func New(setup engine.Setup, deps Deps, opts Options) (*Runner, error)
  func (r *Runner) Run(ctx context.Context) (GameResult, error)
  ```
- **Config (env/YAML via E0.4):** `RUNNER_PACING_PITCH_MS=1000`, `..._BIP_MS=1500`, `..._BIP_IMPORTANT_BONUS_MS=1000`, `..._HOME_RUN_MS=3000`, `..._GAME_END_MS=3000`, `..._INNING_END_MS=2500`, `..._DEFAULT_MS=1000`, `..._MINOR_MS=500`, `..._CUSTOM_DEFAULT_MS=2000`.
- **Gotchas:**
  - The narrator needs the state **before** the event (for count/situation tags) and the envelope carries the state **after** it (§7.1). Keep the previous envelope's state.
  - Never call `time.Sleep`. Never hold a lock while waiting.
  - `Publish` is fire-and-forget. A Sink error is logged and retried by the sink; decide and document whether a persistent sink error aborts the game (recommended: abort after N consecutive failures, so the event log never silently loses events).
  - Engine purity: the runner may use clocks and I/O, the engine may not. The runner imports `engine`, never the other way.

## Acceptance criteria

- [x] **1 event/sec at 1×:** with a fake clock, 100 `pitch` events at pace 1.0 advance the fake clock by exactly 100 s; with pace 0.5, 50 s; with pace 0, no timer is created.
- [x] Each event type gets the `displayMs` from the table (table-driven test, including `ball_in_play` importance 1 = 1500 and importance 2 = 2500).
- [x] **Cancellation within 100 ms:** with the real clock, cancelling the context during a 3000 ms wait makes `Run` return within 100 ms (test asserts elapsed < 100 ms).
- [x] Pause during a wait holds further events (none appended or published for 10 s of fake time); Resume releases them with the remaining wait; `SetSpeed` while paused takes effect on resume.
- [x] Abort returns `ErrAborted`, flushes the sink once, and does not call `Finalize`.
- [x] For every event the order of calls is Append then Publish; envelopes carry `narration`, `tags` and `displayMs`; seqs are strictly increasing with no gaps.
- [x] Two runs of the same setup with fakes produce identical envelope sequences, including narration text.
- [x] A panicking fake narrator does not crash the process: `Run` returns an error and the sink was flushed.
- [x] `go test -race ./internal/runner/...` passes.

## Test plan

- Unit tests with fake `Clock`, `EventSink`, `Publisher`, `Lifecycle` and a scripted fake engine (a slice of event batches) for pacing, control and ordering.
- One real-clock test for the 100 ms cancellation AC.
- An integration test using the real engine (E2) and narrator (E4) with fake sinks, running a full game at pace 0.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
