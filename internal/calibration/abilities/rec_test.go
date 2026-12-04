package abilities

import (
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// flatWE is a table where every situation is 0.5 except the ones set.
func flatWE() *WinExpectancy {
	w := &WinExpectancy{}
	for i := range w.p {
		w.p[i] = 0.5
	}
	return w
}

const tag = "ability_active:x"

// pa starts a plate appearance in a state.
func pa(batter, pitcher domain.PlayerID, s events.StateSnapshot) events.Event {
	return events.Event{Payload: events.PlateAppearanceStart{BatterID: batter, PitcherID: pitcher}, State: s}
}

func ev(p events.Payload, tags ...string) events.Event { return events.Event{Payload: p, Tags: tags} }

func trigger(player domain.PlayerID) events.Event {
	return ev(events.Custom{Subtype: "ability_triggered", Fields: events.AbilityTriggered{AbilityID: "x", PlayerID: player}.Fields()})
}

func top(outs, away, home int) events.StateSnapshot {
	return st(1, events.Top, outs, events.Bases{}, away, home)
}

// A small game, home pitcher "P" against four away batters:
//
//	PA1 b1 strikes out (tagged)   outs 0 -> 1
//	PA2 b2 singles                outs 1 -> 1
//	PA3 b3 hits a 2-run homer     outs 1 -> 1, two runs charged to P
//	PA4 b4 grounds out, game ends outs 1 -> 2 (the last: by game_end's state)
func smallGame() []events.Event {
	return []events.Event{
		pa("b1", "P", top(0, 0, 0)),
		ev(events.Pitch{}, tag),
		ev(events.Strikeout{BatterID: "b1", PitcherID: "P"}, tag),
		pa("b2", "P", top(1, 0, 0)),
		ev(events.Hit{BatterID: "b2", Kind: events.Single}),
		pa("b3", "P", st(1, events.Top, 1, events.Bases{"b2", "", ""}, 0, 0)),
		ev(events.HomeRun{BatterID: "b3", RBI: 2}),
		ev(events.RunScored{RunnerID: "b2", ResponsiblePitcherID: "P"}),
		ev(events.RunScored{RunnerID: "b3", ResponsiblePitcherID: "P"}),
		pa("b4", "P", top(1, 2, 0)),
		ev(events.Out{BatterID: "b4", Kind: events.OutGround, OutsOnPlay: 1}),
		{Payload: events.GameEnd{Away: 2, Home: 0}, State: top(2, 2, 0)},
	}
}

func TestExtractPitcherLines(t *testing.T) {
	r := Extract(smallGame(), Holder{ID: "P", Home: true}, "x", nil)
	if want := (Line{PA: 4, AB: 4, H: 2, TB: 5, SO: 1, HR: 1}); r.Opp != want {
		t.Errorf("against the pitcher = %+v, want %+v", r.Opp, want)
	}
	if r.Bat != (Line{}) {
		t.Errorf("the pitcher didn't bat: %+v", r.Bat)
	}
	if r.RA != 2 {
		t.Errorf("runs charged = %d, want 2", r.RA)
	}
	// Outs: PA1 by the next start's state (0 -> 1), PA2 and PA3 none, PA4 by
	// game_end's state (1 -> 2).
	if r.Outs != 2 {
		t.Errorf("outs = %d, want 2", r.Outs)
	}
	if !r.Complete || r.RunsFor != 0 || r.RunsAgainst != 2 || r.Win != 0 {
		t.Errorf("team = for %d against %d win %d complete %v, want 0 2 0 true", r.RunsFor, r.RunsAgainst, r.Win, r.Complete)
	}
	// The strikeout's plate appearance is the only active one.
	if want := (Line{PA: 1, AB: 1, SO: 1}); r.OppActive != want {
		t.Errorf("active = %+v, want %+v", r.OppActive, want)
	}
	if r.OppInactive.PA != 3 || r.ActivePAs != 0 {
		t.Errorf("inactive PAs = %d, active counted with a WE = %d (no table: 0)", r.OppInactive.PA, r.ActivePAs)
	}
}

func TestExtractBatterLineAndTeam(t *testing.T) {
	r := Extract(smallGame(), Holder{ID: "b3", Home: false}, "x", nil)
	if want := (Line{PA: 1, AB: 1, H: 1, TB: 4, HR: 1}); r.Bat != want {
		t.Errorf("batting = %+v, want %+v", r.Bat, want)
	}
	if r.RunsFor != 2 || r.RunsAgainst != 0 || r.Win != 1 {
		t.Errorf("an away batter's team won 2-0: for %d against %d win %d", r.RunsFor, r.RunsAgainst, r.Win)
	}
	if r.Outs != 0 || r.Opp != (Line{}) {
		t.Errorf("a batter pitched nothing: outs %d, %+v", r.Outs, r.Opp)
	}
}

func TestExtractRateKinds(t *testing.T) {
	evs := []events.Event{
		pa("b1", "P", top(0, 0, 0)),
		ev(events.Walk{BatterID: "b1", PitcherID: "P"}),
		pa("b2", "P", top(0, 0, 0)),
		ev(events.HitByPitch{BatterID: "b2"}),
		pa("b3", "P", top(0, 0, 0)),
		ev(events.Sacrifice{BatterID: "b3", Kind: events.SacrificeFly}),
		pa("b4", "P", top(1, 0, 0)),
		ev(events.BallInPlay{BatterID: "b4", FielderID: "F"}),
		ev(events.Error{FielderID: "F", Kind: events.ErrorFielding}), // reaches on an error: an at-bat, no hit
		pa("b5", "P", top(1, 0, 0)),
		ev(events.BallInPlay{BatterID: "b5", FielderID: "F"}),
		ev(events.Out{BatterID: "b5", Kind: events.OutFly, OutsOnPlay: 1}),
		pa("b6", "P", top(2, 0, 0)),
		ev(events.BallInPlay{BatterID: "b6", FielderID: "F"}),
		ev(events.HomeRun{BatterID: "b6", RBI: 1}), // over the fence: not a chance
		ev(events.RunScored{RunnerID: "b6", ResponsiblePitcherID: "P"}),
		pa("b7", "P", top(2, 1, 0)),
		ev(events.StolenBase{RunnerID: "F", From: 1, To: 2}),
		ev(events.CaughtStealing{RunnerID: "F", From: 2, To: 3}),
		ev(events.Throw{FielderID: "F", Assist: true, Out: true}),
		ev(events.Throw{FielderID: "F", Assist: true, Out: false}), // an assist needs the out
		ev(events.Throw{FielderID: "G", Assist: true, Out: true}),  // another fielder's
		ev(events.GameEnd{Away: 1, Home: 0}),
	}
	r := Extract(evs, Holder{ID: "F", Home: true}, "x", nil)
	if r.BIP != 2+0 || r.BIPOuts != 1 || r.Errors != 1 {
		t.Errorf("chances %d (want 2), outs on them %d (want 1), errors %d (want 1)", r.BIP, r.BIPOuts, r.Errors)
	}
	if r.Assists != 1 || r.SBAtt != 2 || r.SB != 1 {
		t.Errorf("assists %d (1), steal attempts %d (2), steals %d (1)", r.Assists, r.SBAtt, r.SB)
	}
	p := Extract(evs, Holder{ID: "P", Home: true}, "x", nil)
	if want := (Line{PA: 6, AB: 3, H: 1, TB: 4, BB: 1, HBP: 1, SF: 1, HR: 1}); p.Opp != want {
		t.Errorf("against the pitcher = %+v, want %+v", p.Opp, want)
	}
}

func TestExtractWPA(t *testing.T) {
	we := flatWE()
	// PA1's start is worth 0.50; PA2 starts after the strikeout at 0.53.
	we.p[key(top(0, 0, 0))] = 0.50
	we.p[key(top(1, 0, 0))] = 0.53
	home := Extract(smallGame(), Holder{ID: "P", Home: true}, "x", we)
	if home.ActivePAs != 1 {
		t.Fatalf("active PAs = %d, want 1", home.ActivePAs)
	}
	near(t, "WPA for the home team", home.WPA, 0.03, 1e-9)
	away := Extract(smallGame(), Holder{ID: "b1", Home: false}, "x", we)
	near(t, "WPA for the away team: the other side's gain is its loss", away.WPA, -0.03, 1e-9)

	// Every plate appearance active: the changes add up to the game's whole
	// swing, from the first state to the result (a home loss, 0).
	all := smallGame()
	for i := range all {
		all[i].Tags = []string{tag}
	}
	whole := Extract(all, Holder{ID: "P", Home: true}, "x", we)
	if whole.ActivePAs != 4 {
		t.Fatalf("active PAs = %d, want 4", whole.ActivePAs)
	}
	near(t, "the whole game's WPA", whole.WPA, 0-we.p[key(top(0, 0, 0))], 1e-9)
}

func TestAnnouncementPlacement(t *testing.T) {
	we := flatWE()
	holder := Holder{ID: "h", Home: true}
	// An announcement made as a plate appearance starts is stored before
	// that plate appearance's own event: it belongs to the next one.
	atStart := []events.Event{
		pa("b1", "P", top(0, 0, 0)),
		ev(events.Out{BatterID: "b1", OutsOnPlay: 1}),
		trigger("h"),
		pa("h", "P", top(1, 0, 0)),
		ev(events.Strikeout{BatterID: "h", PitcherID: "P"}),
		ev(events.GameEnd{Away: 0, Home: 1}),
	}
	r := Extract(atStart, holder, "x", we)
	if r.Procs != 1 || r.BatActive != (Line{PA: 1, AB: 1, SO: 1}) || r.BatInactive.PA != 0 {
		t.Errorf("announced at the start: procs %d, active %+v, inactive %+v", r.Procs, r.BatActive, r.BatInactive)
	}
	// One after an event of the plate appearance (a steal, a home run) is
	// that plate appearance's.
	mid := []events.Event{
		pa("h", "P", top(0, 0, 0)),
		ev(events.HomeRun{BatterID: "h", RBI: 1}),
		trigger("h"),
		ev(events.RunScored{RunnerID: "h"}),
		pa("b2", "P", top(0, 1, 0)),
		ev(events.Out{BatterID: "b2", OutsOnPlay: 1}),
		ev(events.GameEnd{Away: 1, Home: 0}),
	}
	r = Extract(mid, holder, "x", we)
	if r.BatActive.HR != 1 || r.BatInactive.PA != 0 {
		t.Errorf("announced after the home run: active %+v, inactive %+v", r.BatActive, r.BatInactive)
	}
	// Someone else's announcement, or another ability's, isn't the holder's.
	other := []events.Event{pa("h", "P", top(0, 0, 0)), trigger("someone else"), ev(events.Strikeout{BatterID: "h"}), ev(events.GameEnd{Away: 0, Home: 1})}
	if r := Extract(other, holder, "x", we); r.Procs != 0 || r.BatActive.PA != 0 {
		t.Errorf("another player's announcement counted: %+v", r)
	}
}

// Grudge Holder: a batter who homers off the pitcher is cursed from their
// next plate appearance; their earlier ones are the comparison.
func TestExtractGrudgeHolderSplit(t *testing.T) {
	evs := []events.Event{
		pa("b2", "P", top(0, 0, 0)),
		ev(events.Walk{BatterID: "b2", PitcherID: "P"}), // before
		pa("b1", "P", top(0, 0, 0)),
		ev(events.Hit{BatterID: "b1", Kind: events.Single}), // never cursed: in neither
		pa("b2", "P", top(0, 0, 0)),
		ev(events.HomeRun{BatterID: "b2", RBI: 1}), // the curse: in neither
		pa("b2", "P", top(1, 1, 0)),
		ev(events.Strikeout{BatterID: "b2", PitcherID: "P"}), // after
		pa("b2", "Q", top(1, 1, 0)),
		ev(events.Out{BatterID: "b2", OutsOnPlay: 1}), // after, against anyone
		pa("b3", "Q", top(2, 1, 0)),
		ev(events.HomeRun{BatterID: "b3", RBI: 1}), // off another pitcher: no curse
		pa("b3", "P", top(2, 2, 0)),
		ev(events.Out{BatterID: "b3", OutsOnPlay: 1}),
		ev(events.GameEnd{Away: 2, Home: 0}),
	}
	r := Extract(evs, Holder{ID: "P", Home: true}, "grudge_holder", nil)
	if want := (Line{PA: 1, BB: 1}); r.CurseBefore != want {
		t.Errorf("before the curse = %+v, want %+v", r.CurseBefore, want)
	}
	if want := (Line{PA: 2, AB: 2, SO: 1}); r.CurseAfter != want {
		t.Errorf("after the curse = %+v, want %+v", r.CurseAfter, want)
	}
	// Another ability gets no split.
	if r := Extract(evs, Holder{ID: "P", Home: true}, "x", nil); r.CurseBefore != (Line{}) || r.CurseAfter != (Line{}) {
		t.Errorf("only Grudge Holder has a curse: %+v %+v", r.CurseBefore, r.CurseAfter)
	}
}

func TestExtractIncompleteGame(t *testing.T) {
	r := Extract(smallGame()[:6], Holder{ID: "P", Home: true}, "x", nil)
	if r.Complete {
		t.Error("a game without game_end is not complete")
	}
}
