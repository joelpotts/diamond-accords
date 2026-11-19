package engine_test

import (
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/stats"
)

// scriptedChaos plays back the running game: one PrePitch per pitch (then
// nothing), and fixed results for pickoffs, steals and pitches getting away.
type scriptedChaos struct {
	pre        []engine.PrePitch
	pickoff    engine.PickoffOutcome
	steal      engine.StealOutcome
	away, wild bool
}

func (s *scriptedChaos) PrePitch(engine.PitchView, engine.Streams) engine.PrePitch {
	if len(s.pre) == 0 {
		return engine.PrePitch{}
	}
	p := s.pre[0]
	s.pre = s.pre[1:]
	return p
}
func (s *scriptedChaos) Pickoff(engine.PitchView, int, engine.Streams) engine.PickoffOutcome {
	return s.pickoff
}
func (s *scriptedChaos) Steal(engine.PitchView, int, engine.PitchOutcome, engine.Streams) engine.StealOutcome {
	return s.steal
}
func (s *scriptedChaos) GetAway(engine.PitchView, engine.PitchOutcome, engine.Streams) (bool, bool) {
	a := s.away
	s.away = false // once
	return a, s.wild
}

// chaosScenario plays a scripted game with a scripted running game, from
// edit's situation, and returns the events of the first half-inning.
func chaosScenario(t *testing.T, script *enginetest.Scripted, ch *scriptedChaos, edit func(s *state.GameState)) []events.Event {
	t.Helper()
	if script.Fallback == nil {
		script.Fallback = enginetest.Stub{}
	}
	setup := enginetest.Setup(1, engine.TestConstants(), script, script)
	setup.Chaos = ch
	setup.Rules.MaxInnings = 50
	g, err := engine.New(setup)
	if err != nil {
		t.Fatal(err)
	}
	g.Edit(edit)
	var all []events.Event
	for {
		evs, err := g.Next()
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, evs...)
		if slices.ContainsFunc(evs, func(e events.Event) bool { return e.Type == events.TypeInningEnd }) {
			return all
		}
	}
}

func types(evs []events.Event) []events.Type {
	var out []events.Type
	for _, e := range evs {
		out = append(out, e.Type)
	}
	return out
}

func runnerRef(id domain.PlayerID) state.RunnerRef {
	return state.RunnerRef{PlayerID: id, ResponsiblePitcher: "h9"}
}

// Strike three and the runner thrown out stealing: two outs, the strikeout
// first, then the caught stealing and his out.
func TestStrikeEmOutThrowEmOut(t *testing.T) {
	script := &enginetest.Scripted{Pitches: []engine.PitchOutcome{enginetest.Pitch(events.ResultCalledStrike)}}
	ch := &scriptedChaos{pre: []engine.PrePitch{{StealFrom: 1}}, steal: engine.StealOutcome{Out: true, TaggerID: "h6"}}
	evs := chaosScenario(t, script, ch, func(s *state.GameState) {
		s.Bases[0], s.Strikes = runnerRef("a5"), 2
	})
	got := types(evs)
	i := slices.Index(got, events.TypeStrikeout)
	if i < 0 || !slices.Equal(got[i:i+3], []events.Type{events.TypeStrikeout, events.TypeCaughtStealing, events.TypeRunnerAdvance}) {
		t.Fatalf("events %v", got)
	}
	if out := evs[i+2]; out.State.Outs != 2 || !out.Payload.(events.RunnerAdvance).Out {
		t.Errorf("after the caught stealing: %+v", out)
	}
}

// Bases loaded, a wild pitch: everyone up one, the run scores, and the
// wild_pitch follows the pitch in the same batch.
func TestBasesLoadedWildPitch(t *testing.T) {
	script := &enginetest.Scripted{Pitches: []engine.PitchOutcome{enginetest.Pitch(events.ResultBall)}}
	ch := &scriptedChaos{pre: []engine.PrePitch{{}}, away: true, wild: true}
	evs := chaosScenario(t, script, ch, func(s *state.GameState) {
		s.Bases = [3]state.RunnerRef{runnerRef("a5"), runnerRef("a6"), runnerRef("a7")}
	})
	got := types(evs)
	i := slices.Index(got, events.TypeWildPitch)
	if i < 1 || got[i-1] != events.TypePitch {
		t.Fatalf("events %v", got)
	}
	// Lead runner first: he scores, then the others move up.
	want := []events.Type{events.TypeRunnerAdvance, events.TypeRunScored, events.TypeRunnerAdvance, events.TypeRunnerAdvance}
	if !slices.Equal(got[i+1:i+5], want) || evs[i+4].State.Score.Away != 1 {
		t.Errorf("after the wild pitch: %v", got[i:i+5])
	}
}

// A pickoff for the third out isn't a pitch: the pitch count doesn't move,
// and the batter leads off the next inning.
func TestPickoffEndsTheInning(t *testing.T) {
	script := &enginetest.Scripted{}
	ch := &scriptedChaos{pre: []engine.PrePitch{{PickoffBase: 1}}, pickoff: engine.PickoffOutcome{Out: true, ReceiverID: "h3"}}
	evs := chaosScenario(t, script, ch, func(s *state.GameState) {
		s.Bases[0], s.Outs, s.Balls = runnerRef("a5"), 2, 1
	})
	got := types(evs)
	if !slices.Equal(got[len(got)-3:], []events.Type{events.TypePickoffAttempt, events.TypeRunnerAdvance, events.TypeInningEnd}) {
		t.Fatalf("events %v", got)
	}
	p := evs[len(evs)-3]
	if p.Payload.(events.PickoffAttempt).Result != events.PickoffOut || p.State.PitchCount != 0 {
		t.Errorf("pickoff %+v, pitch count %d", p.Payload, p.State.PitchCount)
	}
}

// A two-strike foul bunt is strike three.
func TestTwoStrikeFoulBunt(t *testing.T) {
	foul := enginetest.Pitch(events.ResultFoul)
	foul.Bunt = true
	script := &enginetest.Scripted{Pitches: []engine.PitchOutcome{foul}}
	ch := &scriptedChaos{pre: []engine.PrePitch{{Bunt: true}}}
	evs := chaosScenario(t, script, ch, func(s *state.GameState) { s.Strikes = 2 })
	i := slices.IndexFunc(evs, func(e events.Event) bool { return e.Type == events.TypePitch })
	p := evs[i].Payload.(events.Pitch)
	if !p.Bunt || p.Result != events.ResultFoul || p.CountAfter.Strikes != 3 || evs[i+1].Type != events.TypeStrikeout {
		t.Fatalf("pitch %+v, then %s", p, evs[i+1].Type)
	}
}

// A sacrifice bunt: the batter out, the runner up, a sacrifice{kind: bunt}
// and no at-bat in the box score.
func TestSacrificeBuntIsNoAtBat(t *testing.T) {
	script := &enginetest.Scripted{
		Pitches: []engine.PitchOutcome{enginetest.Pitch(events.ResultInPlay)},
		Plays: []engine.PlayOutcome{{
			Result: engine.ResultOut, OutKind: events.OutGround, SacBunt: true,
			BattedBall: engine.BattedBall{ExitVelo: 30, LaunchAngle: -10, HitType: events.GroundBall, Zone: "infield_in", Bunt: true},
			FielderIDs: []domain.PlayerID{"h1", "h3"},
			Moves:      []state.RunnerMove{{From: 1, To: 2}, {From: 0, To: 1, Out: true}},
		}},
	}
	setup := enginetest.Setup(1, engine.TestConstants(), script, script)
	script.Fallback = enginetest.Stub{}
	g, err := engine.New(setup)
	if err != nil {
		t.Fatal(err)
	}
	var all []events.Event
	for !slices.ContainsFunc(all, func(e events.Event) bool { return e.Type == events.TypeInningStart }) {
		evs, err := g.Next() // game_start, the lineups, the first inning_start
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, evs...)
	}
	g.Edit(func(s *state.GameState) { s.Bases[0] = runnerRef("a9") })
	for {
		evs, err := g.Next()
		if err != nil {
			break
		}
		all = append(all, evs...)
	}
	i := slices.IndexFunc(all, func(e events.Event) bool { return e.Type == events.TypeSacrifice })
	if i < 0 || all[i].Payload.(events.Sacrifice).Kind != events.SacrificeBunt {
		t.Fatalf("no sacrifice bunt in %v", types(all[:20]))
	}
	batter := all[i].Payload.(events.Sacrifice).BatterID
	box, err := stats.FromEvents(all)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range box.Batting[0] {
		if l.PlayerID == batter && (l.SH != 1 || l.PA != l.AB+l.BB+l.HBP+l.SF+l.SH) {
			t.Errorf("batter line %+v", l)
		}
	}
}
