package enginetest

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/prob"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/engine/state"
)

// Stub picks pitch results and ball-in-play outcomes at random, always
// producing valid moves, so the rules core can be exercised before the real
// models (E2.3, E2.4) exist. It covers every outcome the core handles:
// hits, home runs, ground/fly/line/pop outs, sac flies, double plays,
// doubled-off runners and errors.
type Stub struct{}

var (
	_ engine.PitchResolver = Stub{}
	_ engine.BIPResolver   = Stub{}
)

var pitchResults = []events.PitchResult{
	events.ResultBall, events.ResultCalledStrike, events.ResultSwingingStrike,
	events.ResultFoul, events.ResultInPlay, events.ResultHBP,
}
var pitchWeights = []float64{0.36, 0.16, 0.10, 0.17, 0.20, 0.01}

// ResolvePitch picks a result.
func (Stub) ResolvePitch(v engine.PitchView, streams engine.Streams) engine.PitchOutcome {
	r := streams.Stream(rng.Pitch)
	out := engine.PitchOutcome{
		Kind: domain.PitchFourSeam, Intent: "zone", Velocity: 90 + 6*r.Float64(),
		Result: pitchResults[prob.WeightedIndex(r, pitchWeights)],
	}
	out.InZone = out.Result != events.ResultBall && out.Result != events.ResultHBP
	if out.Result == events.ResultInPlay {
		out.Contact = &engine.ContactInfo{Quality: r.Float64(), PitchKind: out.Kind, BatterID: v.BatterID, PitcherID: v.PitcherID}
	}
	return out
}

type stubPlay uint8

const (
	playSingle stubPlay = iota
	playDouble
	playTriple
	playHomeRun
	playGround
	playFly
	playLine
	playPop
	playDP
	playError
)

var playWeights = []float64{0.15, 0.05, 0.01, 0.03, 0.28, 0.22, 0.06, 0.06, 0.12, 0.02}

// ResolveBIP picks an outcome that is possible in the current situation.
func (Stub) ResolveBIP(v engine.PlayView, _ engine.ContactInfo, streams engine.Streams) engine.PlayOutcome {
	r := streams.Stream(rng.BattedBall)
	runnerOn := func(b int) bool { return v.Bases[b-1] != "" }
	w := append([]float64(nil), playWeights...)
	if !runnerOn(1) || v.Outs >= 2 {
		w[playDP] = 0
	}
	kind := stubPlay(prob.WeightedIndex(r, w))
	d := v.Defense
	bb := engine.BattedBall{ExitVelo: 70 + 40*r.Float64(), LaunchAngle: 50*r.Float64() - 10, Spray: 90*r.Float64() - 45}

	switch kind {
	case playSingle, playDouble, playTriple:
		n := int(kind-playSingle) + 1
		bb.HitType, bb.Zone = events.LineDrive, "center"
		res := []engine.PlayResult{engine.ResultSingle, engine.ResultDouble, engine.ResultTriple}[n-1]
		return engine.PlayOutcome{BattedBall: bb, Result: res, FielderIDs: ids(d, domain.PosCF), Moves: advance(v, n, n)}
	case playHomeRun:
		bb.HitType, bb.Zone, bb.Distance = events.FlyBall, "left_field", 380+60*r.Float64()
		return engine.PlayOutcome{BattedBall: bb, Result: engine.ResultHomeRun, Moves: advance(v, 4, 4)}
	case playGround:
		bb.HitType, bb.Zone = events.GroundBall, "shortstop"
		return engine.PlayOutcome{BattedBall: bb, Result: engine.ResultOut, OutKind: events.OutGround,
			FielderIDs: ids(d, domain.PosSS, domain.Pos1B), Moves: []state.RunnerMove{{From: 0, To: 1, Out: true}}}
	case playFly:
		bb.HitType, bb.Zone = events.FlyBall, "deep"
		moves := []state.RunnerMove{{From: 0, To: 1, Out: true}}
		sac := runnerOn(3) && v.Outs < 2 && r.Float64() < 0.7
		if sac {
			moves = append(moves, state.RunnerMove{From: 3, To: 4})
		}
		return engine.PlayOutcome{BattedBall: bb, Result: engine.ResultOut, OutKind: events.OutFly, SacFly: sac,
			FielderIDs: ids(d, domain.PosRF), Moves: moves}
	case playLine:
		bb.HitType, bb.Zone = events.LineDrive, "up_the_middle"
		moves := []state.RunnerMove{{From: 0, To: 1, Out: true}}
		if runnerOn(1) && v.Outs < 2 && r.Float64() < 0.3 {
			moves = append(moves, state.RunnerMove{From: 1, To: 1, Out: true}) // doubled off
		}
		return engine.PlayOutcome{BattedBall: bb, Result: engine.ResultOut, OutKind: events.OutLine,
			FielderIDs: ids(d, domain.Pos2B), Moves: moves}
	case playPop:
		bb.HitType, bb.Zone = events.PopUp, "infield_in"
		return engine.PlayOutcome{BattedBall: bb, Result: engine.ResultOut, OutKind: events.OutPop,
			FielderIDs: ids(d, domain.PosC), Moves: []state.RunnerMove{{From: 0, To: 1, Out: true}}}
	case playDP:
		bb.HitType, bb.Zone = events.GroundBall, "shortstop"
		// Lead runners first: a run that crosses before a third-out force
		// doesn't count, which exercises the third-out rule.
		var moves []state.RunnerMove
		if runnerOn(3) {
			moves = append(moves, state.RunnerMove{From: 3, To: 4})
		}
		if runnerOn(2) {
			moves = append(moves, state.RunnerMove{From: 2, To: 3})
		}
		moves = append(moves, state.RunnerMove{From: 1, To: 2, Out: true, Force: true}, state.RunnerMove{From: 0, To: 1, Out: true})
		return engine.PlayOutcome{BattedBall: bb, Result: engine.ResultOut, OutKind: events.OutDP,
			FielderIDs: ids(d, domain.PosSS, domain.Pos2B, domain.Pos1B), Moves: moves}
	default: // playError
		bb.HitType, bb.Zone = events.GroundBall, "third_base_hole"
		return engine.PlayOutcome{BattedBall: bb, Result: engine.ResultReachedOnError, ErrorKind: events.ErrorFielding,
			FielderIDs: ids(d, domain.Pos3B), Moves: advance(v, 1, 1)}
	}
}

// advance moves every runner n bases (capped at home), lead runner first,
// then the batter to batterTo.
func advance(v engine.PlayView, n, batterTo int) []state.RunnerMove {
	var moves []state.RunnerMove
	for base := 3; base >= 1; base-- {
		if v.Bases[base-1] != "" {
			moves = append(moves, state.RunnerMove{From: base, To: min(base+n, state.HomePlate)})
		}
	}
	return append(moves, state.RunnerMove{From: state.Batter, To: batterTo})
}

func ids(d state.Alignment, positions ...domain.Position) []domain.PlayerID {
	out := make([]domain.PlayerID, len(positions))
	for i, p := range positions {
		out[i] = d[p]
	}
	return out
}

// Scripted plays back fixed outcomes, in order, for scenario tests. When a
// list runs out it hands over to Fallback (e.g. Stub{} to finish the game);
// with no Fallback it panics, because the scenario outran its script.
type Scripted struct {
	Pitches  []engine.PitchOutcome
	Plays    []engine.PlayOutcome
	Fallback interface {
		engine.PitchResolver
		engine.BIPResolver
	}
}

// ResolvePitch returns the next scripted pitch.
func (s *Scripted) ResolvePitch(v engine.PitchView, streams engine.Streams) engine.PitchOutcome {
	if len(s.Pitches) == 0 && s.Fallback != nil {
		return s.Fallback.ResolvePitch(v, streams)
	}
	if len(s.Pitches) == 0 {
		panic("enginetest: script has no more pitches")
	}
	p := s.Pitches[0]
	s.Pitches = s.Pitches[1:]
	if p.Result == events.ResultInPlay && p.Contact == nil {
		p.Contact = &engine.ContactInfo{Quality: 0.5, BatterID: v.BatterID, PitcherID: v.PitcherID}
	}
	return p
}

// ResolveBIP returns the next scripted play.
func (s *Scripted) ResolveBIP(v engine.PlayView, c engine.ContactInfo, streams engine.Streams) engine.PlayOutcome {
	if len(s.Plays) == 0 && s.Fallback != nil {
		return s.Fallback.ResolveBIP(v, c, streams)
	}
	if len(s.Plays) == 0 {
		panic("enginetest: script has no more plays")
	}
	p := s.Plays[0]
	s.Plays = s.Plays[1:]
	return p
}

// Pitch is a scripted pitch with the given result.
func Pitch(r events.PitchResult) engine.PitchOutcome {
	return engine.PitchOutcome{Kind: domain.PitchFourSeam, Velocity: 92, Result: r, InZone: r != events.ResultBall}
}

// Pitches repeats one result n times.
func Pitches(r events.PitchResult, n int) []engine.PitchOutcome {
	out := make([]engine.PitchOutcome, n)
	for i := range out {
		out[i] = Pitch(r)
	}
	return out
}
