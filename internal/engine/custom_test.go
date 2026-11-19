package engine_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/stats"
)

func playAll(t *testing.T, s engine.Setup) (*engine.Game, []events.Event) {
	t.Helper()
	g, err := engine.New(s)
	if err != nil {
		t.Fatal(err)
	}
	var evs []events.Event
	for {
		batch, err := g.Next()
		if err != nil {
			return g, evs
		}
		evs = append(evs, batch...)
	}
}

func customs(evs []events.Event) []events.Event {
	var out []events.Event
	for _, ev := range evs {
		if ev.Type == events.TypeCustom {
			out = append(out, ev)
		}
	}
	return out
}

// A hook that emits at a plate appearance's start: one custom event, just
// before plate_appearance_start, with the hook's source, the next seq and
// the previous event's state.
func TestEmitPlacementAndShape(t *testing.T) {
	once := false
	h := &testHook{id: "crowd", phases: []hooks.Phase{hooks.PhasePlateAppearanceStart}, handle: func(hc *hooks.Context) error {
		if !once {
			once = true
			hc.Emit(hooks.CustomEvent{Subtype: "crowd_frenzy", Importance: 2, Tags: []string{"loud"},
				Payload: map[string]any{"decibels": 120}})
		}
		return nil
	}}
	_, evs := playAll(t, withHooks(6, h))
	for i, ev := range evs {
		if ev.Seq != int64(i+1) {
			t.Fatalf("seq %d at %d", ev.Seq, i)
		}
	}
	cs := customs(evs)
	if len(cs) != 1 {
		t.Fatalf("%d custom events", len(cs))
	}
	c := cs[0]
	i := int(c.Seq - 1)
	if evs[i+1].Type != events.TypePlateAppearanceStart {
		t.Errorf("custom event followed by %s, want plate_appearance_start", evs[i+1].Type)
	}
	p := c.Payload.(events.Custom)
	if c.Source != "hook:crowd" || c.Category != events.CategoryCustom || c.Importance != 2 || p.Subtype != "crowd_frenzy" ||
		p.Fields["decibels"] != float64(120) || !reflect.DeepEqual(c.Tags, []string{"loud"}) {
		t.Errorf("custom event %+v", c)
	}
	if c.State != evs[i-1].State {
		t.Errorf("state changed: %+v vs %+v", c.State, evs[i-1].State)
	}
	// It survives the JSON round trip storage and replays use.
	back, err := events.Decode(mustJSON(t, c))
	if err != nil || !reflect.DeepEqual(back.Payload, c.Payload) {
		t.Errorf("round trip: %v %+v", err, back.Payload)
	}
}

func mustJSON(t *testing.T, ev events.Event) []byte {
	t.Helper()
	b := enginetest.Encode([]events.Event{ev})
	return []byte(strings.TrimSpace(string(b)))
}

// At most maxEmitsPerInvocation (8) per call; the rest are dropped and
// reported.
func TestEmitCap(t *testing.T) {
	done := false
	h := &testHook{id: "spam", phases: []hooks.Phase{hooks.PhaseGameStart}, handle: func(hc *hooks.Context) error {
		if done {
			return nil
		}
		done = true
		for i := range 20 {
			hc.Emit(hooks.CustomEvent{Subtype: "delay", Payload: map[string]any{"n": i}})
		}
		return nil
	}}
	g, evs := playAll(t, withHooks(2, h))
	cs := customs(evs)
	if len(cs) != 8 || cs[0].Payload.(events.Custom).Fields["n"] != float64(0) || cs[7].Payload.(events.Custom).Fields["n"] != float64(7) {
		t.Fatalf("%d custom events (want the first 8)", len(cs))
	}
	if d := g.Diagnostics(); len(d) != 1 || !strings.Contains(d[0].Message, "12 custom events") {
		t.Errorf("diagnostics %+v", d)
	}
}

// Two hooks that answer each other's custom events stop at depth 3.
func TestCustomEventDepthLimit(t *testing.T) {
	ping := &testHook{id: "ping", phases: []hooks.Phase{hooks.PhaseGameStart, hooks.PhaseOnEvent}, types: []string{"custom:pong_ball"},
		handle: func(hc *hooks.Context) error {
			if hc.Phase == hooks.PhaseGameStart || hc.Event != nil {
				hc.Emit(hooks.CustomEvent{Subtype: "ping_ball"})
			}
			return nil
		}}
	pong := &testHook{id: "pong", phases: []hooks.Phase{hooks.PhaseOnEvent}, types: []string{"custom:ping_ball"},
		handle: func(hc *hooks.Context) error {
			hc.Emit(hooks.CustomEvent{Subtype: "pong_ball"})
			return nil
		}}
	g, evs := playAll(t, withHooks(3, ping, pong))
	var subs []string
	for _, c := range customs(evs) {
		subs = append(subs, c.Payload.(events.Custom).Subtype)
	}
	// ping (depth 1) → pong (2) → ping (3) → pong (4, its hooks skipped).
	if got := strings.Join(subs, ","); got != "ping_ball,pong_ball,ping_ball,pong_ball" {
		t.Errorf("chain %s", got)
	}
	if evs[len(evs)-1].Type != events.TypeGameEnd {
		t.Error("the game didn't finish")
	}
	d := g.Diagnostics()
	if len(d) != 1 || d[0].EventType != "custom:pong_ball" || !strings.Contains(d[0].Message, "depth 4") {
		t.Errorf("diagnostics %+v", d)
	}
}

// Interrupt: a delay event, state unchanged, subtype delay unless named.
func TestInterruptDelay(t *testing.T) {
	done := false
	h := &testHook{id: "lights", phases: []hooks.Phase{hooks.PhaseInningEnd}, handle: func(hc *hooks.Context) error {
		if !done {
			done = true
			hc.Interrupt(hooks.Interruption{DelayMs: 20000, Reason: "power"})
			hc.Interrupt(hooks.Interruption{DelayMs: 8000, Subtype: "flavor_event", NarrationKey: "flavor.escaped_specimen",
				Importance: 2, Payload: map[string]any{"eventId": "escaped_specimen"}})
		}
		return nil
	}}
	_, evs := playAll(t, withHooks(4, h))
	cs := customs(evs)
	if len(cs) != 2 {
		t.Fatalf("%d custom events", len(cs))
	}
	a, b := cs[0].Payload.(events.Custom), cs[1].Payload.(events.Custom)
	if a.Subtype != "delay" || a.DelayMs != 20000 || a.DisplayMs() != 20000 || a.Fields["reason"] != "power" || cs[0].Importance != 1 {
		t.Errorf("delay %+v", cs[0])
	}
	if b.Subtype != "flavor_event" || b.DelayMs != 8000 || b.NarrationKey != "flavor.escaped_specimen" || cs[1].Importance != 2 {
		t.Errorf("flavor delay %+v", cs[1])
	}
	// A delay changes nothing: it carries the previous event's state.
	if cs[0].State != evs[cs[0].Seq-2].State || cs[1].State != cs[0].State {
		t.Error("a delay changed the state")
	}
}

// Invalid custom events are dropped and reported; the call's other
// requests still apply.
func TestInvalidCustomEvents(t *testing.T) {
	big := strings.Repeat("x", 3000)
	done := false
	h := &testHook{id: "bad", phases: []hooks.Phase{hooks.PhaseGameStart}, handle: func(hc *hooks.Context) error {
		if done {
			return nil
		}
		done = true
		hc.Emit(hooks.CustomEvent{Subtype: "Bad-Subtype"})
		hc.Emit(hooks.CustomEvent{Subtype: "too_big", Payload: map[string]any{"blob": big}})
		hc.Emit(hooks.CustomEvent{Subtype: "clash", Payload: map[string]any{"subtype": "x"}})
		hc.Emit(hooks.CustomEvent{Subtype: "loud", Importance: 5})
		hc.Interrupt(hooks.Interruption{DelayMs: 0})
		hc.Emit(hooks.CustomEvent{Subtype: "fine"})
		hc.SetFlag("ok", true)
		return nil
	}}
	g, evs := playAll(t, withHooks(5, h))
	cs := customs(evs)
	if len(cs) != 1 || cs[0].Payload.(events.Custom).Subtype != "fine" {
		t.Errorf("custom events %v", cs)
	}
	d := g.Diagnostics()
	if len(d) != 1 {
		t.Fatalf("diagnostics %+v", d)
	}
	for _, want := range []string{"Bad-Subtype", "too_big", "reserved", "importance 5", "delay 0"} {
		if !strings.Contains(d[0].Message, want) {
			t.Errorf("diagnostic doesn't mention %q: %s", want, d[0].Message)
		}
	}
	if g.State().Flags["bad/ok"] != true {
		t.Error("the call's flag wasn't applied")
	}
}

// A call that fails emits nothing; a SourceHook names the source.
func TestEmitAtomicityAndSource(t *testing.T) {
	failing := &testHook{id: "fails", phases: []hooks.Phase{hooks.PhaseGameStart}, handle: func(hc *hooks.Context) error {
		hc.Emit(hooks.CustomEvent{Subtype: "delay"})
		return fmt.Errorf("no")
	}}
	panicking := &testHook{id: "panics", phases: []hooks.Phase{hooks.PhaseGameStart}, handle: func(hc *hooks.Context) error {
		hc.Emit(hooks.CustomEvent{Subtype: "delay"})
		panic("boom")
	}}
	_, evs := playAll(t, withHooks(1, failing, panicking))
	if len(customs(evs)) != 0 {
		t.Error("a failed call emitted")
	}
	_, evs = playAll(t, withHooks(1, sourced{&testHook{id: "ability:clutch_gene:p_1", phases: []hooks.Phase{hooks.PhaseGameStart},
		handle: func(hc *hooks.Context) error {
			hc.Emit(hooks.CustomEvent{Subtype: "ability_triggered"})
			return nil
		}}}))
	if cs := customs(evs); len(cs) != 1 || cs[0].Source != "ability:clutch_gene" {
		t.Errorf("source %v", cs)
	}
}

type sourced struct{ *testHook }

func (sourced) Source() string { return "ability:clutch_gene" }

// Same seed and emitting hooks, same game; and box scores ignore custom
// events.
func TestCustomDeterminismAndStats(t *testing.T) {
	mk := func() hooks.Hook {
		return &testHook{id: "chatty", phases: []hooks.Phase{hooks.PhaseOnEvent}, types: []string{"home_run", "strikeout"},
			handle: func(hc *hooks.Context) error {
				hc.Emit(hooks.CustomEvent{Subtype: "crowd_frenzy", Payload: map[string]any{"after": string(hc.Event.Type)}})
				return nil
			}}
	}
	for seed := uint64(1); seed <= 100; seed++ {
		a := enginetest.RunGame(t, withHooks(seed, mk()))
		if enginetest.Hash(a) != enginetest.Hash(enginetest.RunGame(t, withHooks(seed, mk()))) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
		if seed > 10 {
			continue
		}
		plain := enginetest.RunGame(t, withHooks(seed))
		if len(customs(a)) == 0 {
			continue
		}
		withBox, err := stats.FromEvents(a)
		if err != nil {
			t.Fatal(err)
		}
		plainBox, err := stats.FromEvents(plain)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(withBox, plainBox) {
			t.Fatalf("seed %d: custom events changed the box score", seed)
		}
	}
}
