package games

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// Lifecycle is runner.Lifecycle on the store (E6.4).
type Lifecycle struct {
	Store    *store.Store
	Logger   *slog.Logger
	Attempts int           // FinishGame attempts; default 3
	Backoff  time.Duration // before the second attempt, doubling; default 500 ms
}

var _ runner.Lifecycle = (*Lifecycle)(nil)

// MarkInProgress moves the game from scheduled to in_progress.
// A game that is no longer scheduled (claimed by another start) returns an
// error wrapping runner.ErrClaimLost.
func (l *Lifecycle) MarkInProgress(ctx context.Context, gameID string, startedAt time.Time) error {
	err := l.Store.MarkInProgress(ctx, gameID, startedAt)
	if errors.Is(err, store.ErrNotScheduled) {
		return fmt.Errorf("%w: %w", runner.ErrClaimLost, err)
	}
	return err
}

// Finalize records the finished game (FinishGame), reading the log back
// from the store: the runner has flushed it. A failing write is retried;
// if every attempt fails the runner reports the error and the manager
// marks the game failed (it can be replayed).
func (l *Lifecycle) Finalize(ctx context.Context, res runner.GameResult) error {
	attempts, backoff := l.Attempts, l.Backoff
	if attempts <= 0 {
		attempts = 3
	}
	if backoff <= 0 {
		backoff = 500 * time.Millisecond
	}
	var err error
	for i := range attempts {
		err = l.Store.FinishGame(ctx, store.FinishGameInput{GameID: res.GameID})
		if err == nil || errors.Is(err, store.ErrAlreadyFinal) {
			return nil
		}
		if i == attempts-1 {
			break
		}
		l.logger().Warn("finish game failed; retrying", logging.Game(res.GameID), "attempt", i+1, "err", err)
		t := time.NewTimer(backoff << i)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return errors.Join(err, ctx.Err())
		}
	}
	return err
}

// MarkFailed moves the game to failed.
func (l *Lifecycle) MarkFailed(ctx context.Context, gameID, reason string) error {
	return l.Store.MarkFailed(ctx, gameID, reason)
}

// MarkAborted moves the game to aborted.
func (l *Lifecycle) MarkAborted(ctx context.Context, gameID string) error {
	return l.Store.MarkAborted(ctx, gameID)
}

func (l *Lifecycle) logger() *slog.Logger {
	if l.Logger != nil {
		return l.Logger
	}
	return slog.Default()
}

// FactoryDeps are what every game's runner shares.
type FactoryDeps struct {
	Store            *store.Store
	Hub              *realtime.Hub
	Narration        narration.LibrarySource
	NarrationOptions narration.Options
	Pacing           runner.PacingConfig
	Writer           store.WriterOptions
	Logger           *slog.Logger
}

// NewFactory returns the manager's runner factory: each game gets its own
// event writer, the shared hub (live mode; fast mode drops it) and the
// store lifecycle.
func NewFactory(d FactoryDeps) runner.Factory {
	lc := &Lifecycle{Store: d.Store, Logger: d.Logger}
	return func(setup engine.Setup, mode runner.Mode, pace float64, fromSeq int64) (*runner.Runner, error) {
		if mode == runner.ModeLive {
			d.Hub.Describe(setup.GameID, realtime.GameInfo{
				Away: realtime.TeamInfoFrom(setup.Away.Team), Home: realtime.TeamInfoFrom(setup.Home.Team),
			})
		}
		deps := runner.Deps{
			Sink: store.NewEventWriter(d.Store, setup.GameID, d.Writer), Publisher: d.Hub, Lifecycle: lc,
			Narration: d.Narration, NarrationOptions: d.NarrationOptions, Logger: d.Logger,
		}
		opts := runner.Options{Mode: mode, Pace: pace, Pacing: d.Pacing}
		if fromSeq > 0 {
			resume, err := resumeFrom(d, setup.GameID, fromSeq, mode == runner.ModeLive)
			if err != nil {
				return nil, err
			}
			opts.Resume = resume
		}
		return runner.New(setup, deps, opts)
	}
}

// resumeFrom builds a crashed game's runner.Resume (E3.4): the stored log
// through fromSeq to verify the regenerated events against, and, in live
// mode, the hub to prime at the hand-off.
func resumeFrom(d FactoryDeps, gameID string, fromSeq int64, live bool) (*runner.Resume, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := d.Store.R.ListEventsAfter(ctx, db.ListEventsAfterParams{GameID: gameID, After: 0, Limit: fromSeq})
	if err != nil {
		return nil, fmt.Errorf("games: resume %s: stored events: %w", gameID, err)
	}
	if int64(len(rows)) != fromSeq {
		return nil, fmt.Errorf("games: resume %s: %d events stored, want %d", gameID, len(rows), fromSeq)
	}
	r := &runner.Resume{Through: fromSeq, Verify: verifier(rows, d.Logger)}
	if live {
		var lineups *events.LineupsAnnounced
		if len(rows) >= 2 {
			if env, err := store.RowToEnvelope(rows[1]); err == nil {
				if l, ok := env.Payload.(events.LineupsAnnounced); ok {
					lineups = &l
				}
			}
		}
		r.Restore = func(recent []events.Envelope) { d.Hub.Restore(gameID, lineups, recent) }
	}
	return r, nil
}

// verifier checks each regenerated event against its stored row: type,
// payload and state byte for byte (E2.5's encoding is stable, and SQLite
// TEXT keeps the bytes as written). Narration may differ (templates change
// between deploys): that's only logged.
func verifier(rows []db.GameEvent, log *slog.Logger) func(events.Envelope) error {
	if log == nil {
		log = slog.Default()
	}
	return func(ev events.Envelope) error {
		if ev.Seq < 1 || ev.Seq > int64(len(rows)) {
			return fmt.Errorf("no stored event %d", ev.Seq)
		}
		row := rows[ev.Seq-1]
		if row.Type != string(ev.Type) {
			return fmt.Errorf("stored type %s, regenerated %s", row.Type, ev.Type)
		}
		got, err := store.EnvelopeToRow(ev)
		if err != nil {
			return err
		}
		if got.Payload != row.Payload {
			return fmt.Errorf("%s payload differs from the stored one", ev.Type)
		}
		if got.State != row.State {
			return fmt.Errorf("%s state differs from the stored one", ev.Type)
		}
		if !ptrEqual(got.Narration, row.Narration) {
			log.Warn("resume: narration differs from the stored line (templates changed?)",
				logging.Game(ev.GameID), logging.Seq(ev.Seq))
		}
		return nil
	}
}

func ptrEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
