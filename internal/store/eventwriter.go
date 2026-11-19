package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/store/db"
)

// ErrBackpressure is returned by Append when the buffer is full because
// the database has been unwritable for a while. The event was not buffered;
// the caller should slow down (the runner retries, then fails the game).
var ErrBackpressure = errors.New("store: event writer buffer full")

// Insert sizing: SQLite allows 32766 bound parameters per statement, and
// each row binds eventColumns of them.
const (
	eventColumns  = 14
	maxChunkRows  = 500 // min(500, 32766/14 = 2340)
	maxRetryDelay = 30 * time.Second
	firstRetry    = time.Second
)

// WriterOptions tune an EventWriter. Zero values take the defaults.
type WriterOptions struct {
	FlushEvery    int                                     // size trigger; default 20
	FlushInterval time.Duration                           // time trigger; default 5 s
	FlushTimeout  time.Duration                           // per flush, including waiting for the writer; default 2 s
	MaxBuffered   int                                     // beyond this Append returns ErrBackpressure; default 10,000
	Now           func() time.Time                        // clock; default time.Now
	Logger        *slog.Logger                            // default slog.Default()
	OnFlush       func(n int, d time.Duration, err error) // metrics hook (E14.1)
}

func (o *WriterOptions) defaults() {
	if o.FlushEvery <= 0 {
		o.FlushEvery = 20
	}
	if o.FlushInterval <= 0 {
		o.FlushInterval = 5 * time.Second
	}
	if o.FlushTimeout <= 0 {
		o.FlushTimeout = 2 * time.Second
	}
	if o.MaxBuffered <= 0 {
		o.MaxBuffered = 10_000
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
}

// EventWriter buffers one game's events and writes them to game_events in
// batches: every FlushEvery events, when FlushInterval has passed since the
// last write, and whenever the runner calls Flush (inning end, game end,
// pause). It implements runner.EventSink.
//
// A failed write keeps the events buffered and is retried on a later
// trigger, backing off from 1 s up to 30 s; an explicit Flush always tries.
// Rows that already exist (a re-run after a crash) are skipped, not errors.
//
// Not safe for concurrent use: it belongs to one game's runner goroutine.
type EventWriter struct {
	st     *Store
	gameID string
	opts   WriterOptions
	log    *slog.Logger

	buf        []EventRow
	lastFlush  time.Time
	retryAt    time.Time     // no automatic flush before this, after a failure
	retryDelay time.Duration // next backoff
}

// NewEventWriter returns a writer for gameID's events.
func NewEventWriter(st *Store, gameID string, opts WriterOptions) *EventWriter {
	opts.defaults()
	return &EventWriter{
		st: st, gameID: gameID, opts: opts,
		log:       opts.Logger.With("game_id", gameID),
		lastFlush: opts.Now(),
	}
}

// Pending is the number of buffered events.
func (w *EventWriter) Pending() int { return len(w.buf) }

// Append buffers an event and flushes if a trigger is due. It returns
// ErrBackpressure (without buffering) when the buffer is full, and an error
// for an envelope that can't be encoded. A failed triggered flush is only
// logged: the event is safely buffered and will be written later, and
// returning an error would make the caller append it twice.
func (w *EventWriter) Append(ctx context.Context, env events.Envelope) error {
	if len(w.buf) >= w.opts.MaxBuffered {
		w.autoFlush(ctx) // once the backoff has passed, try to make room
		if len(w.buf) >= w.opts.MaxBuffered {
			return fmt.Errorf("%w: %d events pending for %s", ErrBackpressure, len(w.buf), w.gameID)
		}
	}
	row, err := EnvelopeToRow(env)
	if err != nil {
		return err
	}
	w.buf = append(w.buf, row)
	if len(w.buf) >= w.opts.FlushEvery {
		w.autoFlush(ctx)
		return nil
	}
	return w.FlushIfDue(ctx, w.opts.Now())
}

// FlushIfDue flushes when FlushInterval has passed since the last write and
// events are waiting (and no failure backoff is in force). Errors are
// logged and returned; the events stay buffered.
func (w *EventWriter) FlushIfDue(ctx context.Context, now time.Time) error {
	if len(w.buf) == 0 || now.Sub(w.lastFlush) < w.opts.FlushInterval || now.Before(w.retryAt) {
		return nil
	}
	return w.flush(ctx)
}

// autoFlush is a size-triggered flush, respecting the backoff.
func (w *EventWriter) autoFlush(ctx context.Context) {
	if w.opts.Now().Before(w.retryAt) {
		return
	}
	_ = w.flush(ctx) // logged in flush
}

// Flush writes every buffered event, in one transaction. On error the
// events stay buffered.
func (w *EventWriter) Flush(ctx context.Context) error {
	if len(w.buf) == 0 {
		return nil
	}
	return w.flush(ctx)
}

func (w *EventWriter) flush(ctx context.Context) error {
	start := time.Now()
	n := len(w.buf)
	ctx, cancel := context.WithTimeout(ctx, w.opts.FlushTimeout)
	defer cancel()
	var full *sql.Stmt
	if n >= maxChunkRows {
		// Prepare before the transaction: it holds the only writer connection.
		var err error
		if full, err = w.st.fullChunkInsert(ctx); err != nil {
			full = nil // fall back to unprepared text
			w.log.Warn("prepare event insert", "err", err)
		}
	}
	err := w.st.writeTx(ctx, func(tx *sql.Tx, _ *db.Queries) error { return w.write(ctx, tx, full) })
	if w.opts.OnFlush != nil {
		w.opts.OnFlush(n, time.Since(start), err)
	}
	now := w.opts.Now()
	if err != nil {
		if w.retryDelay == 0 {
			w.retryDelay = firstRetry
		}
		w.retryAt = now.Add(w.retryDelay)
		w.log.Warn("event flush failed; events kept for retry",
			"pending", n, "retry_in", w.retryDelay, "err", err)
		w.retryDelay = min(2*w.retryDelay, maxRetryDelay)
		return fmt.Errorf("store: flush %d events of %s: %w", n, w.gameID, err)
	}
	w.buf = w.buf[:0]
	w.lastFlush, w.retryAt, w.retryDelay = now, time.Time{}, 0
	return nil
}

// FlushTx writes every buffered event inside the caller's transaction (the
// end-of-game transaction, E6.4) and clears the buffer. If the caller then
// rolls back, those events are gone from both the buffer and the table: the
// game must be recovered (E3.4) or marked failed, never carried on.
func (w *EventWriter) FlushTx(ctx context.Context, tx *sql.Tx) error {
	if err := w.write(ctx, tx, w.st.preparedFullChunk()); err != nil {
		return fmt.Errorf("store: flush %d events of %s: %w", len(w.buf), w.gameID, err)
	}
	w.buf = w.buf[:0]
	w.lastFlush = w.opts.Now()
	return nil
}

// write inserts the buffer in chunks of up to maxChunkRows rows. full, if
// not nil, is the prepared statement for a full chunk.
func (w *EventWriter) write(ctx context.Context, tx *sql.Tx, full *sql.Stmt) error {
	for rows := w.buf; len(rows) > 0; {
		n := min(len(rows), maxChunkRows)
		chunk := rows[:n]
		rows = rows[n:]

		args := make([]any, 0, n*eventColumns)
		for _, r := range chunk {
			args = append(args, r.GameID, r.Seq, r.Type, r.Category, r.Source, r.Importance, r.Inning, r.Half,
				r.PitchOfPa, r.Payload, r.State, r.Narration, r.DisplayMs, r.Tags)
		}
		var res sql.Result
		var err error
		if n == maxChunkRows && full != nil {
			res, err = tx.StmtContext(ctx, full).ExecContext(ctx, args...)
		} else {
			res, err = tx.ExecContext(ctx, insertEventsSQL(n), args...)
		}
		if err != nil {
			return err
		}
		if inserted, err := res.RowsAffected(); err == nil && inserted < int64(n) {
			w.log.Warn("skipped events already stored",
				"from_seq", chunk[0].Seq, "to_seq", chunk[n-1].Seq, "skipped", int64(n)-inserted)
		}
	}
	return nil
}

// fullChunkInsert returns the prepared maxChunkRows-row insert, preparing
// it on first use. Call it outside any write transaction.
func (s *Store) fullChunkInsert(ctx context.Context) (*sql.Stmt, error) {
	s.insertMu.Lock()
	defer s.insertMu.Unlock()
	if s.insertStmt == nil {
		stmt, err := s.writer.PrepareContext(ctx, insertEventsSQL(maxChunkRows))
		if err != nil {
			return nil, err
		}
		s.insertStmt = stmt
	}
	return s.insertStmt, nil
}

// preparedFullChunk returns the prepared insert if it exists, without
// preparing it (FlushTx runs inside the caller's transaction).
func (s *Store) preparedFullChunk() *sql.Stmt {
	s.insertMu.Lock()
	defer s.insertMu.Unlock()
	return s.insertStmt
}

// insertEventsSQL is the multi-row insert text for n rows, built once per
// size.
func insertEventsSQL(n int) string {
	if s, ok := insertSQLCache.Load(n); ok {
		return s.(string)
	}
	var b strings.Builder
	b.WriteString(`INSERT INTO game_events (game_id, seq, type, category, source, importance, inning, half,
    pitch_of_pa, payload, state, narration, display_ms, tags) VALUES `)
	row := "(" + strings.TrimSuffix(strings.Repeat("?,", eventColumns), ",") + ")"
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(row)
	}
	b.WriteString(" ON CONFLICT (game_id, seq) DO NOTHING")
	s := b.String()
	insertSQLCache.Store(n, s)
	return s
}

var insertSQLCache sync.Map // int -> string
