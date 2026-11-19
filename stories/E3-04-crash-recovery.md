# E3.4 — Crash recovery via deterministic fast-forward

| Field | Value |
|---|---|
| **Epic** | E3 — Game Runner |
| **Milestone** | M2 |
| **Points** | 5 |
| **Depends on** | E3.2, E3.3, E6.1, E6.2, E2.9, E3.1 |
| **Blocks** | E11.4, E14.2, E8.5, E14.4 |
| **Plan refs** | §1 (non-functional: deterministic), §6.6, §9.1, §10.3, §10.4, §11.5, §12.1, D3, D5, D10 |
| **Area** | backend |
| **Status** | Done |

## User story

As an operator, I want games that were in progress when the server died to resume automatically at the exact event where they stopped, with identical events, so that a crash or deploy never loses or alters a game.

## Context

**Revised 2026-11-10 (implemented):** differences from the text below.
- **The recoverer is `games.Recoverer`** (`internal/games/recover.go`) over the real store, manager and setup builder, not `runner.Recoverer` with a `RecoveryStore` interface. Recovery needs the setup snapshot decoding (`Builder.FromSnapshot`) and the store, which live in `internal/games`.
  - `RecoverAll(ctx, mode, pace)` and `Recover(ctx, id, mode, pace)` return `RecoveryReport{GameID, LastSeq, ResumedAt, Mode, Outcome, Reason}`.
  - Outcomes are `resumed`, `finalized`, `restarted` (nothing stored) and `failed`.
- **How the runner resumes:** a new `runner.Options.Resume{Through, Verify, Restore}`. Rather than a separate verifying sink, the runner plays the game from seq 1 with its own engine, narrator and RNG streams. Each event up to `Through` is narrated, verified, and not stored, published or paced. After `Through` it carries on in its mode, so the instances are the same through the hand-off by construction.
  - A resumed runner doesn't call `MarkInProgress`, since the game already is.
  - `ErrDeterminism` wraps a failed check; the manager records it as the failure reason `determinism_mismatch at seq N: <what differed>`.
- **Verification:** the factory (`games.NewFactory`) loads the stored rows through `fromSeq` and checks type, payload and state byte for byte against `store.EnvelopeToRow` of the regenerated event. A narration difference only logs a warning. No payload hashes: a game's rows are small enough to hold.
- **Hub priming:** `Hub.Restore(gameID, lineups, recent)`, called at the hand-off in live mode with the last 50 envelopes. It also takes the stored lineups, for the Live tile's names. It fills the ring and the Live tile and sends nothing: viewers reconnect after a restart anyway.
- **Failures:**
  - engine version mismatch: marked `failed` with `engine_version_mismatch: stored X, running Y`, synchronously, before anything starts;
  - no stored setup: `no_setup_snapshot`;
  - a determinism mismatch is found while the runner replays, so `Recover` reports `resumed` and the game then fails. It's logged at error level, and nothing is written after the diverged event.
- **Already-ended games** replay in fast mode (no pacing) and finalize, writing no new events. **Nothing stored** (`lastSeq = 0`): the game is set back to `scheduled` and started normally (`restarted`).
- **At capacity:** a game the manager can't take is reported with the manager's error and left `in_progress` for the next `RecoverAll`.
- **Startup:** `cmd/server` calls `RecoverAll(ctx, live, pace)` before serving. The pace is 1.0, or `DEMO_PACE` in demo mode.
  - The demo now adopts the exhibitions it recovered (`Demo.Adopt`) instead of aborting leftovers, so a restart carries the demo's games on. `Demo.AbortLeftovers` was removed.
  - **The original pace isn't stored,** so a recovered game runs at that pace, not necessarily the one it started at. E11.4 decides per game.
- **Admin `run`** on an `in_progress` game the manager isn't running recovers it (`Service.Recoverer`). 409 `not_running` only happens without one.
- **Checked against a real crash:** a live game was killed with `kill -9` at seq 80, recovered at startup, and the stored log stayed contiguous from 1 with no repeats.

**Revised 2026-11-06:** games that cannot be recovered (`determinism_mismatch`, `engine_version_mismatch`) are marked `failed` via `Lifecycle.MarkFailed` (E3.1), not `suspended`. Suspension no longer exists (no rain, README working assumption 11).

§10.4: "Because games are deterministic: on startup, the scheduler finds games with status `in_progress`, reads the last persisted `seq`, re-creates the engine from the stored setup and runs it in fast mode up to `seq` (verifying event types match — a mismatch flags a determinism bug), then continues live. Viewers' `EventSource` connections reconnect automatically and receive a fresh snapshot (Live stream) or resume from `Last-Event-ID` (game stream)."

What makes this possible:
- **D10:** each `games` row stores `seed`, `engine_version`, `schema_version`, `hooks` and `setup_snapshot` (full rosters/attributes/park used) (§12.1, E6.1).
- **D5 / §6.6:** every random roll comes from a named stream derived from the seed (`rng.New(seed).Stream(name)`, E2.1). The narrator uses its own `narration` stream, so re-narrating from event 1 reproduces the same text and anti-repetition history.
- **E6.2:** events are flushed every 20 events / 5 s / inning end, so up to ~20 events may be lost in a crash. "Anything not flushed before a crash is simply re-generated deterministically. Duplicates are possible if a flush succeeded but the process died before acknowledging, so the writer must tolerate PK conflicts." E6.2 exposes `GetLastSeq`.
- **E6.4:** if `FinishGame` fails after retries, the game stays `in_progress` "for recovery". Recovery must handle a game whose `game_end` is already stored.

Callers: the scheduler's startup recovery (E11.4: "before the first tick, list `in_progress` games and hand each to E3.4 recovery … live if the game is still within its slot, otherwise fast … log determinism mismatches at error level and mark the game `failed`"); graceful shutdown (E14.2) relies on this to resume games it left `in_progress`. In M2 without a scheduler, `cmd/server` calls `RecoverAll` at startup.

Viewers: after a restart the hub ring buffer is empty. E5.4 serves DB events after `Last-Event-ID` and subscribes once the topic appears. Clients dedupe by `seq`, so re-published seqs are harmless.

## Scope

- [x] `runner.Recoverer` with `RecoverAll(ctx) []RecoveryReport` and `Recover(ctx, gameID, mode, pace) (RecoveryReport, error)`.
- [x] Load: game row (status, seed, engine_version, schema_version, hooks, setup_snapshot) and `lastSeq = GetLastSeq(gameID)`, plus the stored `(seq, type)` list (and payload hashes) up to `lastSeq`.
- [x] **Engine version guard:** if `engine_version` differs from the running binary's version, do not replay (results would differ). Mark the game `failed` via `Lifecycle.MarkFailed` with reason `engine_version_mismatch` and report it.
- [x] **Fast-forward:** create the engine from the stored setup and the narrator from `narration`; run with no pacing, `NopPublisher`, and a **verifying sink** that, for every regenerated event with `seq ≤ lastSeq`, checks `type` (required, §10.4) and payload bytes (stricter, recommended) against the stored row and does not write it. Narration text differences only log a warning (templates may have changed between deploys).
- [x] On mismatch: stop, log at error level with `game_id`, `seq`, expected vs actual type, mark the game `failed` via `Lifecycle.MarkFailed` (reason `determinism_mismatch`), and return an error. Do not continue with a diverged stream.
- [x] **Hand-off:** after `seq == lastSeq`, switch the same runner (same engine, narrator and RNG instances) to the requested mode: the real sink starts appending from `lastSeq + 1` and, in live mode, the hub publisher and pacing are re-enabled. Use `Manager.StartResume` (E3.2) so the game counts against the concurrency limit.
- [x] **Prime the hub** (optional interface): if the publisher implements `Restorer{ Restore(gameID string, recent []events.Envelope) }`, pass the last 50 regenerated envelopes so snapshots and resume work immediately (§11.3 game snapshot = current state + last 50 events). Otherwise publish nothing for seqs ≤ lastSeq.
- [x] Already-ended games: if the stored log ends with `game_end`, skip the live phase and only run `Lifecycle.Finalize` (idempotent; `ErrAlreadyFinal` counts as success).
- [x] `lastSeq = 0` (crash before the first flush): start from scratch in the requested mode.
- [x] `RecoveryReport{GameID, LastSeq, ResumedAt, Mode, Outcome: resumed|finalized|failed, Reason}` logged per game.

## Out of scope

- Choosing live vs fast based on the slot (scheduler policy): [E11.4](E11-04-scheduler-service.md). This story takes `mode` and `pace` as parameters (default live, 1.0).
- Retrying `failed` games: no automatic retry. An admin sees them (E11.7) and decides.
- Hub/endpoint behaviour on reconnect: [E5.4](E5-04-game-stream-endpoint.md), [E5.3](E5-03-live-stream-endpoint.md).
- Stopping the process cleanly: [E14.2](E14-02-graceful-shutdown.md).

## Technical notes

- **Packages / files:** `internal/runner/recover.go`, `internal/runner/verifysink.go`, `internal/store` queries `ListInProgressGames`, `GetGameForRecovery`, `ListEventKeys(gameID, uptoSeq)` (`queries/recovery.sql`).
- **Interfaces / types:**
  ```go
  type RecoveryStore interface {
      ListInProgressGames(ctx context.Context) ([]string, error)
      LoadGame(ctx context.Context, id string) (StoredGame, error)   // seed, engine_version, hooks, setup_snapshot
      GetLastSeq(ctx context.Context, id string) (int64, error)
      EventKeys(ctx context.Context, id string, upto int64) ([]EventKey, error) // {Seq, Type, PayloadHash}
  }
  type Restorer interface { Restore(gameID string, recent []events.Envelope) }
  func NewRecoverer(st RecoveryStore, m *Manager, lc Lifecycle, log *slog.Logger) *Recoverer
  ```
- **Setup decoding:** `setup_snapshot` (JSON in a `TEXT` column) decodes into `engine.Setup` (roster snapshot, park, rules). Hooks are rebuilt from `games.hooks` (IDs + versions, §8.6; E8.5 provides the resolver once it lands; in M2 the list is empty).
- **Gotchas:**
  - The runner must get the **same** narrator and RNG instances through the hand-off. Creating fresh ones at `lastSeq + 1` would restart the streams and break determinism.
  - Payload comparison must use the stored bytes vs the canonical encoding (E2.5 guarantees stable bytes). SQLite `TEXT` keeps the bytes exactly as written (unlike Postgres `jsonb`, which re-formats), so a byte comparison is safe. Hash with SHA-256 to avoid loading all payloads into memory.
  - Duplicate-flush tolerance lives in the writer (E6.2), but the hand-off starting at `lastSeq + 1` should make duplicates impossible in normal operation.
  - Fast-forward of a full game takes well under a second (headless speed, E3.3), so recovering 15 games at startup is not a concern. Run recoveries concurrently through the manager.

## Acceptance criteria

- [x] **Plan AC:** kill the server mid-game (integration test: cancel the runner without flushing, simulating a crash after a flush at seq N), restart, and the game continues at seq N+1. The full stored event stream equals an uninterrupted reference run of the same seed (types, payloads, state, narration) with no gaps and no duplicates.
- [x] A stored log tampered at seq k (type changed) makes recovery stop at k, mark the game `failed` with `determinism_mismatch`, and log an error; no events after k are written.
- [x] A game whose `engine_version` differs is not replayed and is marked `failed` with `engine_version_mismatch`.
- [x] A game whose stored log already ends in `game_end` is finalized without new events.
- [x] A game with no stored events restarts from seq 1.
- [x] During fast-forward, zero events are published and zero are appended for `seq ≤ lastSeq`.
- [x] After a live recovery, with a `Restorer` hub, a new game-stream subscriber's snapshot contains the last 50 events.
- [x] Recovered games count against `MAX_CONCURRENT_GAMES`.

## Test plan

- Unit tests with a fake `RecoveryStore` (scripted keys) and the real headless engine: happy path, mismatch, version mismatch, already ended, empty.
- Integration test with `storetest.New(t)` (temp-file DB, plain `go test`): run a fast game to seq ~200, simulate a crash, recover, compare with the reference run.
- Run in CI with the determinism suite (E2.9).

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
