package store_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
)

// The writer is the runner's sink.
var _ runner.EventSink = (*store.EventWriter)(nil)

// envs builds n events for gameID with seq from, from+1, ..., cycling
// through every event type.
func envs(gameID string, from, n int) []events.Envelope {
	types := events.MVP()
	out := make([]events.Envelope, n)
	for i := range out {
		out[i] = events.ExampleEvent(types[(from+i)%len(types)], int64(from+i))
		out[i].GameID = gameID
		out[i].Narration = "Rivera drives one into the left-center gap! It rolls to the wall."
		out[i].DisplayMs = 1000
		out[i].Tags = []string{"risp", "two_outs"}
	}
	return out
}

type writerFixture struct {
	s       *store.Store
	w       *store.EventWriter
	now     time.Time
	flushes []int // sizes of successful flushes
	failed  int
	logs    *bytes.Buffer
}

func newWriter(t *testing.T, opts store.WriterOptions) *writerFixture {
	t.Helper()
	s, away, home := gameStore(t)
	createGame(t, s, gameParams("G", away, home))
	f := &writerFixture{s: s, now: time.Date(2026, 4, 1, 19, 0, 0, 0, time.UTC), logs: &bytes.Buffer{}}
	opts.Now = func() time.Time { return f.now }
	opts.Logger = slog.New(slog.NewTextHandler(f.logs, nil))
	opts.OnFlush = func(n int, _ time.Duration, err error) {
		if err != nil {
			f.failed++
			return
		}
		f.flushes = append(f.flushes, n)
	}
	f.w = store.NewEventWriter(s, "G", opts)
	return f
}

func (f *writerFixture) append(t *testing.T, evs []events.Envelope) {
	t.Helper()
	for _, ev := range evs {
		if err := f.w.Append(context.Background(), ev); err != nil {
			t.Fatalf("append %d: %v", ev.Seq, err)
		}
	}
}

func (f *writerFixture) stored(t *testing.T) []int64 {
	t.Helper()
	rows, err := f.s.R.ListAllEvents(context.Background(), "G")
	if err != nil {
		t.Fatal(err)
	}
	seqs := make([]int64, len(rows))
	for i, r := range rows {
		seqs[i] = r.Seq
	}
	return seqs
}

func wantSeqs(t *testing.T, got []int64, n int) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("%d rows, want %d", len(got), n)
	}
	for i, s := range got {
		if s != int64(i+1) {
			t.Fatalf("row %d has seq %d", i, s)
		}
	}
}

func TestWriterSizeTrigger(t *testing.T) {
	f := newWriter(t, store.WriterOptions{})
	f.append(t, envs("G", 1, 45))
	if len(f.flushes) != 2 || f.flushes[0] != 20 || f.flushes[1] != 20 || f.w.Pending() != 5 {
		t.Fatalf("flushes %v, pending %d", f.flushes, f.w.Pending())
	}
	wantSeqs(t, f.stored(t), 40)
}

func TestWriterTimeTrigger(t *testing.T) {
	f := newWriter(t, store.WriterOptions{})
	ctx := context.Background()
	f.append(t, envs("G", 1, 1))
	start := f.now
	if err := f.w.FlushIfDue(ctx, start.Add(4999*time.Millisecond)); err != nil || len(f.flushes) != 0 {
		t.Fatalf("flushed early: %v %v", f.flushes, err)
	}
	if err := f.w.FlushIfDue(ctx, start.Add(5*time.Second)); err != nil || len(f.flushes) != 1 || f.w.Pending() != 0 {
		t.Fatalf("after 5 s: flushes %v, pending %d, %v", f.flushes, f.w.Pending(), err)
	}
	// Append checks the time trigger too.
	f.append(t, envs("G", 2, 1))
	f.now = start.Add(11 * time.Second)
	f.append(t, envs("G", 3, 1))
	if len(f.flushes) != 2 || f.w.Pending() != 0 {
		t.Fatalf("append after 5 s: flushes %v, pending %d", f.flushes, f.w.Pending())
	}
	wantSeqs(t, f.stored(t), 3)
}

func TestWriterExplicitFlushAndRoundTrip(t *testing.T) {
	f := newWriter(t, store.WriterOptions{})
	want := envs("G", 1, 13)
	f.append(t, want)
	if err := f.w.Flush(context.Background()); err != nil || f.w.Pending() != 0 {
		t.Fatalf("flush: %v, pending %d", err, f.w.Pending())
	}
	if err := f.w.Flush(context.Background()); err != nil || len(f.flushes) != 1 {
		t.Fatalf("empty flush wrote: %v %v", f.flushes, err)
	}
	got, err := f.s.ListEventsAfter(context.Background(), "G", 0, 100)
	if err != nil || len(got) != len(want) {
		t.Fatalf("%d back, %v", len(got), err)
	}
	for i := range want {
		if got[i].Seq != want[i].Seq || got[i].Narration != want[i].Narration || got[i].Type != want[i].Type {
			t.Fatalf("event %d: %+v", i, got[i])
		}
	}
}

func TestWriterChunksLargeFlushes(t *testing.T) {
	// A long timeout: 1,200 rows under the race detector, with every
	// package's tests running at once, can take longer than the 2 s default.
	f := newWriter(t, store.WriterOptions{FlushEvery: 5000, FlushTimeout: time.Minute})
	f.append(t, envs("G", 1, 1200)) // 500 + 500 + 200 rows
	if err := f.w.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.flushes) != 1 || f.flushes[0] != 1200 {
		t.Fatalf("flushes %v: want one transaction", f.flushes)
	}
	if !f.s.HasPreparedEventInsert() {
		t.Error("full chunks didn't use the prepared statement")
	}
	wantSeqs(t, f.stored(t), 1200)
}

func TestWriterSkipsDuplicates(t *testing.T) {
	f := newWriter(t, store.WriterOptions{})
	ctx := context.Background()
	f.append(t, envs("G", 1, 30))
	if err := f.w.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	// After a crash, recovery re-runs from an earlier point: 21..30 again,
	// then 31..40 new.
	again := store.NewEventWriter(f.s, "G", store.WriterOptions{Logger: slog.New(slog.NewTextHandler(f.logs, nil))})
	for _, ev := range envs("G", 21, 20) {
		if err := again.Append(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := again.Flush(ctx); err != nil {
		t.Fatalf("duplicates: %v", err)
	}
	wantSeqs(t, f.stored(t), 40)
	if !strings.Contains(f.logs.String(), "skipped=10") {
		t.Errorf("skipped rows not logged:\n%s", f.logs)
	}
}

// holdWriter takes the store's only writer connection until release.
func holdWriter(t *testing.T, s *store.Store) (release func()) {
	t.Helper()
	_, writer := s.Handles()
	tx, err := writer.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return func() { _ = tx.Rollback() }
}

func TestWriterSurvivesAnOutage(t *testing.T) {
	f := newWriter(t, store.WriterOptions{FlushTimeout: 50 * time.Millisecond})
	ctx := context.Background()
	f.append(t, envs("G", 1, 7))
	release := holdWriter(t, f.s)
	if err := f.w.Flush(ctx); err == nil {
		t.Fatal("flush succeeded with the writer held")
	}
	if f.w.Pending() != 7 || f.failed != 1 {
		t.Fatalf("pending %d, failed %d", f.w.Pending(), f.failed)
	}
	release()
	if err := f.w.Flush(ctx); err != nil || f.w.Pending() != 0 {
		t.Fatalf("retry: %v, pending %d", err, f.w.Pending())
	}
	wantSeqs(t, f.stored(t), 7)
}

func TestWriterBackpressureAndBackoff(t *testing.T) {
	f := newWriter(t, store.WriterOptions{FlushEvery: 3, MaxBuffered: 5, FlushTimeout: 30 * time.Millisecond})
	ctx := context.Background()
	release := holdWriter(t, f.s)
	f.append(t, envs("G", 1, 5)) // the size trigger at 3 fails; 4 and 5 are in the backoff
	if f.failed != 1 || f.w.Pending() != 5 {
		t.Fatalf("failed %d, pending %d", f.failed, f.w.Pending())
	}
	err := f.w.Append(ctx, envs("G", 6, 1)[0])
	if !errors.Is(err, store.ErrBackpressure) || f.w.Pending() != 5 {
		t.Fatalf("err %v, pending %d", err, f.w.Pending())
	}
	release()
	f.now = f.now.Add(2 * time.Second) // past the 1 s backoff
	f.append(t, envs("G", 6, 1))       // makes room by flushing the 5, then buffers 6
	if f.w.Pending() != 1 || len(f.flushes) != 1 || f.flushes[0] != 5 {
		t.Fatalf("after the outage: pending %d, flushes %v", f.w.Pending(), f.flushes)
	}
	if err := f.w.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	wantSeqs(t, f.stored(t), 6)
}

func TestWriterFlushTx(t *testing.T) {
	f := newWriter(t, store.WriterOptions{})
	ctx := context.Background()
	_, writer := f.s.Handles()

	f.append(t, envs("G", 1, 8))
	tx, err := writer.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.w.FlushTx(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := f.stored(t); len(got) != 0 {
		t.Fatalf("%d rows after rollback", len(got))
	}

	f.append(t, envs("G", 1, 8))
	tx, _ = writer.BeginTx(ctx, nil)
	if err := f.w.FlushTx(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	wantSeqs(t, f.stored(t), 8)
}
