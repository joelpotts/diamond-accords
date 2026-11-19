package bip

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/prob"
	"baseball-sim/internal/engine/trajectory"
)

// placed is a generated batted ball and where it went.
type placed struct {
	BattedBall
	flight Flight // air balls
	ground GroundPath
	zone   zone
}

// place flies a batted ball (or rolls a grounder) and puts it in a zone.
func place(c engine.BIPConstants, bb BattedBall, cond trajectory.Conditions, fence domain.FenceProfile, hole bool) placed {
	p := placed{BattedBall: bb}
	if bb.HitType == events.GroundBall {
		p.ground = Ground(bb.ExitVelo, bb.LaunchAngle, c.Trajectory)
	} else {
		p.flight = Fly(bb.ExitVelo, bb.LaunchAngle, bb.Spray, cond, fence)
	}
	p.zone = zoneOf(bb, p.flight, p.ground, hole, c.Zones)
	return p
}

// zoneMultiplier is the hit-chance multiplier for a zone class.
func zoneMultiplier(c engine.BIPConstants, z zoneClass) float64 {
	switch z {
	case infieldHole:
		return c.Zones.InfieldHole
	case outfieldRoutine:
		return c.Zones.OutfieldRoutine
	case outfieldGap:
		return c.Zones.OutfieldGap
	case outfieldLine:
		return c.Zones.OutfieldLine
	}
	return c.Zones.InfieldRoutine
}

// Probs are the outcome probabilities for one batted ball.
type Probs struct{ Single, Double, Triple, HR, Out float64 }

// FielderShift is the log-odds shift of an out from the fielder's skill:
// Range, plus Hands on grounders.
func FielderShift(c engine.BIPConstants, rangeRating, hands float64, grounder bool) float64 {
	shift := c.Fielding.KRange * (rangeRating - 50) / 50
	if grounder {
		shift += c.Fielding.KHands * (hands - 50) / 50
	}
	return shift
}

// OutcomeProbs combines the table row with the zone, the park and the
// fielder: hits scale with the zone and the park's hit factor, home runs
// with its HR factor, and the fielder's shift (FielderShift) moves outs
// against non-HR hits.
func OutcomeProbs(row engine.OutcomeRow, zoneMult float64, park domain.Park, fielderShift float64) Probs {
	hitF, hrF := park.HitFactor, park.HRFactor
	if hitF <= 0 {
		hitF = 1
	}
	if hrF <= 0 {
		hrF = 1
	}
	p := Probs{
		Single: row.Single * zoneMult * hitF, Double: row.Double * zoneMult * hitF,
		Triple: row.Triple * zoneMult * hitF, HR: row.HR * hrF,
	}
	if p.HR > 1 {
		p.HR = 1
	}
	nonHR := p.Single + p.Double + p.Triple
	if nonHR+p.HR > 1 { // renormalize the hits into what's left after home runs
		scale := (1 - p.HR) / nonHR
		p.Single, p.Double, p.Triple, nonHR = p.Single*scale, p.Double*scale, p.Triple*scale, 1-p.HR
	}
	p.Out = 1 - p.HR - nonHR

	if p.Out > 0 && p.Out < 1 && nonHR > 0 && fielderShift != 0 {
		out := prob.Sigmoid(prob.Logit(p.Out) + fielderShift)
		scale := (1 - p.HR - out) / nonHR
		p.Single, p.Double, p.Triple, p.Out = p.Single*scale, p.Double*scale, p.Triple*scale, out
	}
	return p
}
