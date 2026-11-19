package gameevents_test

import (
	"math"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/gameevents"
	"baseball-sim/internal/hooks"
)

// The vector math: every direction against both lines and center field.
// A tailwind is +1, a headwind −1, across 0.
func TestWindToward(t *testing.T) {
	r := math.Sqrt2 / 2
	cases := map[domain.WindDir][3]float64{ // spray −45, 0, +45
		domain.WindOutToLF:  {1, r, 0},
		domain.WindOutToCF:  {r, 1, r},
		domain.WindOutToRF:  {0, r, 1},
		domain.WindInFromLF: {-1, -r, 0},
		domain.WindInFromCF: {-r, -1, -r},
		domain.WindInFromRF: {0, -r, -1},
		domain.WindLToR:     {-r, 0, r},
		domain.WindRToL:     {r, 0, -r},
		domain.WindCalm:     {0, 0, 0},
	}
	for dir, want := range cases {
		for i, spray := range []float64{-45, 0, 45} {
			if got := dir.Toward(spray); math.Abs(got-want[i]) > 1e-12 {
				t.Errorf("%s at %v°: %v, want %v", dir, spray, got, want[i])
			}
		}
	}
}

// The story's numbers: 15 mph straight out adds 45 ft to a fly to center,
// straight in takes 45 ft off, across does nothing; grounders, calm and
// domes get nothing.
func TestCarry(t *testing.T) {
	p := gameevents.DefaultWindParams()
	out := events.Wind{Mph: 15, Dir: domain.WindOutToCF}
	cases := []struct {
		name      string
		w         events.Wind
		dome      bool
		la, spray float64
		want      float64
	}{
		{"out to center", out, false, 28, 0, 45},
		{"in from center", events.Wind{Mph: 15, Dir: domain.WindInFromCF}, false, 28, 0, -45},
		{"left to right, to center", events.Wind{Mph: 15, Dir: domain.WindLToR}, false, 28, 0, 0},
		{"a grounder", out, false, 9.9, 0, 0},
		{"a liner at 10°", out, false, 10, 0, 45},
		{"calm", events.Wind{Mph: 0, Dir: domain.WindCalm}, false, 28, 0, 0},
		{"a dome", out, true, 28, 0, 0},
	}
	for _, c := range cases {
		if got := p.Carry(c.w, c.dome, c.la, c.spray); math.Abs(got-c.want) > 0.1 {
			t.Errorf("%s: %v ft, want %v", c.name, got, c.want)
		}
	}
}

// windGame is a random game with a fixed wind from the start (and the
// wind hook built from its spec), debug modifiers on.
func windGame(t testing.TB, seed uint64, w state.Wind, extra ...hooks.Hook) engine.Setup {
	t.Helper()
	s := enginetest.RandomSetup(seed, constants(t))
	s.Rules.DebugModifiers = true
	s.Park = domain.Park{Name: "Open Field", HRFactor: 1, HitFactor: 1} // never a dome: the wind must blow
	m, err := hooks.NewManifest([]hooks.Spec{gameevents.WindSpec(gameevents.DefaultWindParams())})
	if err != nil {
		t.Fatal(err)
	}
	hs, err := hooks.BuildAll(m, hooks.BuildEnv{})
	if err != nil {
		t.Fatal(err)
	}
	s.Hooks = append(append(hs, setWind{id: "fixed", phase: hooks.PhaseGameStart, wind: w}), extra...)
	return s
}

// carryOn is the wind modifier a ball in play's debug payload lists, if any.
func carryOn(ev events.Event) (float64, bool) {
	if ev.Debug == nil {
		return 0, false
	}
	for _, m := range ev.Debug.Modifiers {
		if m.Source == gameevents.WindSource && m.Attr == gameevents.CarryParam {
			return m.Amount, true
		}
	}
	return 0, false
}

// checkCarry: every ball in the air gets the carry of the wind at that
// moment, with source wind and the wind_active tag; grounders get none.
func checkCarry(t *testing.T, evs []events.Event) (carried int) {
	t.Helper()
	p := gameevents.DefaultWindParams()
	for _, ev := range evs {
		b, ok := ev.Payload.(events.BallInPlay)
		if !ok {
			continue
		}
		want := p.Carry(*ev.State.Wind, false, b.LaunchAngle, b.Spray)
		got, has := carryOn(ev)
		switch {
		case want == 0 && has:
			t.Fatalf("seq %d: %.1f° %s got %v ft of wind", ev.Seq, b.LaunchAngle, b.HitType, got)
		case want != 0 && (!has || math.Abs(got-want) > 1e-9 || !slices.Contains(ev.Tags, "wind_active")):
			t.Fatalf("seq %d: carry %v (listed %v), want %v; tags %v", ev.Seq, got, has, want, ev.Tags)
		case want != 0:
			carried++
		}
	}
	return carried
}

func TestWindHookInGames(t *testing.T) {
	carried := 0
	for seed := uint64(1); seed <= 20; seed++ {
		evs, d := play(t, windGame(t, seed, state.Wind{Mph: 15, Dir: domain.WindOutToRF}))
		if len(d) > 0 {
			t.Fatalf("seed %d: %+v", seed, d)
		}
		carried += checkCarry(t, evs)
	}
	if carried == 0 {
		t.Fatal("no ball got any carry")
	}
}

// Under a dome the wind is calm: no modifiers at all.
func TestNoWindUnderADome(t *testing.T) {
	dome := domain.Park{Name: "The Greenhouse", HRFactor: 1, HitFactor: 1, Dome: true}
	for seed := uint64(1); seed <= 10; seed++ {
		s := windGame(t, seed, state.Calm)
		s.Park = dome
		evs, _ := play(t, s)
		for _, ev := range evs {
			if _, has := carryOn(ev); has || slices.Contains(ev.Tags, "wind_active") {
				t.Fatalf("seed %d: wind under a dome on %s", seed, ev.Type)
			}
		}
	}
}

// shiftAt changes the wind at the start of one inning.
type shiftAt struct {
	inning int
	wind   state.Wind
}

func (shiftAt) ID() string            { return "shift" }
func (shiftAt) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseInningStart} }
func (shiftAt) Priority() int         { return 50 }
func (shiftAt) Version() string       { return "1" }
func (h shiftAt) Handle(hc *hooks.Context) error {
	if hc.State.Inning == h.inning && hc.State.Half == state.Top {
		hc.SetWind(h.wind)
	}
	return nil
}

// After a mid-game wind change, the next balls carry with the new wind.
func TestWindShiftCarries(t *testing.T) {
	in := state.Wind{Mph: 20, Dir: domain.WindInFromCF}
	before, after := 0, 0
	for seed := uint64(1); seed <= 20; seed++ {
		evs, d := play(t, windGame(t, seed, state.Wind{Mph: 15, Dir: domain.WindOutToCF}, shiftAt{inning: 5, wind: in}))
		if len(d) > 0 {
			t.Fatalf("seed %d: %+v", seed, d)
		}
		checkCarry(t, evs) // each ball against the state's wind at that moment
		for _, ev := range evs {
			c, ok := carryOn(ev)
			switch {
			case !ok:
			case ev.State.Inning < 5 && c > 0, ev.State.Inning >= 5 && c < 0:
				if ev.State.Inning < 5 {
					before++
				} else {
					after++
				}
			case ev.State.Inning >= 5 || c < 0:
				// a crosswind-ish spray can go either way, but center-ish balls can't
				b := ev.Payload.(events.BallInPlay)
				if math.Abs(b.Spray) < 40 {
					t.Fatalf("seed %d inning %d: carry %v at spray %v", seed, ev.State.Inning, c, b.Spray)
				}
			}
		}
	}
	if before == 0 || after == 0 {
		t.Fatalf("%d balls helped before the shift, %d knocked down after", before, after)
	}
}

// The wind draws no random numbers: in a calm game the hook changes
// nothing at all.
func TestCalmWindChangesNothing(t *testing.T) {
	for seed := uint64(1); seed <= 30; seed++ {
		with := enginetest.RunGame(t, windGame(t, seed, state.Calm))
		s := enginetest.RandomSetup(seed, constants(t))
		s.Rules.DebugModifiers = true
		s.Park = domain.Park{Name: "Open Field", HRFactor: 1, HitFactor: 1}
		s.Hooks = []hooks.Hook{setWind{id: "fixed", phase: hooks.PhaseGameStart, wind: state.Calm}}
		if enginetest.Hash(with) != enginetest.Hash(enginetest.RunGame(t, s)) {
			t.Fatalf("seed %d: a calm wind changed the game", seed)
		}
	}
}

// 5,000 games each (same seeds, open park): 15 mph out to center hits
// more home runs than calm, 15 mph in from center fewer.
func TestWindMovesHomeRuns(t *testing.T) {
	if testing.Short() {
		t.Skip("15,000 games")
	}
	const games = 5000
	rate := func(w state.Wind) float64 {
		hr, pa := 0, 0
		for seed := uint64(1); seed <= games; seed++ {
			for _, ev := range enginetest.RunGame(t, windGame(t, seed, w)) {
				switch ev.Type {
				case events.TypeHomeRun:
					hr++
					pa++
				case events.TypeHit, events.TypeOut, events.TypeStrikeout, events.TypeWalk, events.TypeHitByPitch,
					events.TypeSacrifice, events.TypeError:
					pa++
				}
			}
		}
		return float64(hr) / float64(pa)
	}
	calm := rate(state.Calm)
	out := rate(state.Wind{Mph: 15, Dir: domain.WindOutToCF})
	in := rate(state.Wind{Mph: 15, Dir: domain.WindInFromCF})
	t.Logf("HR/PA: calm %.2f%%, 15 mph out to center %.2f%% (%+.2f), in from center %.2f%% (%+.2f)",
		100*calm, 100*out, 100*(out-calm), 100*in, 100*(in-calm))
	// Over ~380,000 PA the standard error of a rate near 3% is about 0.03
	// points, so a 0.3-point gap is far beyond noise.
	if out < calm+0.003 || in > calm-0.003 {
		t.Errorf("HR/PA calm %.4f, out %.4f, in %.4f", calm, out, in)
	}
}
