package engine_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/hooks"
)

// testHook is a configurable hook for engine tests.
type testHook struct {
	id     string
	prio   int
	phases []hooks.Phase
	types  []string
	handle func(hc *hooks.Context) error
}

func (h *testHook) ID() string            { return h.id }
func (h *testHook) Phases() []hooks.Phase { return h.phases }
func (h *testHook) Priority() int         { return h.prio }
func (h *testHook) EventTypes() []string  { return h.types }
func (h *testHook) Handle(hc *hooks.Context) error {
	if h.handle == nil {
		return nil
	}
	return h.handle(hc)
}

var allPhases = []hooks.Phase{
	hooks.PhaseGameStart, hooks.PhaseInningStart, hooks.PhasePlateAppearanceStart, hooks.PhaseBeforePitch,
	hooks.PhasePitchResolved, hooks.PhaseContactMade, hooks.PhaseBallInPlay, hooks.PhaseFieldingAttempt,
	hooks.PhasePlayResolved, hooks.PhaseRunScored, hooks.PhasePlateAppearanceEnd, hooks.PhaseInningEnd,
	hooks.PhaseGameEnd,
}

func withHooks(seed uint64, hs ...hooks.Hook) engine.Setup {
	s := enginetest.RandomSetup(seed, engine.TestConstants())
	s.Hooks = hs
	return s
}

// Every phase fires in a normal game, and within a plate appearance the
// phases come in §8.1 order.
func TestEveryPhaseFiresInOrder(t *testing.T) {
	counts := map[hooks.Phase]int{}
	var seq []hooks.Phase
	rec := &testHook{id: "rec", phases: allPhases, handle: func(hc *hooks.Context) error {
		counts[hc.Phase]++
		seq = append(seq, hc.Phase)
		switch hc.Phase {
		case hooks.PhaseFieldingAttempt:
			if hc.Actors.Fielder == "" {
				return fmt.Errorf("FieldingAttempt without a fielder")
			}
		case hooks.PhaseRunScored:
			if hc.Actors.Runner == "" {
				return fmt.Errorf("RunScored without a runner")
			}
		case hooks.PhaseBeforePitch:
			if hc.Actors.Batter == "" || hc.Actors.Pitcher == "" {
				return fmt.Errorf("BeforePitch without batter and pitcher")
			}
		}
		return nil
	}}
	// A few seeds so runs, balls in play and fielders all show up.
	var diags []hooks.Diagnostic
	for seed := uint64(1); seed <= 5; seed++ {
		g, err := engine.New(withHooks(seed, rec))
		if err != nil {
			t.Fatal(err)
		}
		for {
			if _, err := g.Next(); err != nil {
				break
			}
		}
		diags = append(diags, g.Diagnostics()...)
	}
	if len(diags) > 0 {
		t.Fatalf("diagnostics: %+v", diags)
	}
	for _, ph := range allPhases {
		if counts[ph] == 0 {
			t.Errorf("%v never fired", ph)
		}
	}
	if counts[hooks.PhaseGameStart] != 5 || counts[hooks.PhaseGameEnd] != 5 {
		t.Errorf("game start/end %d/%d, want 5/5", counts[hooks.PhaseGameStart], counts[hooks.PhaseGameEnd])
	}
	// Within each plate appearance, phases never go backwards in §8.1
	// order, except that a PA has many pitches and runs score one by one.
	var pa []hooks.Phase
	for _, ph := range seq {
		switch ph {
		case hooks.PhasePlateAppearanceStart:
			pa = []hooks.Phase{ph}
		case hooks.PhasePlateAppearanceEnd:
			pa = append(pa, ph)
			checkPAOrder(t, pa)
			pa = nil
		default:
			if pa != nil {
				pa = append(pa, ph)
			}
		}
	}
}

func checkPAOrder(t *testing.T, pa []hooks.Phase) {
	t.Helper()
	for i := 1; i < len(pa); i++ {
		prev, cur := pa[i-1], pa[i]
		repeat := cur == prev && (cur == hooks.PhaseRunScored)
		// A run can score between pitches (E2b.5: a wild pitch, a steal of
		// home, a wild pickoff throw before the pitch).
		newPitch := cur == hooks.PhaseBeforePitch && (prev == hooks.PhasePitchResolved || prev == hooks.PhaseRunScored) ||
			cur == hooks.PhasePitchResolved && prev == hooks.PhaseRunScored
		if cur < prev && !newPitch || cur == prev && !repeat {
			t.Fatalf("phase order %v", pa)
		}
	}
}

// OnEvent(home_run) fires exactly once per home run, and for nothing else.
func TestOnEventFiresPerEvent(t *testing.T) {
	for seed := uint64(1); seed <= 20; seed++ {
		n := 0
		hr := &testHook{id: "hr", phases: []hooks.Phase{hooks.PhaseOnEvent}, types: []string{"home_run"},
			handle: func(hc *hooks.Context) error {
				if hc.Event == nil || hc.Event.Type != events.TypeHomeRun {
					return fmt.Errorf("called for %v", hc.Event)
				}
				n++
				return nil
			}}
		evs := enginetest.RunGame(t, withHooks(seed, hr))
		want := 0
		for _, ev := range evs {
			if ev.Type == events.TypeHomeRun {
				want++
			}
		}
		if n != want {
			t.Errorf("seed %d: hook ran %d times for %d home runs", seed, n, want)
		}
	}
}

// A hook that panics on its first call is disabled; the game finishes and
// is the same game as without it.
func TestPanickingHookIsDisabled(t *testing.T) {
	calls := 0
	bad := &testHook{id: "bad", phases: []hooks.Phase{hooks.PhaseInningStart}, handle: func(hc *hooks.Context) error {
		calls++
		hc.SetFlag("x", 1)
		panic("boom")
	}}
	g, err := engine.New(withHooks(7, bad))
	if err != nil {
		t.Fatal(err)
	}
	var evs []events.Event
	for {
		batch, err := g.Next()
		if err != nil {
			break
		}
		evs = append(evs, batch...)
	}
	if calls != 1 {
		t.Errorf("called %d times, want 1", calls)
	}
	d := g.Diagnostics()
	if len(d) != 1 || !d[0].Panic || d[0].HookID != "bad" {
		t.Errorf("diagnostics %+v", d)
	}
	if g.State().Flags != nil {
		t.Errorf("the panicking call's flag was applied: %v", g.State().Flags)
	}
	if enginetest.Hash(evs) != enginetest.Hash(enginetest.RunGame(t, withHooks(7))) {
		t.Error("the game differs from the one without the hook")
	}
}

// Writing to the state a hook gets changes nothing.
func TestHooksCantMutateState(t *testing.T) {
	vandal := &testHook{id: "vandal", phases: allPhases, handle: func(hc *hooks.Context) error {
		hc.State.Outs = 4
		hc.State.Score[0] += 10
		hc.State.Bases[0].PlayerID = "nobody"
		if len(hc.State.LineScore[0]) > 0 {
			hc.State.LineScore[0][0] = 99
		}
		return nil
	}}
	for seed := uint64(1); seed <= 10; seed++ {
		if enginetest.Hash(enginetest.RunGame(t, withHooks(seed, vandal))) != enginetest.Hash(enginetest.RunGame(t, withHooks(seed))) {
			t.Fatalf("seed %d: the hook changed the game", seed)
		}
	}
}

// Same seed and hooks, same game; and a hook that only draws from its own
// stream changes nothing (RNG isolation).
func TestHookDeterminismAndRNGIsolation(t *testing.T) {
	drawer := func() hooks.Hook {
		return &testHook{id: "drawer", phases: allPhases, handle: func(hc *hooks.Context) error {
			for range 3 {
				hc.RNG.Float64()
			}
			return nil
		}}
	}
	for seed := uint64(1); seed <= 100; seed++ {
		with := enginetest.Hash(enginetest.RunGame(t, withHooks(seed, drawer())))
		again := enginetest.Hash(enginetest.RunGame(t, withHooks(seed, drawer())))
		without := enginetest.Hash(enginetest.RunGame(t, withHooks(seed)))
		if with != again {
			t.Fatalf("seed %d: two runs with the hook differ", seed)
		}
		if with != without {
			t.Fatalf("seed %d: a hook drawing from its own stream changed the game", seed)
		}
	}
}

// A flag set by a hook is in the state from the next call on, for every
// hook, under "<hookID>/<key>".
func TestFlags(t *testing.T) {
	setter := &testHook{id: "flavor", phases: []hooks.Phase{hooks.PhaseGameStart}, handle: func(hc *hooks.Context) error {
		hc.SetFlag("count", 2)
		return nil
	}}
	var seen []any
	reader := &testHook{id: "reader", prio: 100, phases: []hooks.Phase{hooks.PhaseGameStart, hooks.PhaseInningStart},
		handle: func(hc *hooks.Context) error {
			seen = append(seen, hc.State.Flags["flavor/count"])
			return nil
		}}
	g, err := engine.New(withHooks(3, reader, setter))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // game start, then the first inning start
		if _, err := g.Next(); err != nil {
			t.Fatal(err)
		}
	}
	// The setter runs first (priority 0 < 100), so the reader sees the
	// flag already at GameStart.
	if len(seen) != 2 || seen[0] != float64(2) || seen[1] != float64(2) {
		t.Errorf("reader saw %v", seen)
	}
	if got := g.State().Flags["flavor/count"]; got != float64(2) {
		t.Errorf("State().Flags = %v", g.State().Flags)
	}
}

func TestBadHookSetsFailNew(t *testing.T) {
	dup := []hooks.Hook{
		&testHook{id: "a", phases: []hooks.Phase{hooks.PhaseGameStart}},
		&testHook{id: "a", phases: []hooks.Phase{hooks.PhaseGameEnd}},
	}
	if _, err := engine.New(withHooks(1, dup...)); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("duplicate IDs: %v", err)
	}
	if _, err := engine.New(withHooks(1, &testHook{phases: []hooks.Phase{hooks.PhaseGameStart}})); err == nil {
		t.Error("empty ID accepted")
	}
}

func BenchmarkGameTenNoopHooks(b *testing.B) {
	var hs []hooks.Hook
	for i := range 10 {
		hs = append(hs, &testHook{id: fmt.Sprintf("noop%d", i), phases: slices.Clone(allPhases)})
	}
	c := engine.TestConstants()
	for i := 0; i < b.N; i++ {
		s := enginetest.RandomSetup(uint64(i%50+1), c)
		s.Hooks = hs
		enginetest.RunGame(b, s)
	}
}
