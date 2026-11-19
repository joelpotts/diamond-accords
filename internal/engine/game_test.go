package engine_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
)

// play runs a game to the end, checking invariants after every event.
func play(t *testing.T, setup engine.Setup) []events.Event {
	t.Helper()
	return enginetest.RunGame(t, setup)
}

func stubSetup(seed uint64) engine.Setup {
	return enginetest.Setup(seed, engine.TestConstants(), enginetest.Stub{}, enginetest.Stub{})
}

// AC (plan): invariants hold after every event of 1,000 random games. The
// same games show that the situations the rules cover actually happen.
func TestInvariantsOver1000Games(t *testing.T) {
	n := 1000
	if testing.Short() {
		n = 100
	}
	seen := map[string]int{}
	for seed := range uint64(n) {
		evs := play(t, stubSetup(seed))
		end := evs[len(evs)-1].Payload.(events.GameEnd)
		if end.WalkOff {
			seen["walk-off"]++
		}
		if end.Innings > 9 {
			seen["extra innings"]++
		}
		pitcherBatted, bottom9 := false, false
		for _, ev := range evs {
			switch p := ev.Payload.(type) {
			case events.PlateAppearanceStart:
				if p.BatterID == "a9" || p.BatterID == "h9" {
					pitcherBatted = true
				}
			case events.InningStart:
				if p.Inning == 9 && p.Half == events.Bottom {
					bottom9 = true
				}
			case events.Out:
				if p.Kind == events.OutDP {
					seen["double play"]++
				}
			case events.Sacrifice:
				seen["sac fly"]++
			case events.Error:
				seen["error"]++
			case events.HitByPitch:
				seen["hit by pitch"]++
			}
		}
		if pitcherBatted {
			seen["pitcher batted"]++
		}
		if !bottom9 && end.Home > end.Away && !end.WalkOff {
			seen["no bottom of the 9th"]++
		}
	}
	for _, want := range []string{"walk-off", "extra innings", "double play", "sac fly", "error",
		"hit by pitch", "pitcher batted", "no bottom of the 9th"} {
		if seen[want] == 0 {
			t.Errorf("no game had a %s", want)
		}
	}
	t.Logf("%d games: %v", n, seen)
}

func TestSameSeedSameGame(t *testing.T) {
	encode := func(evs []events.Event) string {
		b, err := json.Marshal(evs)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	a, b := encode(play(t, stubSetup(7))), encode(play(t, stubSetup(7)))
	if a != b {
		t.Fatal("same seed produced different games")
	}
	if a == encode(play(t, stubSetup(8))) {
		t.Fatal("different seeds produced the same game")
	}
}

func TestGameFlow(t *testing.T) {
	g, err := engine.New(stubSetup(3))
	if err != nil {
		t.Fatal(err)
	}
	first, _ := g.Next()
	if len(first) != 2 || first[0].Type != events.TypeGameStart || first[0].Seq != 1 ||
		first[1].Type != events.TypeLineupsAnnounced || first[1].Seq != 2 {
		t.Fatalf("first beat = %v", first)
	}
	start := first[0].Payload.(events.GameStart)
	if start.Seed != 3 || start.EngineVersion == "" || start.ParkName != "home Park" {
		t.Errorf("game_start = %+v", start)
	}
	lineups := first[1].Payload.(events.LineupsAnnounced)
	if len(lineups.Away.Entries) != 9 || lineups.Away.Entries[8].Position != domain.PosP {
		t.Errorf("away lineup = %+v", lineups.Away)
	}
	if evs, _ := g.Next(); evs[0].Type != events.TypeInningStart {
		t.Errorf("second beat = %v", evs[0].Type)
	}
	if evs, _ := g.Next(); evs[0].Type != events.TypePlateAppearanceStart {
		t.Errorf("third beat = %v", evs[0].Type)
	}

	for {
		if _, err := g.Next(); err != nil {
			break
		}
	}
	for range 3 {
		if _, err := g.Next(); !errors.Is(err, engine.ErrGameOver) {
			t.Fatalf("after game_end: %v", err)
		}
	}
	if !g.State().Over {
		t.Error("state not over")
	}
}

// scenario starts a scripted game at a given situation and runs it to the
// end. It returns all events and the final state.
func scenario(t *testing.T, rules engine.RuleSet, script *enginetest.Scripted, edit func(s *state.GameState)) ([]events.Event, state.GameState) {
	t.Helper()
	if script.Fallback == nil {
		script.Fallback = enginetest.Stub{} // play out the rest of the game
	}
	setup := enginetest.Setup(1, engine.TestConstants(), script, script)
	rules.MaxInnings = 50
	setup.Rules = rules
	g, err := engine.New(setup)
	if err != nil {
		t.Fatal(err)
	}
	g.Edit(edit)
	var all []events.Event
	for {
		evs, err := g.Next()
		if errors.Is(err, engine.ErrGameOver) {
			return all, g.State()
		}
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, evs...)
	}
}

func count(evs []events.Event, typ events.Type) int {
	n := 0
	for _, ev := range evs {
		if ev.Type == typ {
			n++
		}
	}
	return n
}

func last(evs []events.Event) events.Event { return evs[len(evs)-1] }

func runner(id domain.PlayerID) state.RunnerRef {
	return state.RunnerRef{PlayerID: id, ResponsiblePitcher: "a9"}
}

// bottom9Tied: bottom of the 9th, 3-3, home batting with h2 up.
func bottom9Tied(s *state.GameState) {
	s.Inning, s.Half = 9, state.Bottom
	s.Score = [2]int{3, 3}
	s.BatterIdx[state.Home] = 1
}

func inPlay() []engine.PitchOutcome { return enginetest.Pitches(events.ResultInPlay, 1) }

func TestWalkOffSingle(t *testing.T) {
	script := &enginetest.Scripted{Pitches: inPlay(), Plays: []engine.PlayOutcome{{
		Result: engine.ResultSingle, FielderIDs: []domain.PlayerID{"a7"},
		Moves: []state.RunnerMove{{From: 3, To: 4}, {From: 1, To: 3}, {From: 0, To: 1}},
	}}}
	evs, st := scenario(t, engine.DefaultRules(), script, func(s *state.GameState) {
		bottom9Tied(s)
		s.Bases[0], s.Bases[2] = runner("h7"), runner("h8")
	})
	end := last(evs).Payload.(events.GameEnd)
	if count(evs, events.TypeRunScored) != 1 || !end.WalkOff || end.Home != 4 || end.Away != 3 || end.WinnerTeamID != "home" {
		t.Errorf("runs %d, game_end %+v", count(evs, events.TypeRunScored), end)
	}
	if count(evs, events.TypeInningEnd) != 0 {
		t.Error("a walk-off doesn't end the inning")
	}
	if got := st.LineScore[state.Home]; got[len(got)-1] != 1 {
		t.Errorf("home line score %v", got)
	}
}

func TestWalkOffGrandSlam(t *testing.T) {
	script := &enginetest.Scripted{Pitches: inPlay(), Plays: []engine.PlayOutcome{{
		Result: engine.ResultHomeRun, BattedBall: engine.BattedBall{Distance: 412.4},
		Moves: []state.RunnerMove{{From: 3, To: 4}, {From: 2, To: 4}, {From: 1, To: 4}, {From: 0, To: 4}},
	}}}
	evs, _ := scenario(t, engine.DefaultRules(), script, func(s *state.GameState) {
		bottom9Tied(s)
		s.Bases = [3]state.RunnerRef{runner("h6"), runner("h7"), runner("h8")}
	})
	end := last(evs).Payload.(events.GameEnd)
	if count(evs, events.TypeRunScored) != 4 || end.Home != 7 || !end.WalkOff {
		t.Errorf("runs %d, game_end %+v", count(evs, events.TypeRunScored), end)
	}
	for _, ev := range evs {
		if hr, ok := ev.Payload.(events.HomeRun); ok && (hr.RBI != 4 || hr.Distance != 412 || ev.Importance != 3) {
			t.Errorf("home_run %+v importance %d", hr, ev.Importance)
		}
	}
}

func TestNoBottomNinthWhenHomeLeads(t *testing.T) {
	script := &enginetest.Scripted{Pitches: enginetest.Pitches(events.ResultSwingingStrike, 3)}
	evs, _ := scenario(t, engine.DefaultRules(), script, func(s *state.GameState) {
		s.Inning, s.Half, s.Outs = 9, state.Top, 2
		s.Score = [2]int{2, 3}
	})
	types := []events.Type{}
	for _, ev := range evs[len(evs)-3:] {
		types = append(types, ev.Type)
	}
	if strings.Join(toStrings(types), ",") != "strikeout,inning_end,game_end" {
		t.Errorf("ending = %v", types)
	}
	if count(evs, events.TypeInningStart) != 0 {
		t.Error("the bottom of the 9th was played")
	}
	if last(evs).Payload.(events.GameEnd).WalkOff {
		t.Error("not a walk-off")
	}
}

func toStrings(ts []events.Type) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = string(t)
	}
	return out
}

// After a scoreless bottom of the 9th, play goes to the 10th, with an
// automatic runner on second only when the rule is on.
func TestExtraInnings(t *testing.T) {
	for _, autoRunner := range []bool{false, true} {
		// Three strikeouts end the 9th; three more retire the top of the 10th
		// (the auto runner is stranded); then a walk-off homer.
		script := &enginetest.Scripted{
			Pitches: append(enginetest.Pitches(events.ResultCalledStrike, 18), inPlay()...),
			Plays: []engine.PlayOutcome{{Result: engine.ResultHomeRun,
				Moves: []state.RunnerMove{{From: 2, To: 4}, {From: 0, To: 4}}}},
		}
		if !autoRunner {
			script.Plays[0].Moves = script.Plays[0].Moves[1:]
		}
		rules := engine.DefaultRules()
		rules.ExtraInningRunner = autoRunner
		evs, _ := scenario(t, rules, script, bottom9Tied)

		var tenth []events.Event
		for _, ev := range evs {
			if ev.Type == events.TypeInningStart && ev.SimTime.Inning == 10 {
				tenth = append(tenth, ev)
			}
		}
		if len(tenth) != 2 {
			t.Fatalf("auto runner %v: %d half-innings in the 10th", autoRunner, len(tenth))
		}
		onSecond := tenth[0].State.Bases[1]
		if autoRunner != (onSecond != "") {
			t.Errorf("auto runner %v: runner on second at the start of the 10th = %q", autoRunner, onSecond)
		}
		// a1 leads off the 10th for the away team, so the batter due up last
		// in the previous inning was a9 (the pitcher).
		if autoRunner && onSecond != "a9" {
			t.Errorf("auto runner is %s, want a9", onSecond)
		}
		end := last(evs).Payload.(events.GameEnd)
		if end.Innings != 10 || !end.WalkOff {
			t.Errorf("auto runner %v: game_end %+v", autoRunner, end)
		}
	}
}

func TestDoublePlayEndingTheInningCancelsTheRun(t *testing.T) {
	script := &enginetest.Scripted{
		Pitches: append(inPlay(), enginetest.Pitches(events.ResultCalledStrike, 3)...),
		Plays: []engine.PlayOutcome{{
			Result: engine.ResultOut, OutKind: events.OutDP, FielderIDs: []domain.PlayerID{"h2", "h7", "h3"},
			Moves: []state.RunnerMove{{From: 3, To: 4}, {From: 1, To: 2, Out: true, Force: true}, {From: 0, To: 1, Out: true}},
		}},
	}
	evs, _ := scenario(t, engine.DefaultRules(), script, func(s *state.GameState) {
		s.Inning, s.Half, s.Outs = 5, state.Top, 1 // a1 is up
		s.Bases[0], s.Bases[2] = runner("a5"), runner("a7")
	})
	for _, ev := range evs {
		if ev.SimTime.Inning == 5 && ev.SimTime.Half == events.Top && ev.Type == events.TypeRunScored {
			t.Fatal("a run scored on an inning-ending double play")
		}
		if out, ok := ev.Payload.(events.Out); ok && (out.OutsOnPlay != 2 || ev.Importance != 2) {
			t.Errorf("out %+v importance %d", out, ev.Importance)
		}
		if ev.Type == events.TypeInningEnd && ev.SimTime.Inning == 5 && ev.SimTime.Half == events.Top {
			// The cancelled run's runner never scored: he is left on third.
			if ev.State.Outs != 3 || ev.Payload.(events.InningEnd).LeftOnBase != 1 {
				t.Errorf("inning_end state %+v payload %+v", ev.State, ev.Payload)
			}
			break
		}
	}
}

func TestWalkAndHBPEvents(t *testing.T) {
	// Runner on first; ball four, then the next batter is hit by a pitch.
	script := &enginetest.Scripted{Pitches: append(enginetest.Pitches(events.ResultBall, 4), enginetest.Pitch(events.ResultHBP))}
	g, err := engine.New(enginetest.Setup(1, engine.TestConstants(), script, script))
	if err != nil {
		t.Fatal(err)
	}
	g.Edit(func(s *state.GameState) { s.Bases[0] = runner("a5") })
	var evs []events.Event
	for count(evs, events.TypeHitByPitch) == 0 {
		b, err := g.Next()
		if err != nil {
			t.Fatal(err)
		}
		evs = append(evs, b...)
	}
	for _, ev := range evs {
		if ev.Type == events.TypeWalk && ev.State.Balls != 4 {
			t.Errorf("walk snapshot count %d-%d, want ball four showing", ev.State.Balls, ev.State.Strikes)
		}
	}
	final := g.State()
	if got := final.Runners(); got != [3]domain.PlayerID{"a2", "a1", "a5"} {
		t.Errorf("after walk + HBP with a runner on first: bases %v, want a2, a1, a5", got)
	}
}

func TestNewValidatesSetup(t *testing.T) {
	good := func() engine.Setup { return stubSetup(1) }
	if _, err := engine.New(good()); err != nil {
		t.Fatalf("valid setup rejected: %v", err)
	}
	tests := map[string]func(s *engine.Setup){
		"empty game ID":     func(s *engine.Setup) { s.GameID = "" },
		"no resolvers":      func(s *engine.Setup) { s.Pitch, s.BIP = nil, nil },
		"zero innings":      func(s *engine.Setup) { s.Rules.Innings = 0 },
		"same team twice":   func(s *engine.Setup) { s.Home = s.Away },
		"invalid constants": func(s *engine.Setup) { s.Constants.Pitch.ZoneRate.Base = 1.5; s.Version = engine.Version(s.Constants) },
		"version mismatch": func(s *engine.Setup) {
			s.Constants.Pitch.HBP.Base = 0.004 // replaying with changed constants
		},
		"eight-man roster": func(s *engine.Setup) {
			s.Away.Team.Roster = s.Away.Team.Roster[:8]
		},
		"player data missing": func(s *engine.Setup) {
			delete(s.Home.Players, "h4")
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			s := good()
			s.Away.Players = clonePlayers(s.Away.Players)
			s.Home.Players = clonePlayers(s.Home.Players)
			mutate(&s)
			if _, err := engine.New(s); err == nil {
				t.Error("accepted")
			}
		})
	}
	s := good()
	s.Constants.Pitch.HBP.Base = 0.004
	if _, err := engine.New(s); !errors.Is(err, engine.ErrVersionMismatch) {
		t.Errorf("version mismatch error = %v", err)
	}
}

func clonePlayers(m map[domain.PlayerID]domain.Player) map[domain.PlayerID]domain.Player {
	out := make(map[domain.PlayerID]domain.Player, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func TestTeamSnapshotIsACopy(t *testing.T) {
	team, players := enginetest.Team("x", "x")
	ts, err := engine.NewTeamSnapshot(team, players)
	if err != nil {
		t.Fatal(err)
	}
	players[0].Attrs.Set(domain.Contact, 99)
	team.Lineup[0].PlayerID = "changed"
	if ts.Players["x1"].Attrs.Get(domain.Contact) == 99 || ts.Lineup()[0].PlayerID != "x1" {
		t.Error("snapshot shares memory with its source")
	}
	if ts.Pitcher() != "x9" {
		t.Errorf("pitcher = %s", ts.Pitcher())
	}
}

func TestStateIsACopy(t *testing.T) {
	g, _ := engine.New(stubSetup(1))
	for range 40 {
		if _, err := g.Next(); err != nil {
			t.Fatal(err)
		}
	}
	st := g.State()
	st.Score[0] = 99
	st.LineScore[0] = append(st.LineScore[0], 99)
	if g.State().Score[0] == 99 || len(g.State().LineScore[0]) == len(st.LineScore[0]) {
		t.Error("State() exposes engine memory")
	}
}

func TestInvalidOutcomeIsAnError(t *testing.T) {
	script := &enginetest.Scripted{Pitches: inPlay(), Plays: []engine.PlayOutcome{{
		Result: engine.ResultSingle, Moves: []state.RunnerMove{{From: 2, To: 3}, {From: 0, To: 1}}, // nobody on second
	}}}
	setup := enginetest.Setup(1, engine.TestConstants(), script, script)
	g, _ := engine.New(setup)
	g.Edit(func(*state.GameState) {})
	if _, err := g.Next(); err != nil { // PA start
		t.Fatal(err)
	}
	before := g.State()
	if _, err := g.Next(); err == nil || !strings.Contains(err.Error(), "no runner on base 2") {
		t.Fatalf("err = %v", err)
	}
	after := g.State()
	if after.Score != before.Score || after.Runners() != before.Runners() {
		t.Error("a rejected play moved runners or scored")
	}
}
