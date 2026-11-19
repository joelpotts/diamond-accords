package engine_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// adder adds modifiers once, at the first call of its phase.
func adder(id string, ph hooks.Phase, ms ...func(hc *hooks.Context) mods.Modifier) *testHook {
	done := false
	return &testHook{id: id, phases: []hooks.Phase{ph}, handle: func(hc *hooks.Context) error {
		if done {
			return nil
		}
		done = true
		for _, f := range ms {
			hc.AddModifier(f(hc))
		}
		return nil
	}}
}

func onBatter(id string, attr string, amount float64, d mods.Duration) func(hc *hooks.Context) mods.Modifier {
	return func(hc *hooks.Context) mods.Modifier {
		return mods.Modifier{ID: id, Target: mods.Target{Who: mods.Player(hc.Actors.Batter), Attr: attr},
			Op: mods.OpAdd, Amount: amount, Duration: d}
	}
}

func activeIDs(g *engine.Game) []string {
	var ids []string
	for _, a := range g.Modifiers() {
		ids = append(ids, a.ID)
	}
	return ids
}

// Each duration ends at its boundary in a real game.
func TestModifierDurationsInAGame(t *testing.T) {
	h := adder("dur", hooks.PhasePlateAppearanceStart,
		onBatter("pitch", "Contact", 1, mods.ThisPitch),
		onBatter("pa", "Contact", 1, mods.ThisPA),
		onBatter("inning", "Contact", 1, mods.ThisInning),
		onBatter("game", "Contact", 1, mods.ThisGame),
		onBatter("removed", "Contact", 1, mods.UntilRemoved),
		onBatter("events", "Contact", 1, mods.NEvents(3)),
	)
	g, err := engine.New(withHooks(5, h))
	if err != nil {
		t.Fatal(err)
	}
	beat := func() []events.Event {
		t.Helper()
		evs, err := g.Next()
		if err != nil {
			t.Fatal(err)
		}
		return evs
	}
	beat() // game start
	beat() // inning start
	beat() // plate appearance start: the hook adds all six
	// plate_appearance_start was emitted after they were added: NEvents
	// counts it.
	if got := activeIDs(g); !slices.Equal(got, []string{"pitch", "pa", "inning", "game", "removed", "events"}) {
		t.Fatalf("after the PA start: %v", got)
	}
	evs := beat() // the first pitch (and maybe its play)
	got := activeIDs(g)
	if slices.Contains(got, "pitch") {
		t.Errorf("ThisPitch survived its pitch: %v", got)
	}
	if n := 1 + len(evs); n >= 3 && slices.Contains(got, "events") || n < 3 && !slices.Contains(got, "events") {
		t.Errorf("NEvents(3) after %d events: %v", n, got)
	}
	// Play until the PA ends: ThisPA goes, ThisInning stays until the half ends.
	for range 30 {
		if !slices.Contains(activeIDs(g), "pa") {
			break
		}
		beat()
	}
	if got := activeIDs(g); slices.Contains(got, "pa") || !slices.Contains(got, "inning") {
		t.Fatalf("after the PA: %v", got)
	}
	for range 200 {
		evs = beat()
		if evs[len(evs)-1].Type == events.TypeInningEnd {
			break
		}
	}
	if got := activeIDs(g); !slices.Equal(got, []string{"game", "removed"}) {
		t.Fatalf("after the half: %v", got)
	}
	for {
		if _, err := g.Next(); err != nil {
			break
		}
	}
	if got := activeIDs(g); !slices.Equal(got, []string{"game", "removed"}) {
		t.Errorf("at the end: %v", got)
	}
}

// A ThisPA modifier added at PlateAppearanceEnd covers the next PA (it
// was added in the phase its duration would end in).
func TestThisPAAddedAtPAEndCoversTheNext(t *testing.T) {
	h := adder("late", hooks.PhasePlateAppearanceEnd, onBatter("next", "Contact", 1, mods.ThisPA))
	g, err := engine.New(withHooks(5, h))
	if err != nil {
		t.Fatal(err)
	}
	pas := 0
	for pas < 3 {
		evs, err := g.Next()
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range evs {
			if ev.Type == events.TypePlateAppearanceStart {
				pas++
				if pas == 2 && !slices.Contains(activeIDs(g), "next") {
					t.Fatal("the modifier didn't survive into the next PA")
				}
			}
		}
	}
	if slices.Contains(activeIDs(g), "next") {
		t.Error("the modifier outlived the next PA")
	}
}

// Every roll reads effective attributes: Contact set to 1 for everyone
// raises the strikeout rate well above the baseline.
func TestRollsReadModifiers(t *testing.T) {
	setAll := func(hc *hooks.Context) mods.Modifier {
		return mods.Modifier{ID: "hopeless", Target: mods.Target{Who: mods.All(), Attr: "Contact"},
			Op: mods.OpSet, Amount: 1, Duration: mods.ThisGame}
	}
	kRate := func(withMod bool) float64 {
		var ks, pas int
		for seed := uint64(1); seed <= 200; seed++ {
			var hs []hooks.Hook
			if withMod {
				hs = append(hs, adder("set", hooks.PhaseGameStart, setAll))
			}
			evs, err := enginetest.Play(withHooks(seed, hs...))
			if errors.Is(err, engine.ErrInningCap) {
				continue // nobody can hit: a 0-0 game past the test's inning cap
			}
			if err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
			for _, ev := range evs {
				switch ev.Type {
				case events.TypeStrikeout:
					ks++
				case events.TypePlateAppearanceStart:
					pas++
				}
			}
		}
		return float64(ks) / float64(pas)
	}
	base, with := kRate(false), kRate(true)
	t.Logf("K%%: %.1f baseline, %.1f with Contact 1", 100*base, 100*with)
	// The story guessed K% > 50; this model's contact roll averages
	// Contact with the pitcher's stuff on a moderate slope, so Contact 1
	// gives about 33% against 23%. A clear rise is what shows rolls read
	// modifiers; pitch.TestEveryReadGoesThroughEff checks every read.
	if with < base+0.05 {
		t.Errorf("K%% with Contact 1 is %.1f (baseline %.1f), want a clear rise", 100*with, 100*base)
	}
}

// Modifiers that change nothing leave the game identical: a false
// condition, an unknown attribute (rejected), and 0 ft of bip.carry_ft
// (E2b.2: no wind reproduces the baseline exactly).
func TestModifiersThatChangeNothing(t *testing.T) {
	never := func(hc *hooks.Context) mods.Modifier {
		return mods.Modifier{ID: "never", Target: mods.Target{Who: mods.All(), Attr: "Contact"}, Op: mods.OpSet,
			Amount: 1, Duration: mods.ThisGame, Condition: "state.Inning > 99"}
	}
	unknown := func(hc *hooks.Context) mods.Modifier {
		return mods.Modifier{ID: "typo", Target: mods.Target{Who: mods.All(), Attr: "Contactt"}, Op: mods.OpAdd,
			Amount: 50, Duration: mods.ThisGame}
	}
	carry := func(hc *hooks.Context) mods.Modifier {
		return mods.Modifier{ID: "wind", Target: mods.Target{Who: mods.All(), Attr: "bip.carry_ft"}, Op: mods.OpAdd,
			Amount: 0, Duration: mods.ThisGame}
	}
	for seed := uint64(1); seed <= 20; seed++ {
		g, err := engine.New(withHooks(seed, adder("x", hooks.PhaseGameStart, never, unknown, carry)))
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
		if enginetest.Hash(evs) != enginetest.Hash(enginetest.RunGame(t, withHooks(seed))) {
			t.Fatalf("seed %d: the game changed", seed)
		}
		d := g.Diagnostics()
		if len(d) != 1 || !strings.Contains(d[0].Message, "Contactt") {
			t.Fatalf("seed %d: diagnostics %+v, want the unknown attribute reported", seed, d)
		}
		if got := activeIDs(g); !slices.Equal(got, []string{"never", "wind"}) {
			t.Fatalf("seed %d: active %v", seed, got)
		}
	}
}

// A condition that fails at run time is reported once, with the hook and
// modifier, and doesn't apply.
func TestConditionErrorReported(t *testing.T) {
	bad := func(hc *hooks.Context) mods.Modifier {
		return mods.Modifier{ID: "div0", Target: mods.Target{Who: mods.All(), Attr: "Contact"}, Op: mods.OpSet,
			Amount: 1, Duration: mods.ThisGame, Condition: "1 % (state.Outs - state.Outs) == 0"}
	}
	g, err := engine.New(withHooks(9, adder("buggy", hooks.PhaseGameStart, bad)))
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := g.Next(); err != nil {
			break
		}
	}
	d := g.Diagnostics()
	if len(d) != 1 || d[0].HookID != "buggy" || d[0].ModifierID != "div0" || d[0].Panic {
		t.Errorf("diagnostics %+v", d)
	}
}

// A hook can only remove its own modifiers.
func TestRemoveModifierOnlyOwn(t *testing.T) {
	owner := adder("owner", hooks.PhaseGameStart, func(hc *hooks.Context) mods.Modifier {
		return mods.Modifier{ID: "m", Target: mods.Target{Who: mods.All(), Attr: "Power"}, Op: mods.OpAdd,
			Amount: 5, Duration: mods.UntilRemoved}
	})
	thief := &testHook{id: "thief", prio: 1, phases: []hooks.Phase{hooks.PhaseInningStart}, handle: func(hc *hooks.Context) error {
		hc.RemoveModifier("m")
		return nil
	}}
	g, err := engine.New(withHooks(2, owner, thief))
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := g.Next(); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Contains(activeIDs(g), "m") {
		t.Fatal("another hook removed the modifier")
	}
	// The owner removes it.
	remover := &testHook{id: "owner", phases: []hooks.Phase{hooks.PhaseGameStart, hooks.PhaseInningStart},
		handle: func(hc *hooks.Context) error {
			if hc.Phase == hooks.PhaseGameStart {
				hc.AddModifier(mods.Modifier{ID: "m", Target: mods.Target{Who: mods.All(), Attr: "Power"},
					Op: mods.OpAdd, Amount: 5, Duration: mods.UntilRemoved})
			} else {
				hc.RemoveModifier("m")
			}
			return nil
		}}
	g, _ = engine.New(withHooks(2, remover))
	for range 2 {
		if _, err := g.Next(); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.Modifiers()) != 0 {
		t.Errorf("the owner couldn't remove it: %v", activeIDs(g))
	}
}

// With the DebugModifiers rule, events whose rolls a modifier changed
// list it; without it, no event has a debug key.
func TestDebugModifiers(t *testing.T) {
	boost := func(hc *hooks.Context) mods.Modifier {
		return mods.Modifier{ID: "boost", Source: "ability:test", Target: mods.Target{Who: mods.All(), Attr: "Contact"},
			Op: mods.OpAdd, Amount: 12, Duration: mods.ThisGame}
	}
	run := func(debug bool) []events.Event {
		s := withHooks(4, adder("b", hooks.PhaseGameStart, boost))
		s.Rules.DebugModifiers = debug
		return enginetest.RunGame(t, s)
	}
	with := run(true)
	withDebug := 0
	for _, ev := range with {
		if ev.Debug == nil {
			continue
		}
		withDebug++
		m := ev.Debug.Modifiers
		if len(m) != 1 || m[0].ID != "boost" || m[0].Source != "ability:test" || m[0].Attr != "Contact" ||
			m[0].Op != "add" || m[0].Amount != 12 {
			t.Fatalf("%s %d: debug %+v", ev.Type, ev.Seq, m)
		}
		if ev.Type != events.TypePitch {
			t.Fatalf("debug on a %s event: Contact is only read for pitches", ev.Type)
		}
	}
	if withDebug == 0 {
		t.Fatal("no event lists the modifier")
	}
	b, _ := json.Marshal(run(false))
	if strings.Contains(string(b), `"debug"`) {
		t.Error("debug output without the rule")
	}
	// Debug output doesn't change the game.
	stripped := run(true)
	for i := range stripped {
		stripped[i].Debug = nil
	}
	if enginetest.Hash(stripped) != enginetest.Hash(run(false)) {
		t.Error("the debug rule changed the game")
	}
}

// Same seed and modifiers, same game.
func TestModifierDeterminism(t *testing.T) {
	mk := func() hooks.Hook {
		return adder("d", hooks.PhaseGameStart, func(hc *hooks.Context) mods.Modifier {
			return mods.Modifier{ID: "late", Target: mods.Target{Who: mods.Side(1), Attr: "Power"}, Op: mods.OpAdd,
				Amount: 20, Duration: mods.ThisGame, Condition: "state.Inning >= 5 && actor.IsBatter"}
		})
	}
	changed := 0
	for seed := uint64(1); seed <= 100; seed++ {
		a := enginetest.Hash(enginetest.RunGame(t, withHooks(seed, mk())))
		if a != enginetest.Hash(enginetest.RunGame(t, withHooks(seed, mk()))) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
		if a != enginetest.Hash(enginetest.RunGame(t, withHooks(seed))) {
			changed++
		}
	}
	if changed < 50 {
		t.Errorf("a +20 Power modifier changed only %d of 100 games", changed)
	}
}

// BenchmarkGameTenModifiers measures the cost of ten active modifiers on
// every player: neutral ones (multiply by 1), so the games are the same as
// in BenchmarkGameNoHooks and only the overhead differs. Budget: within 10%.
func BenchmarkGameTenModifiers(b *testing.B) {
	attrs := []string{"Contact", "Power", "Eye", "Control", "Movement", "Velocity", "Speed", "Hands", "Range", "Gap"}
	var ms []func(hc *hooks.Context) mods.Modifier
	for i, a := range attrs {
		ms = append(ms, func(hc *hooks.Context) mods.Modifier {
			return mods.Modifier{ID: fmt.Sprint("m", i), Target: mods.Target{Who: mods.All(), Attr: a},
				Op: mods.OpMultiply, Amount: 1, Duration: mods.ThisGame}
		})
	}
	c := engine.TestConstants()
	for i := 0; i < b.N; i++ {
		s := enginetest.RandomSetup(uint64(i%50+1), c)
		s.Hooks = []hooks.Hook{adder("ten", hooks.PhaseGameStart, ms...)}
		enginetest.RunGame(b, s)
	}
}

// BenchmarkGameOneIdleHook: a hook that does nothing, to separate the cost
// of having hooks from the cost of active modifiers.
func BenchmarkGameOneIdleHook(b *testing.B) {
	c := engine.TestConstants()
	for i := 0; i < b.N; i++ {
		s := enginetest.RandomSetup(uint64(i%50+1), c)
		s.Hooks = []hooks.Hook{adder("idle", hooks.PhaseGameStart)}
		enginetest.RunGame(b, s)
	}
}

// BenchmarkGameTenAbilityModifiers is BenchmarkGameTenModifiers with
// ability sources, which are tracked for the ability_active tags (E9.4).
func BenchmarkGameTenAbilityModifiers(b *testing.B) {
	attrs := []string{"Contact", "Power", "Eye", "Control", "Movement", "Velocity", "Speed", "Hands", "Range", "Gap"}
	var ms []func(hc *hooks.Context) mods.Modifier
	for i, a := range attrs {
		ms = append(ms, func(hc *hooks.Context) mods.Modifier {
			return mods.Modifier{ID: fmt.Sprint("m", i), Source: fmt.Sprint("ability:a", i), Target: mods.Target{Who: mods.All(), Attr: a},
				Op: mods.OpMultiply, Amount: 1, Duration: mods.ThisGame}
		})
	}
	c := engine.TestConstants()
	for i := 0; i < b.N; i++ {
		s := enginetest.RandomSetup(uint64(i%50+1), c)
		s.Hooks = []hooks.Hook{adder("ten", hooks.PhaseGameStart, ms...)}
		enginetest.RunGame(b, s)
	}
}
