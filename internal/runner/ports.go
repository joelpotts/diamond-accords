package runner

import (
	"context"
	"errors"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/narration"
)

// The runner depends only on these small interfaces. Real implementations
// come from persistence (E6.2, E6.4) and the hub (E5.1) and are wired in
// cmd/server (E3.5); tests use the fakes in runnertest.

// EventSink stores the event log. E6.2's batched writer implements it.
// Append may buffer; Flush makes everything appended so far durable.
type EventSink interface {
	Append(ctx context.Context, env events.Envelope) error
	Flush(ctx context.Context) error
}

// Publisher hands events to live viewers. E5.1's hub implements it. It must
// not block: a slow viewer is the hub's problem, never the game's.
type Publisher interface {
	Publish(env events.Envelope)
}

// ErrClaimLost is what Lifecycle.MarkInProgress returns (wrapped) when the
// game is no longer scheduled: another start claimed it first (E11.4). The
// runner stops before writing anything and the manager leaves the game as
// it is, rather than marking someone else's running game failed.
var ErrClaimLost = errors.New("runner: game already claimed")

// Lifecycle records a game's status. E6.4's end-of-game transaction
// implements it.
type Lifecycle interface {
	// MarkInProgress moves a scheduled game to in_progress: it is the claim
	// that makes a start unique. A game that isn't scheduled any more
	// returns an error wrapping ErrClaimLost.
	MarkInProgress(ctx context.Context, gameID string, startedAt time.Time) error
	Finalize(ctx context.Context, res GameResult) error
	// MarkFailed is for games that broke (engine error, panic, replay
	// mismatch) and need a human. The manager (E3.2) calls it, not Run.
	MarkFailed(ctx context.Context, gameID string, reason string) error
	// MarkAborted is for games an admin stopped on purpose (Abort). Like
	// failed games they are never recovered or counted; unlike them they
	// don't need attention. The manager calls it.
	MarkAborted(ctx context.Context, gameID string) error
}

// Narrator narrates one game's events, in order. narration.Narrator
// satisfies it.
type Narrator interface {
	Narrate(env events.Envelope, prev events.StateSnapshot) narration.Result
}

// Engine produces a game's events. *engine.Game satisfies it.
type Engine interface {
	Next() ([]events.Event, error)
}

// HookDiagnostics is implemented by engines with hooks (engine.Game): the
// hook failures so far, oldest first. The runner logs new ones after each
// beat, since the engine does no I/O.
type HookDiagnostics interface {
	Diagnostics() []hooks.Diagnostic
}

// Status values of a finished game. Games are never suspended or postponed
// (no rain), so a finished game is always final.
const StatusFinal = "final"

// GameResult is how a game ended.
type GameResult struct {
	GameID    string
	Status    string // StatusFinal
	Reason    string // e.g. "walk_off"; "" for a regulation finish
	Final     events.StateSnapshot
	AwayScore int
	HomeScore int
	Innings   int
	LastSeq   int64
	// Events is the full log, when Options.KeepEvents asks for it (stats,
	// E6.3).
	Events []events.Envelope
}
