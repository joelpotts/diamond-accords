# E6.2 — Buffered batched-insert event writer

| Field | Value |
|---|---|
| **Epic** | E6 — Persistence |
| **Milestone** | M2 |
| **Points** | 3 |
| **Depends on** | E6.1, E2.5 |
| **Blocks** | E3.3, E3.4, E6.4, E14.1, E14.2, E3.5 |
| **Plan refs** | §3 (DB driver), §4.3, §10.1, §10.3, §12.1, §12.2, §18 |
| **Area** | backend |
| **Status** | Done |

## User story

As a game runner, I want to append events to a buffer that is flushed to SQLite in bulk with batched multi-row `INSERT`s, so that persisting the full game log is cheap and never slows the live game.

## Context

**Revised 2026-11-09 (implemented):** differences from the text below, as built in `internal/store/eventwriter.go`:
- **`NewEventWriter` returns `*EventWriter`** (no interface), and **`Append(ctx, env)` takes a context** so the writer satisfies `runner.EventSink` directly (checked at compile time).
- **`Append` never returns a flush error.** It buffers first; a failed size- or time-triggered flush is logged and retried with backoff (1 s doubling to 30 s). Returning it would make the runner re-append the event. Only `ErrBackpressure` (event not buffered) and encoding errors are returned. With a full buffer, `Append` first tries a flush (once the backoff has passed).
- **Clock:** `WriterOptions.Now func() time.Time`.
- **Prepared statement:** the 500-row insert is prepared once per `Store` (outside any transaction: the writer's single connection is held by it); partial chunks use cached SQL text.
- **`FlushTx` clears the buffer on success.** If the caller's transaction rolls back, those events are gone: E6.4 must then fail or recover the game.
- Measured: ~21,000 events/sec at ~1.1 KB per envelope (darwin/arm64).

The runner loop (§10.1): `engine.Next()` -> narrate -> assign `displayMs` -> append to buffer -> publish to hub -> wait. The buffer is flushed to the DB **every 20 events or 5 seconds, and at inning end**, as batched multi-row `INSERT`s in one transaction on the store's writer connection. In fast mode (§10.3), events come as fast as the CPU allows, so the writer must sustain **≥ 5k events/sec** (§19.2 AC). In live mode (~1 event/sec), it mostly flushes on the 5 s timer.

Target table ([E6.1](E6-01-games-and-events-schema.md)):

```sql
game_events(game_id TEXT, seq INTEGER, type TEXT, source TEXT, category TEXT, importance INTEGER,
            inning INTEGER, half TEXT, pitch_of_pa INTEGER,
            payload TEXT /*json*/, state TEXT /*json*/, narration TEXT, display_ms INTEGER,
            tags TEXT /*json array*/, created_at TEXT /*RFC3339, DB default*/,
            PRIMARY KEY (game_id, seq)) STRICT
```

Crash recovery ([E3.4](E3-04-crash-recovery.md)) reads `GetLastSeq` and fast-forwards. So anything not flushed before a crash is simply re-generated deterministically. Duplicates are possible if a flush succeeded but the process died before acknowledging, so the writer must tolerate PK conflicts.

**Revised 2026-11-06:** storage moved from PostgreSQL to SQLite (README working assumption 10). This replaces Postgres `COPY`/`CopyFrom` with batched multi-row `INSERT ... ON CONFLICT (game_id, seq) DO NOTHING` statements inside one transaction on the single writer connection. That makes the duplicate-tolerance fallback unnecessary: conflicts are skipped in the same statement. Each statement is chunked to stay under SQLite's bound-parameter limit (32766): with 14 bound columns per row, use at most 500 rows per statement. All games share one writer connection, so flushes from different runners queue behind each other; keep each flush transaction short. The ≥ 5k events/sec target still stands and is easily met in WAL mode with `synchronous=NORMAL`. Tests use `storetest.New(t)` (a temp-file DB) instead of testcontainers.

## Scope

- [x] `internal/store/eventwriter.go`: `EventWriter` per game.
  ```go
  type EventWriter interface {
      Append(env events.Envelope) error   // buffers; may trigger a size-based flush
      Flush(ctx context.Context) error    // writes everything buffered
      FlushIfDue(ctx context.Context, now time.Time) error // time-based (5 s)
      Pending() int
  }
  func NewEventWriter(st *Store, gameID string, opts WriterOptions) EventWriter // writes via st's writer handle
  ```
- [x] Flush triggers: buffer reaches `FlushEvery` (default 20), `FlushIfDue` after `FlushInterval` (default 5 s), and an explicit `Flush` from the runner at `inning_end` and `game_end`.
- [x] A flush opens one transaction on the writer handle and runs one or more multi-row statements: `INSERT INTO game_events (cols...) VALUES (?,...),(?,...),... ON CONFLICT (game_id, seq) DO NOTHING`. Build the SQL by hand (sqlc cannot generate variable-row inserts), and cache the prepared statement for the full chunk size. Chunk at `min(500, 32766 / columns)` rows. Pass pre-marshalled `payload`/`state`/`tags` as `string` or `[]byte` JSON text.
- [x] Conflict handling: rows whose `(game_id, seq)` already exist are skipped by `ON CONFLICT DO NOTHING`. If the affected-row count is less than the batch size, log at warn level with `game_id`, the seq range and the number skipped.
- [x] Transient errors (`SQLITE_BUSY` after `busy_timeout`, context timeout waiting for the writer connection, disk full): keep events in the buffer, return the error, and retry on the next trigger with backoff (cap 30 s). The buffer is bounded by `MaxBuffered` (default 10,000). Past that, `Append` returns `ErrBackpressure` so the runner can pause the game (the runner decides; see E3.1).
- [x] Optional hook for metrics: `WriterOptions.OnFlush func(n int, d time.Duration, err error)` ([E14.1](E14-01-metrics-dashboards.md) wires the `db_flush_seconds` histogram).
- [x] `FlushTx(ctx, tx *sql.Tx)` variant, so the end-of-game transaction ([E6.4](E6-04-end-of-game-transaction.md)) can write the final events inside the same transaction.
- [x] Clock is injected (`now` param or `Clock` interface) for deterministic tests.

## Out of scope

- Deciding when to call flush in the runner loop ([E3.1](E3-01-runner-loop-and-pacing.md) calls `Append`/`FlushIfDue`/`Flush`).
- The end-of-game transaction contents ([E6.4](E6-04-end-of-game-transaction.md)).
- Flushing on process shutdown (orchestrated in [E14.2](E14-02-graceful-shutdown.md), which calls `Flush`).

## Technical notes

- **Packages / files:** `internal/store/eventwriter.go`, `internal/store/eventwriter_test.go`, `internal/store/eventwriter_bench_test.go`.
- **Concurrency:** one writer per game, used only by that game's runner goroutine, so it needs no internal locking. Document "not safe for concurrent use".
- **Gotcha:** the writer must not import `realtime` or `engine` internals beyond the `events.Envelope` type (the store depends on the events package, not vice versa).
- **Gotcha:** `created_at` uses the column's `DEFAULT (strftime(...,'now'))`. Do not send a Go clock value (keeps runner logic clock-free in tests).
- **Gotcha:** in live mode flushing runs synchronously in the runner goroutine between events. A slow DB (> displayMs), or a long wait for the single writer connection, would delay the game. Keep a `context.WithTimeout` (2 s) on each flush, and if it times out, keep the buffer and retry later rather than block.
- **Single writer:** all games share the store's one writer connection (`SetMaxOpenConns(1)`, E0.5). A 20-event flush takes well under a millisecond, so contention is low even with many concurrent games. Never hold the writer open across a runner's wait between events.

## Acceptance criteria

- [x] Throughput: the batched `INSERT` writer, benchmarked inserting 100,000 realistic envelopes (~1–2 KB each) in batches of 500, reaches **≥ 5,000 events/sec** on the CI runner against a temp-file DB in WAL mode (record the number in the PR).
- [x] A flush larger than one chunk (e.g. 1,200 events) is split into several statements in one transaction and never exceeds the bound-parameter limit.
- [x] Size trigger: appending 45 events produces 2 flushes (20 + 20) with 5 pending.
- [x] Time trigger: with a fake clock, `FlushIfDue` flushes after 5 s with 1 pending event and does nothing before.
- [x] Explicit `Flush` writes all pending events. All rows are present and ordered by `seq`.
- [x] Duplicate batch (same seqs re-appended after a simulated crash) does not error. Only the missing rows are inserted, and the final row count equals the distinct seq count.
- [x] DB unavailable (simulated by holding the writer connection in another transaction so the flush's 2 s timeout fires, or by an injected error): `Flush` returns an error, the events remain pending, and a later `Flush` writes them. Exceeding `MaxBuffered` returns `ErrBackpressure`.
- [x] `FlushTx` writes inside a caller transaction. Rolling back the tx leaves no rows.

## Test plan

- Integration tests with `storetest.New(t)` (plain `go test`): triggers, conflict skipping, chunking, rollback, outage (hold the writer or inject an error).
- `go test -bench=EventWriter -benchtime=100000x ./internal/store` for the throughput AC.

## Definition of Done

See [README — Definition of Done](README.md#definition-of-done-applies-to-every-story-194).
