package mods_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
)

var params = map[string]mods.ParamDef{"bip.carry_ft": {Neutral: 0, Min: -60, Max: 60}}

const p1, p2 domain.PlayerID = "p_1", "p_2"

func newTable(t *testing.T) (*mods.Table, *[]string) {
	t.Helper()
	var errs []string
	tb := mods.NewTable(params, func(domain.PlayerID) mods.CondEnv { return mods.CondEnv{} },
		func(a *mods.Active, err error) { errs = append(errs, a.ID+": "+err.Error()) })
	return tb, &errs
}

func mod(id string, op mods.Op, amount float64) mods.Modifier {
	return mods.Modifier{ID: id, Target: mods.Target{Who: mods.Player(p1), Attr: "Contact"}, Op: op, Amount: amount,
		Duration: mods.ThisGame, Source: "test"}
}

func add(t *testing.T, tb *mods.Table, ms ...mods.Modifier) {
	t.Helper()
	for _, m := range ms {
		if err := tb.Add(m, "h", 1); err != nil {
			t.Fatal(err)
		}
	}
}

// ref is a player on side; p1 and p2 get their own cache slots.
func ref(id domain.PlayerID, side int) mods.Ref {
	slot := 0
	if id == p2 {
		slot = 1
	}
	return mods.Ref{ID: id, Side: side, Slot: slot}
}

func contact(tb *mods.Table) float64 { return tb.Attr(ref(p1, 0), domain.Contact, 50) }

// The story's worked examples (base Contact 50).
func TestEffectiveValues(t *testing.T) {
	cases := []struct {
		name string
		ms   []mods.Modifier
		want float64
	}{
		{"none", nil, 50},
		{"add 12", []mods.Modifier{mod("a", mods.OpAdd, 12)}, 62},
		{"add 12, multiply 1.5", []mods.Modifier{mod("a", mods.OpAdd, 12), mod("m", mods.OpMultiply, 1.5)}, 93},
		{"multiply before add in time", []mods.Modifier{mod("m", mods.OpMultiply, 1.5), mod("a", mods.OpAdd, 12)}, 93},
		{"then set 30", []mods.Modifier{mod("a", mods.OpAdd, 12), mod("m", mods.OpMultiply, 1.5), mod("s", mods.OpSet, 30)}, 30},
		{"add 80 clamps", []mods.Modifier{mod("a", mods.OpAdd, 80)}, 100},
		{"multiply 0.01 clamps", []mods.Modifier{mod("m", mods.OpMultiply, 0.01)}, 1},
		{"clamp once, at the end", []mods.Modifier{mod("a", mods.OpAdd, 65), mod("m", mods.OpMultiply, 0.8)}, 92},
		{"latest set wins", []mods.Modifier{mod("s1", mods.OpSet, 30), mod("s2", mods.OpSet, 70)}, 70},
		{"unrounded", []mods.Modifier{mod("m", mods.OpMultiply, 1.01)}, 50.5},
	}
	for _, c := range cases {
		tb, _ := newTable(t)
		add(t, tb, c.ms...)
		if got := contact(tb); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// Platoon attributes clamp to their own range (-15..15).
	tb, _ := newTable(t)
	m := mod("v", mods.OpAdd, 40)
	m.Target.Attr = "VsLHP"
	add(t, tb, m)
	if got := tb.Attr(ref(p1, 0), domain.VsLHP, 3); got != 15 {
		t.Errorf("VsLHP = %v, want 15", got)
	}
}

func TestTargets(t *testing.T) {
	tb, _ := newTable(t)
	home := mod("home", mods.OpAdd, 5)
	home.Target.Who = mods.Side(1)
	all := mod("all", mods.OpAdd, 1)
	all.Target.Who = mods.All()
	add(t, tb, mod("p1", mods.OpAdd, 10), home, all)
	if got := tb.Attr(ref(p1, 1), domain.Contact, 50); got != 66 {
		t.Errorf("p1 at home: %v, want 66", got)
	}
	if got := tb.Attr(ref(p2, 0), domain.Contact, 50); got != 51 {
		t.Errorf("p2 away: %v, want 51", got)
	}
	if got := tb.Attr(ref(p1, 1), domain.Power, 50); got != 50 {
		t.Errorf("another attribute changed: %v", got)
	}
}

func TestStacking(t *testing.T) {
	stack := func(rule mods.StackRule, amounts ...float64) float64 {
		tb, _ := newTable(t)
		for _, a := range amounts {
			m := mod("x", mods.OpAdd, a)
			m.Stacking = rule
			add(t, tb, m)
		}
		return contact(tb)
	}
	if got := stack(mods.Stack, 5, 5); got != 60 {
		t.Errorf("stack: %v, want 60", got)
	}
	if got := stack(mods.Replace, 5, 12); got != 62 {
		t.Errorf("replace: %v, want 62 (only the newer)", got)
	}
	if got := stack(mods.Max, 5, 12); got != 62 {
		t.Errorf("max 5 then 12: %v, want 62", got)
	}
	if got := stack(mods.Max, 12, 5); got != 62 {
		t.Errorf("max 12 then 5: %v, want 62", got)
	}
	if got := stack(mods.Max, -12, 5); got != 38 {
		t.Errorf("max -12 then 5: %v, want 38 (larger change)", got)
	}
	// Same ID, different targets: separate stacks.
	tb, _ := newTable(t)
	a, b := mod("x", mods.OpAdd, 5), mod("x", mods.OpAdd, 7)
	a.Stacking, b.Stacking = mods.Replace, mods.Replace
	b.Target.Who = mods.Player(p2)
	add(t, tb, a, b)
	if contact(tb) != 55 || tb.Attr(ref(p2, 0), domain.Contact, 50) != 57 {
		t.Error("replace crossed targets")
	}
}

func TestDurations(t *testing.T) {
	tb, _ := newTable(t)
	ids := func() string {
		var s []string
		for _, a := range tb.Active() {
			s = append(s, a.ID)
		}
		return strings.Join(s, ",")
	}
	for _, d := range []struct {
		id  string
		dur mods.Duration
	}{{"pitch", mods.ThisPitch}, {"pa", mods.ThisPA}, {"inning", mods.ThisInning}, {"game", mods.ThisGame},
		{"removed", mods.UntilRemoved}, {"events", mods.NEvents(3)}} {
		m := mod(d.id, mods.OpAdd, 1)
		m.Duration = d.dur
		add(t, tb, m)
	}
	tb.Expire(mods.DurPitch)
	if got := ids(); got != "pa,inning,game,removed,events" {
		t.Fatalf("after the pitch: %s", got)
	}
	tb.EventEmitted()
	tb.EventEmitted()
	if got := ids(); !strings.Contains(got, "events") {
		t.Fatalf("NEvents(3) gone after 2 events: %s", got)
	}
	tb.EventEmitted()
	if got := ids(); strings.Contains(got, "events") {
		t.Fatalf("NEvents(3) still there after 3 events: %s", got)
	}
	tb.Expire(mods.DurPA)
	tb.Expire(mods.DurInning)
	if got := ids(); got != "game,removed" {
		t.Fatalf("after the half: %s", got)
	}
	if tb.Remove("removed", "someone else") != 0 {
		t.Error("another hook removed the modifier")
	}
	if tb.Remove("removed", "h") != 1 || ids() != "game" {
		t.Errorf("Remove: %s", ids())
	}
}

func TestConditions(t *testing.T) {
	var errs []string
	env := map[domain.PlayerID]mods.CondEnv{p1: {State: mods.CondState{Inning: 8}, Actor: mods.CondActor{IsBatter: true}}}
	tb := mods.NewTable(params, func(a domain.PlayerID) mods.CondEnv { return env[a] },
		func(a *mods.Active, err error) { errs = append(errs, err.Error()) })
	late := mod("late", mods.OpAdd, 10)
	late.Condition = "state.Inning >= 7 && actor.IsBatter"
	early := mod("early", mods.OpAdd, 100)
	early.Condition = "state.Inning <= 3"
	add(t, tb, late, early)
	if got := contact(tb); got != 60 {
		t.Errorf("conditions: %v, want 60", got)
	}
	// Re-evaluated when the state changes (Invalidate).
	env[p1] = mods.CondEnv{State: mods.CondState{Inning: 2}}
	tb.Invalidate()
	if got := contact(tb); got != 100 {
		t.Errorf("after the state changed: %v, want 100 (early applies, late doesn't)", got)
	}
	// Run-time error: the modifier doesn't apply; reported once.
	bad := mod("bad", mods.OpAdd, 5)
	bad.Condition = "1 % (state.Outs - state.Outs) == 0" // integer modulo by zero fails at run time
	add(t, tb, bad)
	contact(tb)
	tb.Invalidate()
	contact(tb)
	if len(errs) != 1 {
		t.Errorf("errors reported %d times: %v", len(errs), errs)
	}
}

func TestValidation(t *testing.T) {
	tb, _ := newTable(t)
	bad := map[string]func(m *mods.Modifier){
		"unknown attr":       func(m *mods.Modifier) { m.Target.Attr = "Contactt" },
		"empty ID":           func(m *mods.Modifier) { m.ID = "" },
		"no target":          func(m *mods.Modifier) { m.Target.Who = mods.Who{} },
		"bad side":           func(m *mods.Modifier) { m.Target.Who = mods.Side(2) },
		"bad op":             func(m *mods.Modifier) { m.Op = 9 },
		"NaN":                func(m *mods.Modifier) { m.Amount = math.NaN() },
		"multiply by 0":      func(m *mods.Modifier) { m.Op, m.Amount = mods.OpMultiply, 0 },
		"no duration":        func(m *mods.Modifier) { m.Duration = mods.Duration{} },
		"NEvents(0)":         func(m *mods.Modifier) { m.Duration = mods.NEvents(0) },
		"bad condition":      func(m *mods.Modifier) { m.Condition = "state.Inningz > 1" },
		"non-bool condition": func(m *mods.Modifier) { m.Condition = "state.Inning" },
		"clock in condition": func(m *mods.Modifier) { m.Condition = "now().Year() > 2000" },
	}
	for name, f := range bad {
		m := mod("x", mods.OpAdd, 1)
		f(&m)
		if err := tb.Add(m, "h", 1); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if tb.Len() != 0 {
		t.Errorf("rejected modifiers were added: %d", tb.Len())
	}
}

func TestParams(t *testing.T) {
	tb, _ := newTable(t)
	if got := tb.Param("bip.carry_ft"); got != 0 {
		t.Fatalf("neutral = %v", got)
	}
	m := mods.Modifier{ID: "wind", Target: mods.Target{Who: mods.All(), Attr: "bip.carry_ft"}, Op: mods.OpAdd,
		Amount: 45, Duration: mods.ThisPitch, Stacking: mods.Stack}
	add(t, tb, m, m)
	if got := tb.Param("bip.carry_ft"); got != 60 {
		t.Errorf("45+45 = %v, want 60 (clamped)", got)
	}
	if got := tb.Attr(ref(p1, 0), domain.Contact, 50); got != 50 {
		t.Errorf("a param modifier changed an attribute: %v", got)
	}
}

func TestTakeApplied(t *testing.T) {
	tb, _ := newTable(t)
	tb.Track(func(string) (bool, string) { return true, "" })
	add(t, tb, mod("a", mods.OpAdd, 1), mod("b", mods.OpAdd, 2))
	contact(tb)
	contact(tb) // cached: still recorded, once
	got := tb.TakeApplied()
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" || got[1].Amount != 2 || got[0].Attr != "Contact" {
		t.Errorf("applied %+v", got)
	}
	if tb.TakeApplied() != nil {
		t.Error("not reset")
	}
}

func TestParseRoundTrips(t *testing.T) {
	for _, s := range []string{"ThisPitch", "ThisPA", "ThisInning", "ThisGame", "UntilRemoved", "NEvents(4)"} {
		d, err := mods.ParseDuration(s)
		if err != nil || d.String() != s {
			t.Errorf("ParseDuration(%q) = %v, %v", s, d, err)
		}
	}
	for _, s := range []string{"", "NEvents", "NEvents(0)", "NEvents(x)", "thispa"} {
		if _, err := mods.ParseDuration(s); err == nil {
			t.Errorf("ParseDuration(%q) accepted", s)
		}
	}
	for _, s := range []string{"add", "multiply", "set"} {
		if o, err := mods.ParseOp(s); err != nil || o.String() != s {
			t.Errorf("ParseOp(%q)", s)
		}
	}
	for _, s := range []string{"stack", "replace", "max"} {
		if r, err := mods.ParseStackRule(s); err != nil || r.String() != s {
			t.Errorf("ParseStackRule(%q)", s)
		}
	}
}

// NewCondEnv describes the game from a player's point of view.
func TestNewCondEnv(t *testing.T) {
	var s state.GameState
	s.Inning, s.Half, s.Outs = 8, state.Bottom, 1
	for i := range 9 {
		s.Lineups[state.Away][i] = domain.PlayerID(fmt.Sprint("a", i))
		s.Lineups[state.Home][i] = domain.PlayerID(fmt.Sprint("h", i))
	}
	s.Defense[state.Away][domain.PosSS] = "a4"
	s.Defense[state.Away][domain.PosP] = "a8"
	s.Defense[state.Home][domain.PosCF] = "h2"
	s.Pitcher[state.Away] = state.PitcherState{ID: "a8", PitchCount: 101, BattersFaced: 31}
	s.Pitcher[state.Home].ID = "h8"
	s.Score = [2]int{3, 2}
	s.BatterIdx[state.Home] = 2 // h2 is up
	s.Bases[1] = state.RunnerRef{PlayerID: "h0"}

	h2 := mods.NewCondEnv(&s, "h2")
	// Home has finished 31 plate appearances: slot 2 came up 4 times
	// (PAs 3, 12, 21, 30).
	if a := h2.Actor; a.Side != "home" || !a.IsHome || !a.IsBatter || a.IsFielder || a.Position != "CF" || !a.IsOutfielder ||
		a.PAsVsPitcher != 4 || h2.State.ScoreDiff != -1 || !h2.State.RunnersInScoringPosition || !h2.State.IsLateAndClose {
		t.Errorf("h2 %+v %+v", a, h2.State)
	}
	if a := mods.NewCondEnv(&s, "a8").Actor; !a.IsPitcher || a.PitchCount != 101 || !a.IsFielder || a.Side != "away" {
		t.Errorf("a8 %+v", a)
	}
	if a := mods.NewCondEnv(&s, "a4").Actor; !a.IsInfielder || a.Position != "SS" {
		t.Errorf("a4 %+v", a)
	}
	if a := mods.NewCondEnv(&s, "h0").Actor; !a.IsRunner || a.Base != 2 {
		t.Errorf("h0 %+v", a)
	}
	if a := mods.NewCondEnv(&s, "nobody").Actor; a.ID != "nobody" || a.Side != "" {
		t.Errorf("unknown player %+v", a)
	}
}
