package hooks

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
)

// Dispatcher runs a Set's hooks for one game. It owns the per-game state:
// each hook's random stream, which hooks are disabled, and diagnostics.
// Like the engine, it is not safe for concurrent use.
type Dispatcher struct {
	set      *Set
	stream   func(name string) *rand.Rand
	rngs     []*rand.Rand // per hook, created on its first call
	disabled []bool
	// overriders[ph]: some hook at ph is an Overrider (E8.4).
	overriders [numPhases]bool
	diags      []Diagnostic
}

// Call is one dispatch: where it happens and what hooks see.
type Call struct {
	Phase  Phase
	Event  *events.Event // OnEvent only
	Actors Actors
	Seq    int64 // the next event's seq, for diagnostics
	// View returns a copy of the current state. It's called once per hook,
	// so a hook sees the flags set by hooks before it.
	View func() state.GameState
	// Apply applies one hook's requests, in call order, after a successful
	// Handle. It returns an error to report (the requests stay applied).
	Apply func(hookID string, reqs []Request) error
	// Owned lists the IDs of a hook's active modifiers (Context.ActiveModifiers);
	// nil means none.
	Owned func(hookID string) []string
	// Pending, Override and Discard are set only in an override window
	// (E8.4). Override validates a request from hookID and holds it if
	// accepted; Discard drops what hookID's call held, when the call failed.
	Pending  *Pending
	Override func(hookID string, o OutcomeOverride) bool
	Discard  func(hookID string)
}

// NewDispatcher returns a dispatcher for set. stream returns a game's named
// random stream (rng.RNG.Stream).
func NewDispatcher(set *Set, stream func(name string) *rand.Rand) *Dispatcher {
	d := &Dispatcher{
		set:      set,
		stream:   stream,
		rngs:     make([]*rand.Rand, len(set.hooks)),
		disabled: make([]bool, len(set.hooks)),
	}
	for ph := range d.overriders {
		for _, i := range set.byPhase[ph] {
			d.overriders[ph] = d.overriders[ph] || canOverride(set.hooks[i])
		}
	}
	return d
}

// canOverride reports whether h declares the override capability.
func canOverride(h Hook) bool {
	o, ok := h.(Overrider)
	return ok && o.CanOverride()
}

// HasOverrider reports whether any hook at ph may override outcomes, so the
// engine opens an override window only when someone can use it.
func (d *Dispatcher) HasOverrider(ph Phase) bool { return d.overriders[ph] }

// Has reports whether any hook runs at ph, so callers can skip building a
// Call when none do.
func (d *Dispatcher) Has(ph Phase) bool { return len(d.set.byPhase[ph]) > 0 }

// HasEvent reports whether any OnEvent hook wants ev.
func (d *Dispatcher) HasEvent(ev *events.Event) bool { return d.WantsEvent(ev.Type, ev.Payload) }

// WantsEvent is HasEvent for an event's type and payload, so callers need
// not take the event's address.
func (d *Dispatcher) WantsEvent(t events.Type, p events.Payload) bool {
	if len(d.set.onEvent) == 0 {
		return false
	}
	if len(d.set.onEvent[string(t)]) > 0 {
		return true
	}
	if sp, ok := p.(Subtyped); ok {
		return len(d.set.onEvent["custom:"+sp.CustomSubtype()]) > 0
	}
	return false
}

// Run calls the hooks for c.Phase (or, for PhaseOnEvent, those that want
// c.Event) in (Priority, ID) order.
func (d *Dispatcher) Run(c Call) {
	for _, i := range d.targets(c) {
		if d.disabled[i] {
			continue
		}
		h := d.set.hooks[i]
		if d.rngs[i] == nil {
			d.rngs[i] = d.stream("hook:" + h.ID())
		}
		hc := &Context{Phase: c.Phase, State: c.View(), Actors: c.Actors, RNG: d.rngs[i]}
		if c.Owned != nil {
			id := h.ID()
			hc.owned = func() []string { return c.Owned(id) }
		}
		if c.Event != nil {
			ev := *c.Event
			hc.Event = &ev
		}
		hc.Pending = c.Pending
		if c.Override != nil && canOverride(h) {
			id := h.ID()
			hc.override = func(o OutcomeOverride) bool { return c.Override(id, o) }
		}
		panicked, err := invoke(h, hc)
		if err == nil {
			err = hc.err
		}
		if (panicked || err != nil) && c.Discard != nil {
			c.Discard(h.ID()) // an override doesn't survive a failed call
		}
		switch {
		case panicked:
			d.disabled[i] = true
			d.report(h.ID(), c, true, err.Error())
		case err != nil:
			d.report(h.ID(), c, false, err.Error())
		case len(hc.reqs) > 0:
			if aerr := c.Apply(h.ID(), hc.reqs); aerr != nil {
				d.report(h.ID(), c, false, aerr.Error())
			}
		}
	}
}

func (d *Dispatcher) targets(c Call) []int {
	if c.Phase != PhaseOnEvent {
		return d.set.byPhase[c.Phase]
	}
	byType, byKey := d.set.onEvent[string(c.Event.Type)], d.set.onEvent[EventKey(c.Event)]
	if len(byKey) == 0 || EventKey(c.Event) == string(c.Event.Type) {
		return byType
	}
	if len(byType) == 0 {
		return byKey
	}
	all := append(slices.Clone(byType), byKey...)
	slices.Sort(all) // indexes are in dispatch order
	return slices.Compact(all)
}

// invoke calls Handle, turning a panic into an error.
func invoke(h Hook, hc *Context) (panicked bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			panicked, err = true, fmt.Errorf("panic: %v", p)
		}
	}()
	return false, h.Handle(hc)
}

func (d *Dispatcher) report(id string, c Call, panicked bool, msg string) {
	dg := Diagnostic{HookID: id, Phase: c.Phase, Seq: c.Seq, Panic: panicked, Message: msg}
	if c.Event != nil {
		dg.EventType = EventKey(c.Event)
	}
	d.diags = append(d.diags, dg)
}

// Source is the source of a hook's events and modifiers: its Source() if
// it implements SourceHook, else "hook:<id>".
func (d *Dispatcher) Source(id string) string {
	for _, h := range d.set.hooks {
		if h.ID() == id {
			if sh, ok := h.(SourceHook); ok && sh.Source() != "" {
				return sh.Source()
			}
			break
		}
	}
	return "hook:" + id
}

// Report records a failure found outside a hook call, e.g. a modifier
// whose condition errored during a roll.
func (d *Dispatcher) Report(dg Diagnostic) { d.diags = append(d.diags, dg) }

// Diagnostics returns the failures so far, oldest first.
func (d *Dispatcher) Diagnostics() []Diagnostic { return slices.Clone(d.diags) }

// Disabled reports whether the hook with id panicked and is disabled.
func (d *Dispatcher) Disabled(id string) bool {
	for i, h := range d.set.hooks {
		if h.ID() == id {
			return d.disabled[i]
		}
	}
	return false
}
