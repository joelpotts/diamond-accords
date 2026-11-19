package bip

import (
	"math"
	"math/rand/v2"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/prob"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/engine/trajectory"
)

// TableResolver resolves balls in play from the outcome table. Stateless
// apart from its constants.
type TableResolver struct {
	c    engine.BIPConstants
	bunt engine.BuntTerms // E2b.6
}

var (
	_ engine.BIPResolver         = (*TableResolver)(nil)
	_ engine.BattedBallGenerator = (*TableResolver)(nil)
)

// GenerateBattedBall draws the ball off the bat (E2b.1: three draws from
// the batted-ball stream), so the engine can show it to ContactMade hooks
// before ResolveBIP flies it (E10.3).
func (r *TableResolver) GenerateBattedBall(v engine.PlayView, ci engine.ContactInfo, streams engine.Streams) engine.BattedBall {
	b := r.generate(v, ci, streams.Stream(rng.BattedBall))
	return engine.BattedBall{ExitVelo: b.ExitVelo, LaunchAngle: b.LaunchAngle, Spray: b.Spray, HitType: b.HitType, Quality: b.Quality, Bunt: b.Bunt}
}

// NewTableResolver returns a resolver using c (validated with the rest of
// the constants by engine.New).
func NewTableResolver(c engine.BIPConstants) *TableResolver { return &TableResolver{c: c} }

// WithBunts sets how bunts come off the bat (E2b.6).
func (r *TableResolver) WithBunts(b engine.BuntTerms) *TableResolver {
	r.bunt = b
	return r
}

// generate draws the ball off the bat: a bunt or a swing.
func (r *TableResolver) generate(v engine.PlayView, ci engine.ContactInfo, bs *rand.Rand) BattedBall {
	if ci.Bunt {
		return GenerateBunt(bs, r.bunt, ci.BuntPop, r.c.BattedBall)
	}
	return Generate(BIPInput(v, ci), bs, r.c.BattedBall)
}

// sacFlyDepth is the chance a runner on third tags and scores on a fly
// out, by how far it carried, and whether it was deep (a runner on second
// may tag too).
func (r *TableResolver) sacFlyDepth(distance float64) (chance float64, deep bool) {
	d := r.c.Advance.SacFly
	switch {
	case distance >= d.DeepFt:
		return d.Deep, true
	case distance >= d.MediumFt:
		return d.Medium, false
	}
	return d.Shallow, false
}

// BIPInput is the batted ball's input for a play: effective attributes, the
// batting side and the pitch.
func BIPInput(v engine.PlayView, ci engine.ContactInfo) Input {
	batter, pitcher := v.Players.Player(v.BatterID), v.Players.Player(v.PitcherID)
	return Input{
		Batter: BatterView{
			Power: v.Players.Eff(v.BatterID, domain.Power), Gap: v.Players.Eff(v.BatterID, domain.Gap),
			Bats: v.BattingSide, Traits: batter.Traits,
		},
		Pitcher:  PitcherView{Throws: pitcher.Throws},
		Pitch:    PitchInfo{Kind: ci.PitchKind, Grade: ci.Grade, Location: ci.Location, Velocity: ci.Velocity},
		ContactQ: ci.Quality,
	}
}

// ResolveBIP turns fair contact into a play. Draw counts are fixed per
// stream: 5 batted-ball (the batted ball's 3, the hole, the outcome), 3
// fielding and 4 running rolls. The flight is a table lookup: no draws.
//
// Home runs: in table mode the outcome table decides them (the flight
// only gives the distance and zone); in physics mode the fence does
// (E2b.2), and the table decides the rest as if the ball stayed in the
// park.
func (r *TableResolver) ResolveBIP(v engine.PlayView, ci engine.ContactInfo, streams engine.Streams) engine.PlayOutcome {
	c := r.c
	eff := func(id domain.PlayerID, a domain.AttrID) float64 { return float64(v.Players.Eff(id, a)) }

	// Batted-ball stream: the batted ball (3 draws), a grounder through a
	// hole (1) and the outcome (1).
	bs := streams.Stream(rng.BattedBall)
	var gen BattedBall
	if b := ci.Batted; b != nil { // generated already, from the same stream (GenerateBattedBall)
		gen = BattedBall{ExitVelo: b.ExitVelo, LaunchAngle: b.LaunchAngle, Spray: b.Spray, HitType: b.HitType, Quality: b.Quality, Bunt: b.Bunt}
	} else {
		gen = r.generate(v, ci, bs)
	}
	hole := bs.Float64() < HoleChance(c, gen.ExitVelo)
	outcomeRoll := bs.Float64()
	cond := Conditions(c.Trajectory, v.Park, v.Players.Param(CarryParam))
	bb := place(c, gen, cond, v.Park.Dimensions, hole)

	// Fielding stream: 3 draws. The table: error chance, error kind, one
	// spare. The fielder race: catch (or diving stop), fielding error,
	// throwing error.
	fs := streams.Stream(rng.Fielding)
	f1, f2, f3 := fs.Float64(), fs.Float64(), fs.Float64()

	// Running stream: one roll per base plus one spare (4 draws).
	rs := streams.Stream(rng.Running)
	rolls := [4]float64{rs.Float64(), rs.Float64(), rs.Float64(), rs.Float64()}

	out := engine.PlayOutcome{BattedBall: engine.BattedBall{
		ExitVelo: bb.ExitVelo, LaunchAngle: bb.LaunchAngle, Spray: bb.Spray,
		HitType: bb.HitType, Quality: bb.Quality, Zone: bb.zone.name, Bunt: bb.Bunt,
	}}
	s := situation{outs: v.Outs}
	for i, id := range v.Bases {
		if id != "" {
			s.on[i] = true
			s.speed[i] = (eff(id, domain.Speed)+eff(id, domain.BaseRunning))/2 - 50
		}
	}

	if c.Model == engine.BIPModelPhysics {
		if bb.flight.HR {
			out.Result = engine.ResultHomeRun
			out.BattedBall.Distance, out.BattedBall.Zone = homeRun(c, bb)
			out.OverFenceFt = bb.flight.DistanceFt - bb.flight.FenceFt
			out.Moves = clearBases(s, 4)
			return out
		}
		return r.physics(v, bb, s, rolls, fieldRolls{catch: f1, err: f2, throw: f3}, out)
	}

	errRoll, errKindRoll := f1, f2
	fielderID := v.Defense[bb.zone.fielder]
	grounder := bb.HitType == events.GroundBall
	shift := FielderShift(c, eff(fielderID, domain.Range), eff(fielderID, domain.Hands), grounder)
	row := c.Outcome(string(bb.HitType), string(bb.Quality))
	p := OutcomeProbs(row, zoneMultiplier(c, bb.zone.class), v.Park, shift)

	gapOrLine := bb.zone.class == outfieldGap || bb.zone.class == outfieldLine || bb.zone.class == infieldHole
	retriever := []domain.PlayerID{v.Defense[bb.zone.retriever]}

	// The infield fly rule, table mode (E2b.7): a pop-up to the infield.
	if bb.HitType == events.PopUp && bb.zone.class <= infieldHole &&
		IsInfieldFly(v, bb.BattedBall, true, bb.flight.DistanceFt, c.Fielding.ComfortMargin, c.Fielding) {
		out.Result, out.OutKind, out.InfieldFly = engine.ResultOut, events.OutPop, true
		out.FielderIDs = []domain.PlayerID{fielderID}
		out.Moves = []state.RunnerMove{{From: 0, To: 1, Out: true}}
		return out
	}

	switch x := outcomeRoll; {
	case x < p.Single:
		out.Result, out.FielderIDs = engine.ResultSingle, retriever
		out.Moves = singleMoves(c, s, gapOrLine, rolls)
		return out
	case x < p.Single+p.Double:
		out.Result, out.FielderIDs = engine.ResultDouble, retriever
		out.Moves = doubleMoves(c, s, gapOrLine, rolls)
		return out
	case x < p.Single+p.Double+p.Triple:
		out.Result, out.FielderIDs = engine.ResultTriple, retriever
		out.Moves = clearBases(s, 3)
		return out
	case x < p.Single+p.Double+p.Triple+p.HR:
		out.Result = engine.ResultHomeRun
		out.BattedBall.Distance, out.BattedBall.Zone = homeRun(c, bb)
		out.OverFenceFt = bb.flight.DistanceFt - bb.flight.FenceFt
		out.Moves = clearBases(s, 4)
		return out
	}

	// An out, unless the fielder errs.
	errKind, errChance := events.ErrorFielding, prob.LogisticAdjust(c.Errors.Base, c.Errors.KHands, eff(fielderID, domain.Hands)-50)
	if grounder && errKindRoll < c.Errors.ThrowingShare {
		errKind = events.ErrorThrowing
		errChance = prob.LogisticAdjust(c.Errors.Base, c.Errors.KArm, eff(fielderID, domain.ArmAccuracy)-50)
	}
	if errRoll < errChance {
		out.Result, out.ErrorKind = engine.ResultReachedOnError, errKind
		out.FielderIDs = []domain.PlayerID{fielderID}
		out.Moves = errorMoves(s)
		return out
	}

	out.Result = engine.ResultOut
	switch bb.HitType {
	case events.GroundBall:
		groundOut(c, v, s, bb.zone.fielder, rolls, &out)
	case events.FlyBall:
		depth, deep := r.sacFlyDepth(bb.flight.DistanceFt)
		out.OutKind, out.FielderIDs = events.OutFly, []domain.PlayerID{fielderID}
		out.Moves, out.SacFly = flyOutMoves(c, s, depth, deep, rolls)
	case events.LineDrive:
		out.OutKind, out.FielderIDs = events.OutLine, []domain.PlayerID{fielderID}
		out.Moves = lineOutMoves(c, s, rolls)
	default:
		out.OutKind, out.FielderIDs = events.OutPop, []domain.PlayerID{fielderID}
		out.Moves = lineOutMoves(c, situation{outs: 2}, rolls) // just the catch
	}
	return out
}

// pivotFor is who takes the throw at second: the shortstop on balls to
// the right side, the second baseman otherwise.
func pivotFor(fielder domain.Position) domain.Position {
	if fielder == domain.Pos2B || fielder == domain.Pos1B {
		return domain.PosSS
	}
	return domain.Pos2B
}

// homeRun is how far a home run went and where it left the park. In
// physics mode the flight cleared the fence; in table mode the table
// decided it, so it's reported at least a few feet past the fence even
// if its flight fell short. The zone is the outfield band, or the upper
// deck far past the fence.
func homeRun(c engine.BIPConstants, bb placed) (distance float64, zone string) {
	f := bb.flight
	if bb.HitType == events.GroundBall { // a table home run on a grounder: can't happen with the committed table
		f = Fly(bb.ExitVelo, 25, bb.Spray, trajectory.Conditions{}, domain.FenceProfile{})
	}
	distance = math.Max(f.DistanceFt, f.FenceFt+5)
	zone = outfieldZone(bb.Spray, c.Zones.Outfield).name
	if distance > f.FenceFt+c.Zones.UpperDeckFt {
		zone = "upper_deck"
	}
	return math.Round(distance), zone
}

// HoleChance is the chance a grounder finds a hole: groundHoleShare at the
// mean exit velocity, more for harder-hit balls (zones.holeEVK per 10 mph).
func HoleChance(c engine.BIPConstants, ev float64) float64 {
	return prob.Sigmoid(prob.Logit(c.Zones.GroundHoleShare) + c.Zones.HoleEVK*(ev-c.BattedBall.EV.Base)/10)
}

// groundOut is a ground-ball out by the fielder at pos: a double play, a
// force at second or the out at first (E2.4 rules, until E2b.4).
func groundOut(c engine.BIPConstants, v engine.PlayView, s situation, pos domain.Position, rolls [4]float64, out *engine.PlayOutcome) {
	fielderID := v.Defense[pos]
	dp := prob.LogisticAdjust(c.Advance.DoublePlay.Base, c.Advance.DoublePlay.KControl,
		(v.Players.Eff(fielderID, domain.Hands)+v.Players.Eff(fielderID, domain.ArmStrength))/2-v.Players.Eff(v.BatterID, domain.Speed))
	moves, kind := groundOutMoves(c, s, dp, rolls)
	out.Result, out.Moves = engine.ResultOut, moves
	pivot := v.Defense[pivotFor(pos)]
	first := v.Defense[domain.Pos1B]
	switch kind {
	case groundDP:
		out.OutKind, out.FielderIDs = events.OutDP, []domain.PlayerID{fielderID, pivot, first}
	case groundForce:
		out.OutKind, out.FielderIDs = events.OutForce, []domain.PlayerID{fielderID, pivot}
	default:
		out.OutKind, out.FielderIDs = events.OutGround, []domain.PlayerID{fielderID}
		if fielderID != first {
			out.FielderIDs = append(out.FielderIDs, first)
		}
	}
}
