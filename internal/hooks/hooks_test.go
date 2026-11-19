package hooks_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
)

// fake is a configurable test hook.
type fake struct {
	id     string
	prio   int
	phases []hooks.Phase
	types  []string
	handle func(hc *hooks.Context) error
}

func (f *fake) ID() string            { return f.id }
func (f *fake) Phases() []hooks.Phase { return f.phases }
func (f *fake) Priority() int         { return f.prio }
func (f *fake) Handle(hc *hooks.Context) error {
	if f.handle == nil {
		return nil
	}
	return f.handle(hc)
}

// filtered adds EventTypes (only hooks with OnEvent use it).
type filtered struct{ *fake }

func (f filtered) EventTypes() []string { return f.types }

func streams() func(string) *rand.Rand {
	return func(name string) *rand.Rand { return rand.New(rand.NewPCG(1, uint64(len(name)))) }
}

// harness runs calls against a dispatcher and records applied requests.
type harness struct {
	d       *hooks.Dispatcher
	st      state.GameState
	applied map[string][]hooks.Request
}

func newHarness(t *testing.T, hs ...hooks.Hook) *harness {
	t.Helper()
	set, err := hooks.NewSet(hs)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{d: hooks.NewDispatcher(set, streams()), applied: map[string][]hooks.Request{}}
}

func (h *harness) run(ph hooks.Phase, ev *events.Event) {
	h.d.Run(hooks.Call{
		Phase: ph, Event: ev, Seq: 7,
		View: h.st.Clone,
		Apply: func(id string, reqs []hooks.Request) error {
			h.applied[id] = append(h.applied[id], reqs...)
			return nil
		},
	})
}

func TestParsePhase(t *testing.T) {
	for p := hooks.PhaseGameStart; p < hooks.PhaseOnEvent; p++ {
		got, typ, err := hooks.ParsePhase(p.String())
		if err != nil || got != p || typ != "" {
			t.Errorf("ParsePhase(%q) = %v %q %v", p.String(), got, typ, err)
		}
	}
	if p, typ, err := hooks.ParsePhase("OnEvent(home_run)"); err != nil || p != hooks.PhaseOnEvent || typ != "home_run" {
		t.Errorf("OnEvent(home_run) = %v %q %v", p, typ, err)
	}
	if _, typ, _ := hooks.ParsePhase("OnEvent(custom:flavor_event)"); typ != "custom:flavor_event" {
		t.Errorf("custom subtype = %q", typ)
	}
	for _, bad := range []string{"", "Nope", "OnEvent", "OnEvent()", "OnEvent(home_run", "onevent(x)"} {
		if _, _, err := hooks.ParsePhase(bad); err == nil {
			t.Errorf("ParsePhase(%q) accepted", bad)
		}
	}
}

func TestNewSetRejects(t *testing.T) {
	ok := func(id string) hooks.Hook { return &fake{id: id, phases: []hooks.Phase{hooks.PhaseGameStart}} }
	cases := map[string][]hooks.Hook{
		"empty ID":          {ok("")},
		"duplicate ID":      {ok("a"), ok("b"), ok("a")},
		"no phases":         {&fake{id: "a"}},
		"unknown phase":     {&fake{id: "a", phases: []hooks.Phase{99}}},
		"OnEvent no filter": {&fake{id: "a", phases: []hooks.Phase{hooks.PhaseOnEvent}}},
		"OnEvent no types":  {filtered{&fake{id: "a", phases: []hooks.Phase{hooks.PhaseOnEvent}}}},
		"unknown type":      {filtered{&fake{id: "a", phases: []hooks.Phase{hooks.PhaseOnEvent}, types: []string{"home_runn"}}}},
		"bad subtype":       {filtered{&fake{id: "a", phases: []hooks.Phase{hooks.PhaseOnEvent}, types: []string{"custom:Bad"}}}},
	}
	for name, hs := range cases {
		if _, err := hooks.NewSet(hs); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	reserved := filtered{&fake{id: "a", phases: []hooks.Phase{hooks.PhaseOnEvent}, types: []string{"weather_report", "custom:flavor_event"}}}
	if _, err := hooks.NewSet([]hooks.Hook{reserved}); err != nil {
		t.Errorf("reserved type and custom subtype: %v", err)
	}
}

// Order is (Priority, ID) whatever order the hooks are listed in.
func TestOrderIgnoresInputOrder(t *testing.T) {
	var got []string
	mk := func(id string, prio int) *fake {
		return &fake{id: id, prio: prio, phases: []hooks.Phase{hooks.PhaseBeforePitch},
			handle: func(*hooks.Context) error { got = append(got, id); return nil }}
	}
	base := []hooks.Hook{mk("b", 10), mk("a", 10), mk("z", 1), mk("c", 50), mk("aa", 10), mk("m", -5)}
	want := []string{"m", "z", "a", "aa", "b", "c"}
	r := rand.New(rand.NewPCG(3, 4))
	for range 100 {
		hs := slices.Clone(base)
		r.Shuffle(len(hs), func(i, j int) { hs[i], hs[j] = hs[j], hs[i] })
		got = nil
		newHarness(t, hs...).run(hooks.PhaseBeforePitch, nil)
		if !slices.Equal(got, want) {
			t.Fatalf("order %v, want %v", got, want)
		}
	}
}

func TestPanicDisablesAndDiscards(t *testing.T) {
	calls := 0
	bad := &fake{id: "bad", phases: []hooks.Phase{hooks.PhaseInningStart}, handle: func(hc *hooks.Context) error {
		calls++
		hc.SetFlag("x", 1)
		hc.Emit(hooks.CustomEvent{Subtype: "boom"})
		panic("kaboom")
	}}
	good := &fake{id: "good", prio: 1, phases: []hooks.Phase{hooks.PhaseInningStart}, handle: func(hc *hooks.Context) error {
		hc.SetFlag("ok", true)
		return nil
	}}
	h := newHarness(t, bad, good)
	h.run(hooks.PhaseInningStart, nil)
	h.run(hooks.PhaseInningStart, nil)
	if calls != 1 {
		t.Errorf("panicking hook called %d times, want 1", calls)
	}
	if len(h.applied["bad"]) != 0 {
		t.Errorf("requests from the panicking call applied: %v", h.applied["bad"])
	}
	if len(h.applied["good"]) != 2 {
		t.Errorf("the other hook stopped running: %v", h.applied["good"])
	}
	d := h.d.Diagnostics()
	if len(d) != 1 || !d[0].Panic || d[0].HookID != "bad" || d[0].Phase != hooks.PhaseInningStart || d[0].Seq != 7 ||
		!strings.Contains(d[0].Message, "kaboom") {
		t.Errorf("diagnostics %+v", d)
	}
	if !h.d.Disabled("bad") || h.d.Disabled("good") {
		t.Error("disabled flags wrong")
	}
}

func TestErrorDiscardsButKeepsRunning(t *testing.T) {
	calls := 0
	h := newHarness(t, &fake{id: "e", phases: []hooks.Phase{hooks.PhaseGameEnd}, handle: func(hc *hooks.Context) error {
		calls++
		hc.SetFlag("n", calls)
		if calls == 1 {
			return errors.New("not today")
		}
		return nil
	}})
	h.run(hooks.PhaseGameEnd, nil)
	h.run(hooks.PhaseGameEnd, nil)
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	reqs := h.applied["e"]
	if len(reqs) != 1 || reqs[0].FlagValue != float64(2) {
		t.Errorf("applied %+v, want only the second call's flag", reqs)
	}
	if d := h.d.Diagnostics(); len(d) != 1 || d[0].Panic {
		t.Errorf("diagnostics %+v", d)
	}
}

// Bad flag values fail the call like a returned error.
func TestSetFlagValidation(t *testing.T) {
	cases := map[string]any{"func": func() {}, "chan": make(chan int), "NaN": nanValue()}
	for name, v := range cases {
		h := newHarness(t, &fake{id: "f", phases: []hooks.Phase{hooks.PhaseGameStart}, handle: func(hc *hooks.Context) error {
			hc.SetFlag("good", 1)
			hc.SetFlag("bad", v)
			return nil
		}})
		h.run(hooks.PhaseGameStart, nil)
		if len(h.applied["f"]) != 0 || len(h.d.Diagnostics()) != 1 {
			t.Errorf("%s: applied %v, diags %v", name, h.applied["f"], h.d.Diagnostics())
		}
	}
	h := newHarness(t, &fake{id: "f", phases: []hooks.Phase{hooks.PhaseGameStart}, handle: func(hc *hooks.Context) error {
		hc.SetFlag("", 1)
		return nil
	}})
	h.run(hooks.PhaseGameStart, nil)
	if len(h.d.Diagnostics()) != 1 {
		t.Error("empty key accepted")
	}
	v, err := hooks.NormalizeJSON(map[string]any{"a": []int{1, 2}, "b": "x"})
	if err != nil || fmt.Sprint(v) != "map[a:[1 2] b:x]" {
		t.Errorf("NormalizeJSON = %v, %v", v, err)
	}
}

func nanValue() float64 {
	zero := 0.0
	return zero / zero
}

// customPayload stands in for E8.3's custom events.
type customPayload struct{ sub string }

func (customPayload) EventType() events.Type  { return events.TypeCustom }
func (c customPayload) CustomSubtype() string { return c.sub }

func TestOnEventMatching(t *testing.T) {
	var got []string
	on := func(id string, types ...string) hooks.Hook {
		return filtered{&fake{id: id, phases: []hooks.Phase{hooks.PhaseOnEvent}, types: types,
			handle: func(hc *hooks.Context) error { got = append(got, id+":"+string(hc.Event.Type)); return nil }}}
	}
	h := newHarness(t, on("hr", "home_run"), on("flavor", "custom:flavor_event"), on("anycustom", "custom"))
	hr := &events.Event{Type: events.TypeHomeRun}
	if !h.d.HasEvent(hr) {
		t.Fatal("HasEvent(home_run) = false")
	}
	h.run(hooks.PhaseOnEvent, hr)
	h.run(hooks.PhaseOnEvent, &events.Event{Type: events.TypeWalk})
	h.run(hooks.PhaseOnEvent, &events.Event{Type: events.TypeCustom, Payload: customPayload{"flavor_event"}})
	h.run(hooks.PhaseOnEvent, &events.Event{Type: events.TypeCustom, Payload: customPayload{"ability_triggered"}})
	want := []string{"hr:home_run", "anycustom:custom", "flavor:custom", "anycustom:custom"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Hooks get a copy of the state; changing it changes nothing.
func TestStateIsACopy(t *testing.T) {
	h := newHarness(t, &fake{id: "m", phases: []hooks.Phase{hooks.PhaseGameStart}, handle: func(hc *hooks.Context) error {
		hc.State.Outs = 4
		hc.State.LineScore[0][0] = 99
		hc.State.Flags["x"] = "changed"
		return nil
	}})
	h.st.LineScore = [2][]int{{1}, {2}}
	h.st.Flags = map[string]any{"x": "orig"}
	h.run(hooks.PhaseGameStart, nil)
	if h.st.Outs != 0 || h.st.LineScore[0][0] != 1 || h.st.Flags["x"] != "orig" {
		t.Errorf("state changed: %+v", h.st)
	}
}

// A hook's RNG is its own stream, created once and kept.
func TestRNGPerHook(t *testing.T) {
	var seen []*rand.Rand
	h := newHarness(t, &fake{id: "r", phases: []hooks.Phase{hooks.PhaseGameStart, hooks.PhaseGameEnd}, handle: func(hc *hooks.Context) error {
		seen = append(seen, hc.RNG)
		return nil
	}})
	h.run(hooks.PhaseGameStart, nil)
	h.run(hooks.PhaseGameEnd, nil)
	if len(seen) != 2 || seen[0] == nil || seen[0] != seen[1] {
		t.Errorf("RNGs %v", seen)
	}
}

// overrider is a hook that declares the override capability (E8.4).
type overrider struct{ *fake }

func (overrider) CanOverride() bool { return true }

// Override answers only for hooks that declare the capability, in a window
// the engine opened, and a failed call has its override discarded.
func TestOverrideCapability(t *testing.T) {
	var asked []string
	var answers = map[string]bool{}
	var discarded []string
	try := func(id string) *fake {
		return &fake{id: id, phases: []hooks.Phase{hooks.PhasePitchResolved}, handle: func(hc *hooks.Context) error {
			answers[id] = hc.Override(hooks.OutcomeOverride{Kind: hooks.OverridePitchCall, To: "called_strike"})
			if id == "b-fails" {
				return errors.New("boom")
			}
			return nil
		}}
	}
	plain := try("a-plain")
	failing := try("b-fails")
	ok := try("c-ok")
	set, err := hooks.NewSet([]hooks.Hook{plain, overrider{failing}, overrider{ok}})
	if err != nil {
		t.Fatal(err)
	}
	d := hooks.NewDispatcher(set, streams())
	if !d.HasOverrider(hooks.PhasePitchResolved) || d.HasOverrider(hooks.PhaseContactMade) {
		t.Error("HasOverrider")
	}
	run := func(window bool) {
		clear(answers)
		c := hooks.Call{
			Phase: hooks.PhasePitchResolved,
			View:  func() state.GameState { return state.GameState{} },
			Apply: func(string, []hooks.Request) error { return nil },
		}
		if window {
			c.Pending = &hooks.Pending{Kind: hooks.OverridePitchCall, Result: "ball"}
			c.Override = func(id string, o hooks.OutcomeOverride) bool {
				asked = append(asked, id)
				return true
			}
			c.Discard = func(id string) { discarded = append(discarded, id) }
		}
		d.Run(c)
	}

	run(false)
	if answers["a-plain"] || answers["b-fails"] || answers["c-ok"] || len(asked) != 0 {
		t.Errorf("outside a window: answers %v, asked %v", answers, asked)
	}

	run(true)
	if answers["a-plain"] || !answers["b-fails"] || !answers["c-ok"] {
		t.Errorf("answers %v: only the Overriders get asked", answers)
	}
	if !slices.Equal(asked, []string{"b-fails", "c-ok"}) {
		t.Errorf("engine asked %v", asked)
	}
	if !slices.Equal(discarded, []string{"b-fails"}) {
		t.Errorf("discarded %v, want only the failed call's", discarded)
	}
}
