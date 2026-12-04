package engine_test

import (
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/bip"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
)

// ovHook is a hook that declares the override capability (E8.4).
type ovHook struct{ testHook }

func (*ovHook) CanOverride() bool { return true }

// ovScript is scripted pitches and plays, plus the table resolver's rebuild
// of a play (OutcomeReplacer), so BipResult overrides have real rules behind
// them.
type ovScript struct {
	*enginetest.Scripted
	r *bip.TableResolver
}

func (s ovScript) ReplaceOutcome(v engine.PlayView, cur engine.PlayOutcome, to string, fielder domain.PlayerID, st engine.Streams) (engine.PlayOutcome, error) {
	return s.r.ReplaceOutcome(v, cur, to, fielder, st)
}

func newOvSetup(c engine.Constants, pitches []engine.PitchOutcome, plays []engine.PlayOutcome, hs ...hooks.Hook) engine.Setup {
	sc := &enginetest.Scripted{Pitches: pitches, Plays: plays, Fallback: enginetest.Stub{}}
	script := ovScript{Scripted: sc, r: bip.NewTableResolver(c.BIP)}
	s := enginetest.Setup(1, c, script, script)
	s.Hooks = hs
	return s
}

// defender is the home team's player at pos (the home team fields in the
// top of the first).
func defender(s engine.Setup, pos domain.Position) domain.PlayerID {
	for _, slot := range s.Home.Lineup() {
		if slot.Position == pos {
			return slot.PlayerID
		}
	}
	panic("no player at " + pos.String())
}

func withHookConsts(c engine.Constants, f func(h *engine.HookConstants)) engine.Constants {
	f(&c.Hooks)
	return c
}

func pitchList(rs ...events.PitchResult) []engine.PitchOutcome {
	var out []engine.PitchOutcome
	for _, r := range rs {
		out = append(out, enginetest.Pitch(r))
	}
	return out
}

func ofType(evs []events.Event, t events.Type) []events.Event {
	var out []events.Event
	for _, ev := range evs {
		if ev.Type == t {
			out = append(out, ev)
		}
	}
	return out
}

// after is the state at the next plate appearance's start: the outcome
// events carry the state before their runner moves are applied.
func after(t *testing.T, evs []events.Event, seq int64) events.StateSnapshot {
	t.Helper()
	for _, ev := range evs {
		if ev.Seq > seq && ev.Type == events.TypePlateAppearanceStart {
			return ev.State
		}
	}
	t.Fatalf("no plate appearance after seq %d", seq)
	return events.StateSnapshot{}
}

func hasTag(ev events.Event, tag string) bool { return slices.Contains(ev.Tags, tag) }

// pitchCaller, once, turns a ball thrown on count (balls, strikes) into a called
// strike, recording what each Override call answered.
func pitchCaller(id string, prio int, balls, strikes int, answers *[]bool) *ovHook {
	done := false // once: the rest of the game is left to the stub
	return &ovHook{testHook{id: id, prio: prio, phases: []hooks.Phase{hooks.PhasePitchResolved}, handle: func(hc *hooks.Context) error {
		if done || hc.Pending == nil || hc.Pending.Result != "ball" || hc.State.Balls != balls || hc.State.Strikes != strikes {
			return nil
		}
		done = true
		ok := hc.Override(hooks.OutcomeOverride{Kind: hooks.OverridePitchCall, To: "called_strike", Reason: "framing"})
		if answers != nil {
			*answers = append(*answers, ok)
		}
		return nil
	}}}
}

func TestOverrideNotAnOverrider(t *testing.T) {
	var got []bool
	h := &testHook{id: "plain", phases: []hooks.Phase{hooks.PhasePitchResolved, hooks.PhaseContactMade, hooks.PhaseFieldingAttempt}, handle: func(hc *hooks.Context) error {
		got = append(got, hc.Override(hooks.OutcomeOverride{Kind: hooks.OverridePitchCall, To: "called_strike"}),
			hc.Override(hooks.OutcomeOverride{Kind: hooks.OverrideBipResult, To: "out"}))
		return nil
	}}
	_, with := playAll(t, withHooks(5, h))
	_, without := playAll(t, withHooks(5))
	if len(got) == 0 || slices.Contains(got, true) {
		t.Fatalf("a hook that isn't an Overrider got %v, want only false", got)
	}
	if enginetest.Hash(with) != enginetest.Hash(without) {
		t.Error("the game changed")
	}
}

func TestOverridePitchCallOnThreeOne(t *testing.T) {
	c := engine.TestConstants()
	var ans []bool
	// ball, ball, ball, strike: 3-1; the fifth pitch, a ball, becomes a
	// strike; the sixth is a swinging strike: strike three.
	ps := pitchList(events.ResultBall, events.ResultBall, events.ResultBall, events.ResultCalledStrike, events.ResultBall, events.ResultSwingingStrike)
	g, evs := playAll(t, newOvSetup(c, ps, nil, pitchCaller("ump", 0, 3, 1, &ans)))
	if !slices.Equal(ans, []bool{true}) {
		t.Fatalf("answers %v, want [true]", ans)
	}
	p := ofType(evs, events.TypePitch)[4]
	pl := p.Payload.(events.Pitch)
	if pl.Result != events.ResultCalledStrike || pl.CountBefore != (events.Count{Balls: 3, Strikes: 1}) || pl.CountAfter != (events.Count{Balls: 3, Strikes: 2}) {
		t.Errorf("pitch %+v, want a called strike, 3-1 to 3-2", pl)
	}
	if pl.OverriddenBy != "hook:ump" || pl.OverriddenFrom != "ball" || !hasTag(p, "overridden") {
		t.Errorf("pitch trace by %q from %q tags %v", pl.OverriddenBy, pl.OverriddenFrom, p.Tags)
	}
	if p.State.Balls != 3 || p.State.Strikes != 2 {
		t.Errorf("state after the pitch %+v, want 3-2", p.State)
	}
	if k := ofType(evs, events.TypeStrikeout); len(k) == 0 || k[0].State.Balls != 3 {
		t.Errorf("want a strikeout on a full count, got %+v", k)
	}
	if o := g.Overrides(); len(o) != 1 || o[0].Reason != "framing" || o[0].From != "ball" || o[0].To != "called_strike" {
		t.Errorf("log %+v", o)
	}
	if d := g.Diagnostics(); len(d) > 0 {
		t.Errorf("diagnostics %+v", d)
	}
}

func TestOverridePitchCallStrikeoutOnFullCount(t *testing.T) {
	c := engine.TestConstants()
	ps := pitchList(events.ResultBall, events.ResultBall, events.ResultBall, events.ResultCalledStrike, events.ResultCalledStrike, events.ResultBall)
	_, evs := playAll(t, newOvSetup(c, ps, nil, pitchCaller("ump", 0, 3, 2, nil)))
	ks := ofType(evs, events.TypeStrikeout)
	if len(ks) == 0 {
		t.Fatal("no strikeout")
	}
	k := ks[0]
	so := k.Payload.(events.Strikeout)
	if so.OverriddenBy != "hook:ump" || so.OverriddenFrom != "ball" || so.Swinging || !hasTag(k, "overridden") {
		t.Errorf("strikeout %+v tags %v", so, k.Tags)
	}
	if w := ofType(evs, events.TypeWalk); len(w) > 0 && w[0].Seq < k.Seq {
		t.Error("walked first")
	}
}

func TestOverridePitchCallStrikeToBallWalks(t *testing.T) {
	c := engine.TestConstants()
	h := &ovHook{testHook{id: "ump", phases: []hooks.Phase{hooks.PhasePitchResolved}, handle: func(hc *hooks.Context) error {
		if hc.Pending.Result == "called_strike" && hc.State.Balls == 3 {
			hc.Override(hooks.OutcomeOverride{Kind: hooks.OverridePitchCall, To: "ball"})
		}
		return nil
	}}}
	ps := pitchList(events.ResultBall, events.ResultBall, events.ResultBall, events.ResultCalledStrike)
	_, evs := playAll(t, newOvSetup(c, ps, nil, h))
	w := ofType(evs, events.TypeWalk)[0]
	if w.Payload.(events.Walk).OverriddenFrom != "called_strike" || !hasTag(w, "overridden") {
		t.Errorf("walk %+v", w)
	}
}

// bipScript is a leadoff plate appearance (nobody on) that ends with the
// given play.
func bipScript(s engine.Setup, res engine.PlayResult, ht events.HitType, over float64) engine.PlayOutcome {
	bb := engine.BattedBall{ExitVelo: 95, LaunchAngle: 20, Spray: 0, HitType: ht, Quality: events.QualitySolid, Zone: "center"}
	o := engine.PlayOutcome{BattedBall: bb, Result: res, OverFenceFt: over}
	cf := []domain.PlayerID{defender(s, domain.PosCF)}
	switch res {
	case engine.ResultSingle:
		o.FielderIDs, o.Moves = cf, []state.RunnerMove{{From: 0, To: 1}}
	case engine.ResultDouble:
		o.FielderIDs, o.Moves = cf, []state.RunnerMove{{From: 0, To: 2}}
	case engine.ResultTriple:
		o.FielderIDs, o.Moves = cf, []state.RunnerMove{{From: 0, To: 3}}
	case engine.ResultHomeRun:
		o.BattedBall.Distance, o.Moves = 400, []state.RunnerMove{{From: 0, To: 4}}
	case engine.ResultOut:
		o.OutKind, o.FielderIDs, o.Moves = events.OutFly, cf, []state.RunnerMove{{From: 0, To: 1, Out: true}}
	}
	return o
}

// bipHook asks once, at FieldingAttempt, for kind/to, recording the answer
// and what it saw.
func bipHook(kind hooks.OverrideKind, to string, ans *[]bool, seen *hooks.Pending, fielder *domain.PlayerID) *ovHook {
	done := false
	return &ovHook{testHook{id: "fielder", phases: []hooks.Phase{hooks.PhaseFieldingAttempt}, handle: func(hc *hooks.Context) error {
		if done {
			return nil
		}
		done = true
		if seen != nil && hc.Pending != nil {
			*seen = *hc.Pending
		}
		if fielder != nil {
			*fielder = hc.Actors.Fielder
		}
		*ans = append(*ans, hc.Override(hooks.OutcomeOverride{Kind: kind, To: to}))
		return nil
	}}}
}

// Every row of the allow-list, and a spread of what isn't on it.
func TestOverrideBipRules(t *testing.T) {
	c := engine.TestConstants()
	names := map[engine.PlayResult]string{
		engine.ResultSingle: "single", engine.ResultDouble: "double", engine.ResultTriple: "triple",
		engine.ResultHomeRun: "home_run", engine.ResultOut: "out",
	}
	allowed := map[string][]string{
		"single": {"out"}, "double": {"out", "triple"}, "triple": {"out", "double"},
		"out": {"single"}, "home_run": {"out"},
	}
	for from, name := range names {
		for _, to := range []string{"single", "double", "triple", "out", "home_run", "foul", "ball", "bogus"} {
			want := slices.Contains(allowed[name], to)
			t.Run(name+"_to_"+to, func(t *testing.T) {
				base := newOvSetup(c, nil, nil)
				var ans []bool
				s := newOvSetup(c, pitchList(events.ResultInPlay), []engine.PlayOutcome{bipScript(base, from, events.FlyBall, 2)},
					bipHook(hooks.OverrideBipResult, to, &ans, nil, nil))
				g, evs := playAll(t, s)
				if len(ans) == 0 || ans[0] != want {
					t.Fatalf("%s to %s answered %v, want %v", name, to, ans, want)
				}
				if n := len(g.Overrides()); want != (n == 1) {
					t.Errorf("%d overrides logged", n)
				}
				if !want {
					if o := ofType(evs, events.TypeOut); len(o) > 0 && o[0].Payload.(events.Out).OverriddenBy != "" {
						t.Error("a refused override left a trace")
					}
				}
			})
		}
	}
}

func TestOverrideBipWrongKindAndPhase(t *testing.T) {
	c := engine.TestConstants()
	base := newOvSetup(c, nil, nil)
	for _, kind := range []hooks.OverrideKind{0, hooks.OverridePitchCall, hooks.OverrideContactResult, 9} {
		var ans []bool
		s := newOvSetup(c, pitchList(events.ResultInPlay), []engine.PlayOutcome{bipScript(base, engine.ResultSingle, events.FlyBall, 0)},
			bipHook(kind, "out", &ans, nil, nil))
		playAll(t, s)
		if len(ans) == 0 || ans[0] {
			t.Errorf("kind %v answered %v", kind, ans)
		}
	}
	// Outside any window: at BeforePitch, PlayResolved and OnEvent.
	var got []bool
	h := &ovHook{testHook{id: "early", phases: []hooks.Phase{hooks.PhaseBeforePitch, hooks.PhasePlayResolved, hooks.PhaseOnEvent}, types: []string{"pitch"}, handle: func(hc *hooks.Context) error {
		for _, k := range []hooks.OverrideKind{hooks.OverridePitchCall, hooks.OverrideContactResult, hooks.OverrideBipResult} {
			got = append(got, hc.Override(hooks.OutcomeOverride{Kind: k, To: "out"}), hc.Override(hooks.OutcomeOverride{Kind: k, To: "called_strike"}))
		}
		if hc.Pending != nil {
			t.Errorf("Pending at %v", hc.Phase)
		}
		return nil
	}}}
	g, _ := playAll(t, withHooks(3, h))
	if len(got) == 0 || slices.Contains(got, true) {
		t.Errorf("outside a window: %v", got)
	}
	if len(g.Overrides()) != 0 {
		t.Error("something was overridden")
	}
}

// A hit that becomes an out with a runner on first and nobody out: the
// runner holds on a fly ball or line drive and is forced on a grounder.
func TestOverrideSingleToOut(t *testing.T) {
	c := engine.TestConstants()
	for _, tc := range []struct {
		ht       events.HitType
		kind     events.OutKind
		runnerOn int // the base the runner stands on afterwards
	}{
		{events.FlyBall, events.OutFly, 1},
		{events.LineDrive, events.OutLine, 1},
		{events.GroundBall, events.OutGround, 2},
	} {
		t.Run(string(tc.ht), func(t *testing.T) {
			base := newOvSetup(c, nil, nil)
			cf := defender(base, domain.PosCF)
			walk := pitchList(events.ResultBall, events.ResultBall, events.ResultBall, events.ResultBall, events.ResultInPlay)
			single := bipScript(base, engine.ResultSingle, tc.ht, 0)
			single.Moves = []state.RunnerMove{{From: 1, To: 2}, {From: 0, To: 1}}
			var ans []bool
			var seen hooks.Pending
			var fielder domain.PlayerID
			s := newOvSetup(c, walk, []engine.PlayOutcome{single}, bipHook(hooks.OverrideBipResult, "out", &ans, &seen, &fielder))
			g, evs := playAll(t, s)
			if !slices.Equal(ans, []bool{true}) || seen.Result != "single" || seen.Kind != hooks.OverrideBipResult || fielder != cf {
				t.Fatalf("answers %v saw %+v fielder %v", ans, seen, fielder)
			}
			o := ofType(evs, events.TypeOut)[0]
			out := o.Payload.(events.Out)
			if out.Kind != tc.kind || out.OutsOnPlay != 1 || out.OverriddenBy != "hook:fielder" || out.OverriddenFrom != "single" || !hasTag(o, "overridden") {
				t.Errorf("out %+v tags %v", out, o.Tags)
			}
			st := after(t, evs, o.Seq)
			var others int
			for b, id := range st.Bases {
				if id != "" && b != tc.runnerOn-1 {
					others++
				}
			}
			if st.Outs != 1 || st.Bases[tc.runnerOn-1] == "" || others != 0 || st.Score.Away != 0 {
				t.Errorf("after the out: outs %d bases %v score %v, want the runner alone on base %d", st.Outs, st.Bases, st.Score, tc.runnerOn)
			}
			if h := ofType(evs, events.TypeHit); len(h) > 0 && h[0].Seq < ofType(evs, events.TypePlateAppearanceStart)[2].Seq {
				t.Error("a hit was told in the same play")
			}
			if catches := len(ofType(evs, events.TypeCatch)); (catches > 0) != (tc.ht != events.GroundBall) {
				t.Errorf("%d catch events for a %s", catches, tc.ht)
			}
			_ = g
		})
	}
}

func TestOverrideOutToSingle(t *testing.T) {
	c := engine.TestConstants()
	base := newOvSetup(c, nil, nil)
	var ans []bool
	// Bases loaded by three walks, then a fly out that becomes a single.
	walks := pitchList(events.ResultBall, events.ResultBall, events.ResultBall, events.ResultBall)
	var ps []engine.PitchOutcome
	for range 3 {
		ps = append(ps, walks...)
	}
	ps = append(ps, enginetest.Pitch(events.ResultInPlay))
	out := bipScript(base, engine.ResultOut, events.FlyBall, 0)
	out.Moves = []state.RunnerMove{{From: 0, To: 1, Out: true}}
	g, evs := playAll(t, newOvSetup(c, ps, []engine.PlayOutcome{out}, bipHook(hooks.OverrideBipResult, "single", &ans, nil, nil)))
	if !slices.Equal(ans, []bool{true}) {
		t.Fatalf("answers %v", ans)
	}
	h := ofType(evs, events.TypeHit)[0]
	hit := h.Payload.(events.Hit)
	if hit.Kind != events.Single || hit.OverriddenFrom != "out" || hit.OverriddenBy != "hook:fielder" || !hasTag(h, "overridden") {
		t.Errorf("hit %+v tags %v", hit, h.Tags)
	}
	st := after(t, evs, h.Seq)
	if st.Outs != 0 || st.Bases[0] == "" {
		t.Errorf("after the single: %+v", st)
	}
	if o := ofType(evs, events.TypeOut); len(o) > 0 && o[0].Seq < h.Seq {
		t.Error("an out was told as well")
	}
	// One plate appearance for the batter: four walks and the single.
	if bf := g.State().Pitcher[state.Home].BattersFaced; bf < 4 {
		t.Errorf("batters faced %d, want at least 4", bf)
	}
	if runs := st.Score.Away; runs < 1 {
		t.Errorf("a single with the bases loaded scored %d runs", runs)
	}
}

func TestOverrideHomeRunRobbery(t *testing.T) {
	c := engine.TestConstants()
	for _, tc := range []struct {
		over float64
		want bool
	}{{3, true}, {5, true}, {5.5, false}, {40, false}} {
		t.Run(fmt.Sprint(tc.over), func(t *testing.T) {
			base := newOvSetup(c, nil, nil)
			var ans []bool
			var fielder domain.PlayerID
			s := newOvSetup(c, pitchList(events.ResultInPlay), []engine.PlayOutcome{bipScript(base, engine.ResultHomeRun, events.FlyBall, tc.over)},
				bipHook(hooks.OverrideBipResult, "out", &ans, nil, &fielder))
			_, evs := playAll(t, s)
			if !slices.Equal(ans, []bool{tc.want}) {
				t.Fatalf("answered %v, want %v", ans, tc.want)
			}
			if fielder != defender(base, domain.PosCF) {
				t.Errorf("fielder %v, want the center fielder", fielder)
			}
			idx := slices.IndexFunc(evs, func(e events.Event) bool { return e.Type == events.TypeHomeRun || e.Type == events.TypeOut })
			first := evs[idx]
			if tc.want {
				o, ok := first.Payload.(events.Out)
				st := after(t, evs, first.Seq)
				if !ok || o.OverriddenFrom != "home_run" || st.Score.Away != 0 || st.Outs != 1 {
					t.Errorf("event %s %+v, then %+v", first.Type, first.Payload, st)
				}
			} else if first.Type != events.TypeHomeRun {
				t.Errorf("event %s, want the home run", first.Type)
			}
		})
	}
}

func TestOverrideContactToFoul(t *testing.T) {
	c := engine.TestConstants()
	var seen hooks.Pending
	done := false
	h := &ovHook{testHook{id: "hog", phases: []hooks.Phase{hooks.PhaseContactMade}, handle: func(hc *hooks.Context) error {
		if !done {
			done = true
			seen = *hc.Pending
			if !hc.Override(hooks.OutcomeOverride{Kind: hooks.OverrideContactResult, To: "foul"}) {
				t.Error("refused")
			}
			if hc.Override(hooks.OutcomeOverride{Kind: hooks.OverrideContactResult, To: "foul"}) {
				t.Error("a second override on the same outcome was accepted")
			}
		}
		return nil
	}}}
	ps := pitchList(events.ResultInPlay, events.ResultSwingingStrike, events.ResultSwingingStrike)
	g, evs := playAll(t, newOvSetup(c, ps, nil, h))
	if seen != (hooks.Pending{Kind: hooks.OverrideContactResult, Result: "in_play"}) {
		t.Errorf("pending %+v", seen)
	}
	p := ofType(evs, events.TypePitch)[0]
	pl := p.Payload.(events.Pitch)
	if pl.Result != events.ResultFoul || pl.OverriddenFrom != "in_play" || pl.CountAfter.Strikes != 1 || p.State.Strikes != 1 || !hasTag(p, "overridden") {
		t.Errorf("pitch %+v state %+v", pl, p.State)
	}
	end := slices.IndexFunc(evs, func(e events.Event) bool { return e.Type == events.TypeStrikeout })
	if end < 0 {
		t.Fatal("want the plate appearance to go on to strike three")
	}
	for _, ev := range evs[:end] {
		if ev.Type == events.TypeBallInPlay {
			t.Fatal("the ball was put in play")
		}
	}
	if len(g.Overrides()) != 1 {
		t.Errorf("log %+v", g.Overrides())
	}
}

func TestOverrideFirstHookWins(t *testing.T) {
	c := engine.TestConstants()
	ps := pitchList(events.ResultBall, events.ResultSwingingStrike, events.ResultSwingingStrike, events.ResultSwingingStrike)
	var a, b, late []bool
	// "a" and "b" tie on priority (ID decides: "a" first); "z" runs after both.
	hs := []hooks.Hook{
		pitchCaller("b", 0, 0, 0, &b), pitchCaller("a", 0, 0, 0, &a), pitchCaller("z", 1, 0, 0, &late),
	}
	g, _ := playAll(t, newOvSetup(c, ps, nil, hs...))
	if !slices.Equal(a, []bool{true}) || !slices.Equal(b, []bool{false}) || !slices.Equal(late, []bool{false}) {
		t.Errorf("a %v b %v z %v: want a to win (ties by ID), the rest refused", a, b, late)
	}
	if o := g.Overrides(); len(o) != 1 || o[0].HookID != "a" {
		t.Errorf("log %+v", o)
	}
}

func TestOverrideRolledBack(t *testing.T) {
	c := engine.TestConstants()
	ps := pitchList(events.ResultBall, events.ResultSwingingStrike, events.ResultSwingingStrike, events.ResultSwingingStrike)
	_, plain := playAll(t, newOvSetup(c, ps, nil, &ovHook{testHook{id: "idle", phases: []hooks.Phase{hooks.PhasePitchResolved}}}))
	for name, fail := range map[string]func() error{
		"panic": func() error { panic("boom") },
		"error": func() error { return fmt.Errorf("nope") },
	} {
		t.Run(name, func(t *testing.T) {
			rogue := func() *ovHook {
				done := false
				return &ovHook{testHook{id: "rogue", prio: 0, phases: []hooks.Phase{hooks.PhasePitchResolved}, handle: func(hc *hooks.Context) error {
					if done {
						return nil
					}
					done = true
					if hc.Override(hooks.OutcomeOverride{Kind: hooks.OverridePitchCall, To: "called_strike"}) {
						return fail()
					}
					return nil
				}}}
			}
			// Alone, the failing hook leaves the outcome as it was.
			g, alone := playAll(t, newOvSetup(c, ps, nil, rogue()))
			if enginetest.Hash(alone) != enginetest.Hash(plain) {
				t.Error("a failed call changed the game")
			}
			if len(g.Overrides()) != 0 {
				t.Errorf("log %+v", g.Overrides())
			}
			if d := g.Diagnostics(); len(d) != 1 || d[0].Panic != (name == "panic") {
				t.Errorf("diagnostics %+v", d)
			}
			// With a hook after it, the rogue call didn't count: the later one overrides.
			var second []bool
			_, evs := playAll(t, newOvSetup(c, ps, nil, rogue(), pitchCaller("later", 1, 0, 0, &second)))
			p := ofType(evs, events.TypePitch)[0].Payload.(events.Pitch)
			if !slices.Equal(second, []bool{true}) || p.OverriddenBy != "hook:later" {
				t.Errorf("later hook answered %v, pitch overridden by %q", second, p.OverriddenBy)
			}
		})
	}
}

func TestOverrideLimitAndKillSwitch(t *testing.T) {
	c := withHookConsts(engine.TestConstants(), func(h *engine.HookConstants) { h.MaxOverridesPerHookPerGame = 3 })
	// An umpire who calls every ball a strike, until the limit.
	every := func(ans *[]bool) *ovHook {
		return &ovHook{testHook{id: "ump", phases: []hooks.Phase{hooks.PhasePitchResolved}, handle: func(hc *hooks.Context) error {
			if hc.Pending != nil && hc.Pending.Result == "ball" {
				*ans = append(*ans, hc.Override(hooks.OutcomeOverride{Kind: hooks.OverridePitchCall, To: "called_strike"}))
			}
			return nil
		}}}
	}
	// Four balls in a row to one batter: with three turned into strikes the
	// count is 0-3... the third override ends the PA, so use fresh batters:
	// the limit is per game, not per plate appearance.
	var script []engine.PitchOutcome
	for range 3 { // a ball, a swinging strike, a swinging strike: strike three, with one override each
		script = append(script, enginetest.Pitch(events.ResultBall), enginetest.Pitch(events.ResultSwingingStrike), enginetest.Pitch(events.ResultSwingingStrike))
	}
	script = append(script, enginetest.Pitch(events.ResultBall), enginetest.Pitch(events.ResultBall)) // refused
	var ans []bool
	g, _ := playAll(t, newOvSetup(c, script, nil, every(&ans)))
	if n := len(g.Overrides()); n != 3 {
		t.Errorf("%d overrides applied, want 3 (the limit); answers %v", n, ans)
	}
	if len(ans) < 4 || !slices.Equal(ans[:3], []bool{true, true, true}) || ans[3] {
		t.Errorf("answers %v: the first three are accepted and the fourth refused", ans)
	}

	// The kill switch: every call is refused and the game is the same as
	// without the hook.
	off := withHookConsts(engine.TestConstants(), func(h *engine.HookConstants) { h.OverridesEnabled = false })
	ans = nil
	g, evs := playAll(t, newOvSetup(off, script, nil, every(&ans)))
	if len(g.Overrides()) != 0 || slices.Contains(ans, true) {
		t.Errorf("overrides with the switch off: %v", ans)
	}
	_, plain := playAll(t, newOvSetup(off, script, nil))
	if enginetest.Hash(evs) != enginetest.Hash(plain) {
		t.Error("the switch off didn't leave the game alone")
	}
}

// fuzzOverrider asks for random overrides, allowed or not, at every window.
type fuzzOverrider struct{ ovHook }

var fuzzTargets = []string{"ball", "called_strike", "foul", "single", "double", "triple", "out", "home_run", "bogus", ""}

func newFuzz(id string, accepted *atomic.Int64) *fuzzOverrider {
	f := &fuzzOverrider{}
	f.testHook = testHook{id: id, phases: []hooks.Phase{hooks.PhasePitchResolved, hooks.PhaseContactMade, hooks.PhaseFieldingAttempt}, handle: func(hc *hooks.Context) error {
		if hc.RNG.IntN(3) != 0 {
			return nil
		}
		kind := hooks.OverrideKind(hc.RNG.IntN(5)) // 0 and 4 are invalid
		if hc.RNG.IntN(2) == 0 && hc.Pending != nil {
			kind = hc.Pending.Kind // half the time the right one
		}
		if hc.Override(hooks.OutcomeOverride{Kind: kind, To: fuzzTargets[hc.RNG.IntN(len(fuzzTargets))], Reason: "fuzz"}) {
			accepted.Add(1)
		}
		return nil
	}}
	return f
}

// The invariants hold over thousands of games with a hook that fires random
// overrides, and the same seed and hook give the same stream.
func TestOverrideFuzzInvariants(t *testing.T) {
	n := 10000
	if testing.Short() {
		n = 300
	}
	c := engine.TestConstants()
	var accepted atomic.Int64
	var mu sync.Mutex
	tagged := map[string]int{}
	const shards = 20
	t.Run("games", func(t *testing.T) {
		for shard := range shards {
			t.Run(fmt.Sprint(shard), func(t *testing.T) {
				t.Parallel()
				for i := shard; i < n; i += shards {
					seed := uint64(700_000 + i)
					s := enginetest.RandomSetup(seed, c)
					s.Hooks = []hooks.Hook{newFuzz("fuzz", &accepted)}
					evs, err := enginetest.Play(s)
					if err != nil {
						t.Fatalf("seed %d: %v", seed, err)
					}
					mu.Lock()
					for _, ev := range evs {
						if hasTag(ev, "overridden") {
							tagged[string(ev.Type)]++
						}
					}
					mu.Unlock()
				}
			})
		}
	})
	if accepted.Load() == 0 {
		t.Error("the fuzz hook never got an override accepted")
	}
	t.Logf("accepted %d; overridden events by type: %v", accepted.Load(), tagged)
}

func TestOverrideFuzzDeterministic(t *testing.T) {
	c := engine.TestConstants()
	for seed := uint64(1); seed <= 20; seed++ {
		run := func() [32]byte {
			var acc atomic.Int64
			s := enginetest.RandomSetup(seed, c)
			s.Hooks = []hooks.Hook{newFuzz("fuzz", &acc)}
			return enginetest.Hash(enginetest.RunGame(t, s))
		}
		if first, second := run(), run(); first != second {
			t.Fatalf("seed %d: two runs differ", seed)
		}
	}
}
