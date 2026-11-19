// Package runnertest has fakes for testing the runner and its callers
// (E3.2-E3.4): a controllable clock, a recorder that is sink, publisher and
// lifecycle at once, and a scripted engine.
package runnertest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/runner"
)

// ---------------------------------------------------------------- clock

// FakeClock is a clock tests move by hand. In auto mode every timer fires
// as soon as it is armed, after moving the clock forward by its duration:
// a whole game runs instantly while Now() still adds up every wait.
type FakeClock struct {
	mu     sync.Mutex
	cond   *sync.Cond
	now    time.Time
	auto   bool
	timers []*fakeTimer
	made   int // timers created
}

// NewFakeClock starts at a fixed time.
func NewFakeClock(auto bool) *FakeClock {
	c := &FakeClock{now: time.Date(2026, 4, 1, 19, 5, 0, 0, time.UTC), auto: auto}
	c.cond = sync.NewCond(&c.mu)
	return c
}

var _ runner.Clock = (*FakeClock)(nil)

// Now returns the fake time.
func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// TimersCreated counts NewTimer calls.
func (c *FakeClock) TimersCreated() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.made
}

// NewTimer returns a timer driven by Advance (or firing at once in auto mode).
func (c *FakeClock) NewTimer(d time.Duration) runner.Timer {
	t := &fakeTimer{c: c, ch: make(chan time.Time, 1)}
	c.mu.Lock()
	c.made++
	c.mu.Unlock()
	t.Reset(d)
	return t
}

// Advance moves time forward, firing the timers that come due.
func (c *FakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.fireDue()
}

// WaitForTimer blocks until a timer is armed (the runner is waiting), or
// fails after a real-time second.
func (c *FakeClock) WaitForTimer() error {
	deadline := time.Now().Add(time.Second)
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.timers) == 0 {
		if time.Now().After(deadline) {
			return errors.New("runnertest: no timer armed within 1s")
		}
		c.mu.Unlock()
		time.Sleep(time.Millisecond) // polling test helper, not runner code
		c.mu.Lock()
	}
	return nil
}

// Pending returns the durations until each armed timer fires.
func (c *FakeClock) Pending() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []time.Duration
	for _, t := range c.timers {
		out = append(out, t.at.Sub(c.now))
	}
	return out
}

func (c *FakeClock) fireDue() {
	kept := c.timers[:0]
	for _, t := range c.timers {
		if !t.at.After(c.now) {
			t.ch <- t.at // buffered; the timer is disarmed, so it's empty
			continue
		}
		kept = append(kept, t)
	}
	c.timers = kept
}

func (c *FakeClock) disarm(t *fakeTimer) bool {
	for i, x := range c.timers {
		if x == t {
			c.timers = append(c.timers[:i], c.timers[i+1:]...)
			return true
		}
	}
	return false
}

type fakeTimer struct {
	c  *FakeClock
	ch chan time.Time
	at time.Time
}

func (t *fakeTimer) C() <-chan time.Time { return t.ch }

// Stop disarms the timer and, like Go 1.23 timers, drops an unreceived value.
func (t *fakeTimer) Stop() bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	t.drain()
	return t.c.disarm(t)
}

func (t *fakeTimer) Reset(d time.Duration) bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	t.drain()
	was := t.c.disarm(t)
	t.at = t.c.now.Add(d)
	t.c.timers = append(t.c.timers, t)
	if t.c.auto {
		t.c.now = t.at
		t.c.fireDue()
	}
	return was
}

func (t *fakeTimer) drain() {
	select {
	case <-t.ch:
	default:
	}
}

// ---------------------------------------------------------------- recorder

// Call is one recorded call.
type Call struct {
	Method string // Append, AppendFailed, Publish, Flush, MarkInProgress, Finalize, MarkFailed, MarkAborted
	Seq    int64  // for Append and Publish
}

// Recorder is an EventSink, Publisher and Lifecycle that records every
// call, in order, in one log.
type Recorder struct {
	mu        sync.Mutex
	calls     []Call
	appended  []events.Envelope
	published []events.Envelope
	results   []runner.GameResult
	// AppendErr, if set, is returned by Append for the given call number
	// (1-based); return nil to succeed.
	AppendErr func(n int) error
	appends   int
}

var (
	_ runner.EventSink = (*Recorder)(nil)
	_ runner.Publisher = (*Recorder)(nil)
	_ runner.Lifecycle = (*Recorder)(nil)
)

// Deps returns runner deps using the recorder for all three roles.
func (r *Recorder) Deps() runner.Deps {
	return runner.Deps{Sink: r, Publisher: r, Lifecycle: r}
}

func (r *Recorder) record(c Call) {
	r.mu.Lock()
	r.calls = append(r.calls, c)
	r.mu.Unlock()
}

// Append records an event (or fails per AppendErr).
func (r *Recorder) Append(_ context.Context, env events.Envelope) error {
	r.mu.Lock()
	r.appends++
	n, fail := r.appends, r.AppendErr
	r.mu.Unlock()
	if fail != nil {
		if err := fail(n); err != nil {
			r.record(Call{"AppendFailed", env.Seq})
			return err
		}
	}
	r.mu.Lock()
	r.appended = append(r.appended, env)
	r.mu.Unlock()
	r.record(Call{"Append", env.Seq})
	return nil
}

// Flush records a flush.
func (r *Recorder) Flush(context.Context) error { r.record(Call{Method: "Flush"}); return nil }

// Publish records a published event.
func (r *Recorder) Publish(env events.Envelope) {
	r.mu.Lock()
	r.published = append(r.published, env)
	r.mu.Unlock()
	r.record(Call{"Publish", env.Seq})
}

// MarkInProgress records the start.
func (r *Recorder) MarkInProgress(context.Context, string, time.Time) error {
	r.record(Call{Method: "MarkInProgress"})
	return nil
}

// Finalize records the result.
func (r *Recorder) Finalize(_ context.Context, res runner.GameResult) error {
	r.mu.Lock()
	r.results = append(r.results, res)
	r.mu.Unlock()
	r.record(Call{Method: "Finalize"})
	return nil
}

// MarkAborted records an admin abort.
func (r *Recorder) MarkAborted(context.Context, string) error {
	r.record(Call{Method: "MarkAborted"})
	return nil
}

// MarkFailed records a failure.
func (r *Recorder) MarkFailed(context.Context, string, string) error {
	r.record(Call{Method: "MarkFailed"})
	return nil
}

// Calls returns a copy of the call log.
func (r *Recorder) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Call(nil), r.calls...)
}

// Count returns how many times method was called.
func (r *Recorder) Count(method string) int {
	n := 0
	for _, c := range r.Calls() {
		if c.Method == method {
			n++
		}
	}
	return n
}

// Appended returns the stored events.
func (r *Recorder) Appended() []events.Envelope {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]events.Envelope(nil), r.appended...)
}

// Published returns the published events.
func (r *Recorder) Published() []events.Envelope {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]events.Envelope(nil), r.published...)
}

// Results returns the finalized results.
func (r *Recorder) Results() []runner.GameResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]runner.GameResult(nil), r.results...)
}

// ---------------------------------------------------------------- engine

// Script is a fake engine replaying fixed batches, then ErrGameOver (or
// Err, if set).
type Script struct {
	Batches [][]events.Event
	Err     error
	i       int
}

// Next returns the next batch.
func (s *Script) Next() ([]events.Event, error) {
	if s.i < len(s.Batches) {
		s.i++
		return s.Batches[s.i-1], nil
	}
	if s.Err != nil {
		return nil, s.Err
	}
	return nil, engine.ErrGameOver
}

// Engine adapts a script to runner.Deps.NewEngine.
func (s *Script) Engine() func(engine.Setup) (runner.Engine, error) {
	return func(engine.Setup) (runner.Engine, error) { return s, nil }
}

// Events builds envelopes of the given types, one batch each, with seqs
// from 1 and the type's catalog category and importance.
func Events(types ...events.Type) [][]events.Event {
	var out [][]events.Event
	for i, t := range types {
		info, ok := events.Lookup(t)
		if !ok {
			panic(fmt.Sprintf("runnertest: unknown type %q", t))
		}
		var ev events.Event
		if info.Reserved() {
			ev = events.Event{Type: t, Category: info.Category, Importance: info.Importance, Source: events.SourceEngine}
		} else {
			ev = events.ExampleEvent(info, 0)
		}
		ev.GameID, ev.Seq = "G", int64(i+1)
		out = append(out, []events.Event{ev})
	}
	return out
}

// FixedNarrator narrates every event as "<type> <seq>".
type FixedNarrator struct{}

// Narrate implements runner.Narrator.
func (FixedNarrator) Narrate(env events.Envelope, _ events.StateSnapshot) narration.Result {
	return narration.Result{Text: fmt.Sprintf("%s %d", env.Type, env.Seq), Tags: env.Tags}
}
