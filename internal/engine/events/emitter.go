package events

import (
	"fmt"
	"slices"
)

// Emitter turns the engine's payloads into envelopes. It numbers events,
// fills category and importance from the Catalog, and attaches the state
// snapshot taken at emit time. One Emitter per game; not goroutine-safe
// (a game runs on one goroutine).
type Emitter struct {
	gameID  string
	nextSeq int64
	snap    func() StateSnapshot
	simTime func() SimTime
	prev    StateSnapshot // state after the previous event
	buf     []Event
}

// NewEmitter returns an emitter for gameID. snap and simTime read the
// engine's current state; they are called once per Emit.
func NewEmitter(gameID string, snap func() StateSnapshot, simTime func() SimTime) *Emitter {
	return &Emitter{gameID: gameID, nextSeq: 1, snap: snap, simTime: simTime}
}

// EmitOpt changes one emitted event.
type EmitOpt func(*Event)

// WithSource sets the source, e.g. "hook:crowd_roar" or "ability:moonshot".
func WithSource(source string) EmitOpt { return func(e *Event) { e.Source = source } }

// WithImportance overrides the computed importance (custom events).
func WithImportance(imp int) EmitOpt { return func(e *Event) { e.Importance = imp } }

// WithDebug attaches debugging output (E8.2).
func WithDebug(d *Debug) EmitOpt { return func(e *Event) { e.Debug = d } }

// WithState sets the state snapshot instead of taking one: custom events
// carry the state after the previous event, since they change nothing
// (E8.3).
func WithState(s StateSnapshot) EmitOpt { return func(e *Event) { e.State = s } }

// WithSortedTags sets the tags to a sorted, duplicate-free slice the
// caller won't change afterwards, without copying it. Tags the event
// already has are merged (and then copied).
func WithSortedTags(tags []string) EmitOpt {
	return func(e *Event) {
		if len(e.Tags) == 0 {
			e.Tags = tags
			return
		}
		e.Tags = append(slices.Clone(e.Tags), tags...)
	}
}

// WithTags adds tags. The emitter sorts and deduplicates them.
func WithTags(tags ...string) EmitOpt {
	return func(e *Event) { e.Tags = append(e.Tags, tags...) }
}

// Emit records an event for payload p and returns it. Call it after the
// state change the event describes: the snapshot is taken now and is the
// state after the event. It panics for a payload type missing from the
// Catalog, which is a programming error.
func (e *Emitter) Emit(p Payload, opts ...EmitOpt) Event {
	info, ok := Lookup(p.EventType())
	if !ok || info.Reserved() {
		panic(fmt.Sprintf("events: emit of unregistered type %q", p.EventType()))
	}
	ev := Event{
		GameID:   e.gameID,
		Seq:      e.nextSeq,
		Type:     info.Type,
		Category: info.Category,
		SimTime:  e.simTime(),
		Payload:  p,
		State:    e.snap(),
		Source:   SourceEngine,
	}
	ev.Importance = Importance(ev, e.prev)
	for _, opt := range opts {
		opt(&ev)
	}
	if len(ev.Tags) > 1 && !sortedUnique(ev.Tags) {
		// A new slice: the given one may be shared (WithSortedTags).
		ev.Tags = slices.Compact(slices.Sorted(slices.Values(ev.Tags)))
	}
	e.nextSeq++
	e.prev = ev.State
	e.buf = append(e.buf, ev)
	return ev
}

// Drain returns the events emitted since the last Drain (one engine beat)
// and empties the buffer.
func (e *Emitter) Drain() []Event {
	out := e.buf
	e.buf = nil
	return out
}

// Last is the most recently emitted event, valid until the next Emit or
// Drain. It lets the engine look at an event without copying it.
func (e *Emitter) Last() *Event { return &e.buf[len(e.buf)-1] }

// PrevState is the state after the last event emitted, and false before
// the first.
func (e *Emitter) PrevState() (StateSnapshot, bool) { return e.prev, e.nextSeq > 1 }

// NextSeq is the seq the next event will get.
func (e *Emitter) NextSeq() int64 { return e.nextSeq }

// sortedUnique reports whether tags are sorted with no duplicates.
func sortedUnique(tags []string) bool {
	for i := 1; i < len(tags); i++ {
		if tags[i] <= tags[i-1] {
			return false
		}
	}
	return true
}
