package games

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// Recovery outcomes.
const (
	OutcomeResumed   = "resumed"   // playing on from the stored log
	OutcomeFinalized = "finalized" // the log already ended: only the end-of-game record was missing
	OutcomeRestarted = "restarted" // nothing was stored: playing from seq 1
	OutcomeFailed    = "failed"    // marked failed: it can't be resumed
)

// RecoveryReport says what recovery did with one game.
type RecoveryReport struct {
	GameID    string
	LastSeq   int64 // the last stored seq when recovery began
	ResumedAt time.Time
	Mode      runner.Mode
	Outcome   string
	Reason    string // why it failed
}

// Recoverer resumes games a crash (or a shutdown) left in_progress (E3.4,
// §10.4). Games are deterministic, so a game is rebuilt from its stored
// setup and seed and played from the start: the runner checks each event
// it regenerates against the stored log (a difference is a determinism bug
// and fails the game), and carries on from the last stored seq. Recovered
// games go through the manager, so they count against
// MAX_CONCURRENT_GAMES.
type Recoverer struct {
	Store   *store.Store
	Manager *runner.Manager
	Builder *Builder
	Logger  *slog.Logger
	Now     func() time.Time
}

func (r *Recoverer) log() *slog.Logger {
	if r.Logger != nil {
		return r.Logger
	}
	return slog.Default()
}

func (r *Recoverer) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// RecoverAll recovers every in_progress game the manager isn't running.
// A game that can't be started (at capacity, say) is reported and left
// in_progress for the next attempt.
func (r *Recoverer) RecoverAll(ctx context.Context, mode runner.Mode, pace float64) []RecoveryReport {
	games, err := r.Store.R.ListInProgressGames(ctx)
	if err != nil {
		r.log().Error("recovery: list in-progress games", "err", err)
		return nil
	}
	var out []RecoveryReport
	for _, g := range games {
		if _, running := r.Manager.Get(g.ID); running {
			continue
		}
		rep, err := r.Recover(ctx, g.ID, mode, pace)
		if err != nil {
			r.log().Warn("recovery: game not recovered", logging.Game(g.ID), "err", err)
		}
		out = append(out, rep)
	}
	return out
}

// Recover resumes one in_progress game in mode (live or fast) at pace.
// Games that can't be replayed are marked failed:
// engine_version_mismatch when the stored engine version isn't the running
// one (the replay would differ), no_setup_snapshot when the game has no
// stored setup. A determinism mismatch is found while the game replays,
// and the manager marks it failed then ("determinism_mismatch at seq N").
func (r *Recoverer) Recover(ctx context.Context, id string, mode runner.Mode, pace float64) (RecoveryReport, error) {
	rep := RecoveryReport{GameID: id, Mode: mode, ResumedAt: r.now()}
	g, err := r.Store.R.GetGame(ctx, id)
	if err != nil {
		return rep, notFound(id, err)
	}
	if g.Status != store.StatusInProgress {
		return rep, fmt.Errorf("games: recover %s: it's %s, not in_progress", id, g.Status)
	}
	if _, running := r.Manager.Get(id); running {
		return rep, fmt.Errorf("%w: %s", runner.ErrAlreadyRunning, id)
	}
	if rep.LastSeq, err = r.Store.LastSeq(ctx, id); err != nil {
		return rep, err
	}

	if want := r.Builder.Version(); g.EngineVersion != want {
		return r.fail(ctx, rep, fmt.Sprintf("engine_version_mismatch: stored %s, running %s", g.EngineVersion, want))
	}
	snap, ok, err := ParseSnapshot(g.SetupSnapshot)
	if err != nil || !ok {
		return r.fail(ctx, rep, "no_setup_snapshot")
	}
	// Rebuild the game's hooks exactly as stored (E8.5): another factory
	// version or a changed definition would play a different game.
	manifest, err := hooks.ParseManifest(g.Hooks)
	if err != nil {
		return r.fail(ctx, rep, "hook_set_mismatch: "+err.Error())
	}
	prep, err := r.Builder.Prepare(id, uint64(g.Seed), snap, &manifest)
	if errors.Is(err, hooks.ErrHookSetMismatch) {
		return r.fail(ctx, rep, "hook_set_mismatch: "+err.Error())
	}
	if err != nil {
		return rep, err
	}
	setup := prep.Setup
	logHookSet(r.log(), id, prep)

	switch rep.LastSeq {
	case 0:
		// Nothing was stored: start again from the beginning.
		if _, err := r.Store.W.UpdateGameStatus(ctx, db.UpdateGameStatusParams{Status: store.StatusScheduled, ID: id}); err != nil {
			return rep, err
		}
		rep.Outcome = OutcomeRestarted
		err = r.Manager.Start(ctx, setup, mode, pace)
	default:
		ended, endErr := r.endsWithGameEnd(ctx, id, rep.LastSeq)
		if endErr != nil {
			return rep, endErr
		}
		rep.Outcome = OutcomeResumed
		if ended {
			// The game finished but its end wasn't recorded: replay (and
			// verify) it unpaced, then finalize. No new events.
			rep.Outcome, rep.Mode, mode, pace = OutcomeFinalized, runner.ModeFast, runner.ModeFast, 0
		}
		err = r.Manager.StartResume(ctx, setup, rep.LastSeq, mode, pace)
	}
	if err != nil {
		rep.Outcome, rep.Reason = "", err.Error()
		return rep, err
	}
	r.log().Info("game recovered", logging.Game(id), "outcome", rep.Outcome, "last_seq", rep.LastSeq, "mode", rep.Mode)
	return rep, nil
}

func (r *Recoverer) endsWithGameEnd(ctx context.Context, id string, lastSeq int64) (bool, error) {
	evs, err := r.Store.ListEventsAfter(ctx, id, lastSeq-1, 1)
	if err != nil {
		return false, err
	}
	return len(evs) == 1 && evs[0].Type == events.TypeGameEnd, nil
}

// fail marks the game failed with reason and reports it.
func (r *Recoverer) fail(ctx context.Context, rep RecoveryReport, reason string) (RecoveryReport, error) {
	rep.Outcome, rep.Reason = OutcomeFailed, reason
	if err := r.Store.MarkFailed(ctx, rep.GameID, reason); err != nil && !errors.Is(err, store.ErrNotInProgress) {
		return rep, err
	}
	r.log().Error("game can't be recovered; marked failed", logging.Game(rep.GameID), "reason", reason)
	return rep, nil
}
