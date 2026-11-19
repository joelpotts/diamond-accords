package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
)

// Context is what a hook gets on each call (§8.2): a read-only view of the
// game and capabilities to ask for changes. Requests are recorded during
// Handle and applied, in call order, after it returns, so a failed call
// leaves no partial effects.
type Context struct {
	Phase Phase
	// State is a copy of the game state: changing it changes nothing.
	State state.GameState
	// Event is the event that triggered an OnEvent call (a copy), or nil.
	Event *events.Event
	// Actors are the players involved here.
	Actors Actors
	// RNG is the hook's own stream ("hook:<ID>"). Drawing from it never
	// shifts another hook's or the engine's rolls.
	RNG *rand.Rand
	// Pending is the outcome this call may override (E8.4), or nil when it
	// can't: the pitch call at PitchResolved, the contact at ContactMade, the
	// ball-in-play result at FieldingAttempt. Read-only.
	Pending *Pending

	override func(OutcomeOverride) bool
	reqs     []Request
	err      error           // a request was invalid: the call fails as if Handle had returned it
	owned    func() []string // this hook's active modifier IDs (ActiveModifiers)
}

// ActiveModifiers lists the IDs of this hook's modifiers still in force,
// sorted, at the start of the call: a hook can tell when the modifiers it
// added have expired (E10.4). Requests made in this call aren't applied yet,
// so they don't show.
func (c *Context) ActiveModifiers() []string {
	if c.owned == nil {
		return nil
	}
	return c.owned()
}

// RequestKind says what a request asks for.
type RequestKind uint8

// Request kinds.
const (
	RequestFlag RequestKind = iota + 1
	RequestEmit
	RequestModifier
	RequestInterrupt
	RequestRemoveModifier
	RequestWind
)

// Request is one capability call, applied by the engine after Handle.
type Request struct {
	Kind      RequestKind
	FlagKey   string // RequestFlag: the key without the hook prefix
	FlagValue any    // RequestFlag: JSON values (float64, string, bool, nil, []any, map[string]any)
	Emit      CustomEvent
	Modifier  Modifier // RequestModifier; RequestRemoveModifier uses its ID
	Interrupt Interruption
	Wind      state.Wind // RequestWind
}

// Emit asks for a narrated custom event (E8.3).
func (c *Context) Emit(e CustomEvent) {
	c.reqs = append(c.reqs, Request{Kind: RequestEmit, Emit: e})
}

// AddModifier asks for a temporary change to an attribute or sim
// parameter (E8.2). The engine validates it when the call returns: an
// invalid modifier is dropped and reported, the call's other requests
// still apply. An empty Source becomes "hook:<ID>".
func (c *Context) AddModifier(m Modifier) {
	c.reqs = append(c.reqs, Request{Kind: RequestModifier, Modifier: m})
}

// RemoveModifier removes this hook's active modifiers with id (needed for
// UntilRemoved). Other hooks' modifiers are never touched.
func (c *Context) RemoveModifier(id string) {
	c.reqs = append(c.reqs, Request{Kind: RequestRemoveModifier, Modifier: Modifier{ID: id}})
}

// Interrupt asks for a pacing pause (E8.3).
func (c *Context) Interrupt(i Interruption) {
	c.reqs = append(c.reqs, Request{Kind: RequestInterrupt, Interrupt: i})
}

// SetWind asks to change the wind (E10.1). Only at GameStart, InningStart
// and InningEnd, so it never changes in the middle of a plate appearance;
// elsewhere the engine refuses it and reports a diagnostic. The engine
// also refuses a wind outside 0..40 mph, one that isn't calm exactly when
// under 3 mph, and any wind under a dome. When it applies, the engine
// emits a weather_report from this hook (at GameStart, after the lineups).
func (c *Context) SetWind(w state.Wind) {
	c.reqs = append(c.reqs, Request{Kind: RequestWind, Wind: w})
}

// Override asks to change the pending outcome (E8.4) and reports whether the
// engine accepted it. Unlike the other capabilities the answer is immediate,
// so a hook can act on it, but the change is only applied when Handle
// returns without an error or panic. It returns false, changing nothing,
// when the hook isn't an Overrider, overrides are off, the kind doesn't
// match the phase, the transition isn't allowed, the outcome was already
// overridden, or the hook is over its per-game limit.
func (c *Context) Override(o OutcomeOverride) bool {
	if c.override == nil {
		return false
	}
	return c.override(o)
}

// SetFlag stores a value for the rest of the game, under "<hookID>/<key>"
// in State.Flags, visible to every hook from the next call on. The value
// must be JSON: numbers, strings, bools, nil, and slices and maps of them.
// It's stored as JSON decodes it, so numbers read back as float64. An
// invalid key or value fails the whole call.
func (c *Context) SetFlag(key string, v any) {
	if c.err != nil {
		return
	}
	if key == "" {
		c.err = errors.New("SetFlag: empty key")
		return
	}
	norm, err := NormalizeJSON(v)
	if err != nil {
		c.err = fmt.Errorf("SetFlag %q: %w", key, err)
		return
	}
	c.reqs = append(c.reqs, Request{Kind: RequestFlag, FlagKey: key, FlagValue: norm})
}

// Requests are the calls recorded so far, in order: for tests that call a
// hook's Handle directly with a scripted Context (E9.3).
func (c *Context) Requests() []Request { return append([]Request(nil), c.reqs...) }

// NormalizeJSON returns v as encoding/json decodes it, so flag values are
// plain JSON values whatever Go type was passed in.
func NormalizeJSON(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("not JSON-serializable: %w", err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return out, nil
}
