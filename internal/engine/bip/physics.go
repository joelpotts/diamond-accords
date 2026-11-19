package bip

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
)

// physics resolves a ball that stayed in the park by the fielder race
// (E2b.3): a catch, a drop, a grounder fielded (an out at first, an infield
// hit or an error) or a hit by the time budget. Other runners move by the
// E2.4 rules until E2b.4.
func (r *TableResolver) physics(v engine.PlayView, bb placed, s situation, rolls [4]float64, fr fieldRolls, out engine.PlayOutcome) engine.PlayOutcome {
	c := r.c
	rc := race{run: c.Running, c: c.Fielding, errs: c.Errors, v: v, def: defense(c.Fielding, v), r: fr}
	if bb.Bunt {
		// Nobody saw it coming (E2b.6): the fielders are a step late, the
		// batter a step out of the box already.
		for i := range rc.def {
			rc.def[i].Reaction += r.bunt.FieldDelayS
		}
		rc.batterHead = r.bunt.HeadStartS
	}
	var res FieldingResult
	if bb.HitType == events.GroundBall {
		res = rc.ground(bb)
		if bb.zone.name != "infield_in" {
			// Through a hole, or one a fielder had to dive for; else at him.
			bb.zone = groundZone(bb.Spray, res.Kind == Hit || res.Diving)
			out.BattedBall.Zone = bb.zone.name
		}
	} else {
		res = rc.air(bb)
	}
	id := func(i int) domain.PlayerID { return rc.def[i].ID }
	info := &engine.FieldingInfo{}
	if res.Diving {
		info.DiverID, info.DiveMade = id(res.Diver), res.Made
	}
	out.Fielding = info
	fielder := id(res.Fielder)
	out.FielderIDs = []domain.PlayerID{fielder}

	// The infield fly rule (E2b.7): the batter is out, caught or not, and
	// nobody is forced.
	if (res.Kind == Caught || res.Kind == Dropped) &&
		IsInfieldFly(v, bb.BattedBall, !isOutfield(rc.def[res.Fielder].Pos), bb.flight.DistanceFt, res.Margin, c.Fielding) {
		out.InfieldFly = true
		if res.Kind == Dropped {
			info.FielderID = fielder
			out.Result, out.OutKind = engine.ResultOut, events.OutPop
			out.Moves = []state.RunnerMove{{From: 0, To: 1, Out: true}} // the runners hold
			return out
		}
	}

	// The runners (E2b.4).
	rs := rc.runners(rolls)
	var pl play
	switch res.Kind {
	case Caught:
		info.Caught, info.FielderID = true, fielder
		out.Result = engine.ResultOut
		if !isOutfield(rc.def[res.Fielder].Pos) && bb.zone.class >= outfieldRoutine {
			// Caught by an infielder on its way out: an infield zone.
			bb.zone = groundZone(bb.Spray, false)
			out.BattedBall.Zone = bb.zone.name
		}
		switch bb.HitType {
		case events.FlyBall:
			out.OutKind = events.OutFly
		case events.LineDrive:
			out.OutKind = events.OutLine
		default:
			out.OutKind = events.OutPop
		}
		if out.InfieldFly {
			out.OutKind = events.OutPop
		}
		out.SacFly = rc.catchRunners(&pl, rs, res, bb.HitType, bb.Bunt)
	case Dropped:
		info.FielderID = fielder
		out.Result, out.ErrorKind, out.Moves = engine.ResultReachedOnError, res.Error, errorMoves(s)
		return out
	case Fielded:
		info.FielderID = fielder
		if res.Close {
			info.Margin = events.MarginClosePlay
		}
		if res.Error != "" {
			out.Result, out.ErrorKind, out.Moves = engine.ResultReachedOnError, res.Error, errorMoves(s)
			return out
		}
		rc.groundRunners(&pl, rs, res, &out)
		if bb.Bunt && out.Result == engine.ResultOut && out.OutKind == events.OutGround {
			// A bunt out that moved a runner up: a sacrifice (E2b.6).
			for _, tm := range pl.moves {
				if tm.m.From >= 1 && tm.m.To > tm.m.From && !tm.m.Out {
					out.SacBunt = true
				}
			}
		}
	default: // Hit, OffWall
		if res.Kind == OffWall {
			info.FielderID, info.Margin = fielder, events.MarginOffWall
		}
		switch res.Bases {
		case 1:
			out.Result = engine.ResultSingle
		case 2:
			out.Result = engine.ResultDouble
		default:
			out.Result = engine.ResultTriple
		}
		air := bb.HitType != events.GroundBall
		rc.hitRunners(&pl, rs, res.Bases, res.Fielder, res.At, res.Time, air, bb.flight.HangTimeS)
	}
	out.Moves, out.Throws = pl.finish(v.Outs), pl.throws
	return out
}
