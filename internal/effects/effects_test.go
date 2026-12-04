package effects_test

import (
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/effects"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
)

func TestParseTrigger(t *testing.T) {
	for in, want := range map[string]effects.Trigger{
		"BeforePitch":                  {Phase: hooks.PhaseBeforePitch},
		"OnEvent(home_run)":            {Phase: hooks.PhaseOnEvent, Event: "home_run"},
		"OnEvent(custom:flavor_event)": {Phase: hooks.PhaseOnEvent, Event: "custom:flavor_event"},
	} {
		if got, err := effects.ParseTrigger(in); err != nil || got != want {
			t.Errorf("ParseTrigger(%q) = %+v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"Before", "OnEvent(homer)", "OnEvent(custom:Bad)"} {
		if _, err := effects.ParseTrigger(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestTriggerMatches(t *testing.T) {
	tr, _ := effects.ParseTrigger("OnEvent(custom:flavor_event)")
	ev := &events.Event{Type: events.TypeCustom, Payload: events.Custom{Subtype: "flavor_event"}}
	if !tr.Matches(&hooks.Context{Phase: hooks.PhaseOnEvent, Event: ev}) {
		t.Error("didn't match its subtype")
	}
	other := &events.Event{Type: events.TypeCustom, Payload: events.Custom{Subtype: "delay"}}
	if tr.Matches(&hooks.Context{Phase: hooks.PhaseOnEvent, Event: other}) || tr.Matches(&hooks.Context{Phase: hooks.PhaseGameEnd}) {
		t.Error("matched the wrong call")
	}
}

func TestEventView(t *testing.T) {
	// A run in the bottom half that puts the home team ahead 4-3.
	run := &events.Event{Type: events.TypeRunScored, Payload: events.RunScored{RunnerID: "r", BatterID: "b"},
		State: events.StateSnapshot{Half: events.Bottom, Score: events.Score{Away: 3, Home: 4}}}
	if v := effects.NewEventView(run); !v.LeadChanged || v.Side != "home" || v.RunnerId != "r" {
		t.Errorf("go-ahead run %+v", v)
	}
	// A tying run isn't a lead change; nor is extending a lead.
	tie := *run
	tie.State.Score = events.Score{Away: 4, Home: 4}
	more := *run
	more.State.Score = events.Score{Away: 3, Home: 6}
	if effects.NewEventView(&tie).LeadChanged || effects.NewEventView(&more).LeadChanged {
		t.Error("lead change on a tying run or an extended lead")
	}
	hr := &events.Event{Type: events.TypeHomeRun, Payload: events.HomeRun{BatterID: "b", Distance: 451},
		State: events.StateSnapshot{PitcherID: "p"}}
	if v := effects.NewEventView(hr); v.Distance != 451 || v.BatterId != "b" || v.PitcherId != "p" || v.Side != "away" {
		t.Errorf("home run %+v", v)
	}
	// A steal and a caught stealing (E24.5): the runner.
	for _, p := range []events.Payload{events.StolenBase{RunnerID: "r", From: 1, To: 2}, events.CaughtStealing{RunnerID: "r", From: 1, To: 2}} {
		if v := effects.NewEventView(&events.Event{Type: p.EventType(), Payload: p}); v.RunnerId != "r" {
			t.Errorf("%T: %+v", p, v)
		}
	}
	// Hit by a pitch (E24.5): the batter and the pitcher.
	hbp := &events.Event{Type: events.TypeHitByPitch, Payload: events.HitByPitch{BatterID: "b", PitcherID: "p"}}
	if v := effects.NewEventView(hbp); v.BatterId != "b" || v.PitcherId != "p" {
		t.Errorf("hit by pitch %+v", v)
	}
	fl := &events.Event{Type: events.TypeCustom, Payload: events.Custom{Subtype: "flavor_event", Fields: map[string]any{"eventId": "brownout", "kind": "hindrance"}}}
	if v := effects.NewEventView(fl); v.EventId != "brownout" || v.Kind != "hindrance" || v.Subtype != "flavor_event" {
		t.Errorf("flavor %+v", v)
	}
	if v := effects.NewEventView(nil); v != (effects.EventView{}) {
		t.Errorf("nil %+v", v)
	}
}

func TestConditions(t *testing.T) {
	p, err := effects.Compile("state.Inning >= 7 && actor.IsBatter && params.level > 1 && event.Distance > 400")
	if err != nil {
		t.Fatal(err)
	}
	env := effects.Env{State: mods.CondState{Inning: 8}, Actor: mods.CondActor{IsBatter: true},
		Params: map[string]any{"level": 2}, Event: effects.EventView{Distance: 420}}
	if ok, err := effects.Eval(p, env); err != nil || !ok {
		t.Errorf("Eval = %v, %v", ok, err)
	}
	for _, bad := range []string{"state.Inningz > 1", "state.Inning", "now().Year() > 1"} {
		if _, err := effects.Compile(bad); err == nil {
			t.Errorf("%q compiled", bad)
		}
	}
}

func TestEffects(t *testing.T) {
	params := map[string]bool{"bip.carry_ft": true}
	m := &effects.ModifierEffect{Target: effects.TargetOpponent, Attr: "Contact", Op: "add", Amount: -15, Duration: "ThisGame"}
	if err := (effects.Effect{Modifier: m}).Validate(params); err != nil {
		t.Fatal(err)
	}
	got := m.Modifier("x:p:0", "ability:x", "p", 1)
	if got.Target.Who != mods.Side(0) || got.Stacking != mods.Replace || got.Duration != mods.ThisGame || got.Op != mods.OpAdd {
		t.Errorf("modifier %+v", got)
	}
	for _, tc := range []struct {
		target string
		want   mods.Who
	}{{"", mods.Player("p")}, {"self", mods.Player("p")}, {"team", mods.Side(1)}, {"all", mods.All()}} {
		e := *m
		e.Target = tc.target
		if w := e.Modifier("id", "s", "p", 1).Target.Who; w != tc.want {
			t.Errorf("target %q -> %v", tc.target, w)
		}
	}
	bad := map[string]effects.Effect{
		"neither":   {},
		"both":      {Modifier: m, Emit: &effects.EmitEffect{Subtype: "x_y"}},
		"attr":      {Modifier: &effects.ModifierEffect{Attr: "Nope", Op: "add", Amount: 1, Duration: "ThisPA"}},
		"op":        {Modifier: &effects.ModifierEffect{Attr: "Contact", Op: "plus", Amount: 1, Duration: "ThisPA"}},
		"multiply0": {Modifier: &effects.ModifierEffect{Attr: "Contact", Op: "multiply", Amount: 0, Duration: "ThisPA"}},
		"duration":  {Modifier: &effects.ModifierEffect{Attr: "Contact", Op: "add", Amount: 1, Duration: "Forever"}},
		"condition": {Modifier: &effects.ModifierEffect{Attr: "Contact", Op: "add", Amount: 1, Duration: "ThisPA", Condition: "event.Type == 'x'"}},
		"subtype":   {Emit: &effects.EmitEffect{Subtype: "Bad"}},
		"imp":       {Emit: &effects.EmitEffect{Subtype: "ok_one", Importance: 9}},
	}
	for name, e := range bad {
		if err := e.Validate(params); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Consistency sets daily form's spread at game start (E24.3).
	if err := (effects.Effect{Modifier: &effects.ModifierEffect{Attr: "Consistency", Op: "add", Amount: 5, Duration: "ThisGame"}}).Validate(params); err == nil ||
		!strings.Contains(err.Error(), "Consistency is read once at game start (daily form, E24.3): a modifier on it would do nothing") {
		t.Errorf("a Consistency modifier: %v", err)
	}
	if err := (effects.Effect{Modifier: &effects.ModifierEffect{Attr: "bip.carry_ft", Op: "add", Amount: 20, Duration: "ThisPitch"}}).Validate(params); err != nil {
		t.Errorf("param target: %v", err)
	}
	ev := (&effects.EmitEffect{Subtype: "crowd_frenzy"}).Event()
	if ev.Importance != 1 || !strings.HasPrefix(ev.Subtype, "crowd") {
		t.Errorf("event %+v", ev)
	}
}

// Conditions read the wind and the dome (E10.1): calm and open until a
// hook sets the wind.
func TestConditionsReadTheWind(t *testing.T) {
	p, err := effects.Compile("state.Wind.Mph >= 12 && state.Wind.Dir == 'out_to_cf' && !state.Park.Dome")
	if err != nil {
		t.Fatal(err)
	}
	eval := func(s state.GameState) bool {
		t.Helper()
		c := mods.NewCondEnv(&s, "")
		ok, err := effects.Eval(p, effects.Env{State: c.State, Actor: c.Actor})
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	var s state.GameState
	if c := mods.NewCondEnv(&s, ""); c.State.Wind.Dir != "calm" || c.State.Park.Dome {
		t.Errorf("before any wind: %+v", c.State)
	}
	s.Wind = state.Wind{Mph: 14, Dir: domain.WindOutToCF}
	if !eval(s) {
		t.Error("a 14 mph wind out to center didn't match")
	}
	s.Dome = true
	if eval(s) {
		t.Error("matched under a dome")
	}
	s.Dome, s.Wind.Mph = false, 8
	if eval(s) {
		t.Error("matched at 8 mph")
	}
}
