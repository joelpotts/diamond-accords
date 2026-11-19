package hooks

import (
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/mods"
)

// Hook extends a game: abilities, the wind and flavor events (D6, §8.2).
// The engine calls Handle at each phase the hook asks for. A hook never
// changes the game directly: it asks through its Context, and the engine
// applies the requests once Handle returns.
type Hook interface {
	// ID is unique within a game, e.g. "weather" or
	// "ability:clutch_gene:p_1042". It also names the hook's random stream
	// ("hook:<ID>") and prefixes its flags ("<ID>/<key>").
	ID() string
	// Phases are where the hook runs. PhaseOnEvent needs EventFilter.
	Phases() []Phase
	// Priority orders hooks within a phase: lower runs first, and ties go
	// by ID, so the order never depends on how hooks were listed.
	Priority() int
	// Handle runs the hook. An error discards this call's requests (the
	// hook keeps running later); a panic discards them and disables the
	// hook for the rest of the game.
	Handle(hc *Context) error
}

// SourceHook is implemented by hooks that name their own source for the
// events and modifiers they add, e.g. "ability:clutch_gene". Without it the
// source is "hook:<ID>".
type SourceHook interface {
	Source() string
}

// EventFilter is implemented by hooks with PhaseOnEvent: the event types
// they want, e.g. "home_run", or "custom:<subtype>" for one custom
// subtype.
type EventFilter interface {
	EventTypes() []string
}

// Actors are the players involved where a hook runs. An empty ID means
// nobody in that role.
type Actors struct {
	Batter  domain.PlayerID
	Pitcher domain.PlayerID
	Fielder domain.PlayerID // FieldingAttempt and fielding events
	Runner  domain.PlayerID // RunScored and running events
	Batting int             // the team at bat: state.Away or state.Home
}

// Diagnostic records a hook that failed. The engine does no I/O, so it
// collects these (engine.Game.Diagnostics) and the runner logs them.
type Diagnostic struct {
	HookID    string
	Phase     Phase
	EventType string // the event that triggered an OnEvent call
	Seq       int64  // the next event's seq when it happened
	Panic     bool   // the hook panicked and is disabled
	// ModifierID is set when one of the hook's modifiers failed: its
	// condition errored when evaluated (E8.2). Phase is then the last phase
	// dispatched before the roll.
	ModifierID string
	Message    string
}

// CustomEvent asks the engine to emit a narrated custom event (§7.2,
// E8.3): type custom, category custom, the hook's source, the state after
// the previous event. Payload holds the subtype's own fields: JSON values,
// at most 2 KB, none named subtype, narrationKey, delayMs or displayMsHint.
type CustomEvent struct {
	Subtype       string // ^[a-z][a-z0-9_]{1,40}$
	Payload       map[string]any
	Importance    int    // 0-3
	NarrationKey  string // tried before custom.<subtype>
	DisplayMsHint int    // display time asked for, ms at pace 1; 0: the runner's default
	Tags          []string
}

// Modifier is a temporary change to an attribute or sim parameter (§8.3,
// E8.2). See package mods.
type Modifier = mods.Modifier

// Interruption asks for a pause in play (E8.3), narrated as a custom event
// that stays on screen for DelayMs (at pace 1). The only kind is a delay:
// it never changes the state or ends the game.
type Interruption struct {
	DelayMs      int    // more than 0
	Reason       string // for logs and analysis; in the payload as "reason"
	Subtype      string // default "delay", e.g. "flavor_event"
	Payload      map[string]any
	Importance   int // 0-3; 0 means 1
	NarrationKey string
	Tags         []string // on the event, like CustomEvent.Tags
}

// OverrideKind says which pending outcome an override changes (E8.4).
type OverrideKind uint8

// Override kinds. The phase must match: PitchCall at PitchResolved,
// ContactResult at ContactMade, BipResult at FieldingAttempt.
const (
	OverridePitchCall OverrideKind = iota + 1
	OverrideContactResult
	OverrideBipResult
)

// String is the kind's name.
func (k OverrideKind) String() string {
	switch k {
	case OverridePitchCall:
		return "PitchCall"
	case OverrideContactResult:
		return "ContactResult"
	case OverrideBipResult:
		return "BipResult"
	}
	return fmt.Sprintf("OverrideKind(%d)", uint8(k))
}

// OutcomeOverride asks to change a pending outcome (E8.4). To names the new
// result: "ball" or "called_strike" for a PitchCall, "foul" for a
// ContactResult, "single", "double", "triple" or "out" for a BipResult.
// Reason is for logs and analysis; NarrationKey is tried before the usual
// narration for the replaced outcome.
type OutcomeOverride struct {
	Kind         OverrideKind
	To           string
	Reason       string
	NarrationKey string
}

// Overrider is implemented by hooks that may use Context.Override (E8.4).
// For every other hook, and for one whose CanOverride is false, Override
// returns false and does nothing.
type Overrider interface {
	CanOverride() bool
}

// Pending is the outcome an override window offers (Context.Pending): its
// kind and its current result, in the words OutcomeOverride.To uses plus
// "in_play" and "home_run".
type Pending struct {
	Kind   OverrideKind
	Result string
}
