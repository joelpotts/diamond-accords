// Package pitch resolves one pitch from ratings (E2.3): which pitch, where
// it goes, whether the batter swings, and contact, whiff, foul or fair (or
// a ball, called strike or hit-by-pitch on a take). It implements
// engine.PitchResolver; the engine applies the result to the count.
//
// Every probability is a small pure function of ratings and the count
// (this file), built on prob.LogisticAdjust, so with all-average players
// each rate equals its base in config/sim.yaml. The resolver (resolver.go)
// feeds them effective attributes from engine.PlayerSource.Eff and rolls
// them on three streams: pitch (selection, location, velocity), swing (the
// batter's decision and take outcomes) and contact (contact, foul, quality).
package pitch

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/prob"
)

// ZoneProb is the chance the pitch is in the strike zone: Control, then a
// count shift (behind in the count the pitcher comes in).
func ZoneProb(c engine.PitchConstants, control float64, balls, strikes int) float64 {
	p := prob.LogisticAdjust(c.ZoneRate.Base, c.ZoneRate.KControl, control-50)
	shift := c.ZoneRate.PerBall*float64(balls) + c.ZoneRate.PerStrike*float64(strikes)
	return prob.Sigmoid(prob.Logit(p) + shift)
}

// SwingProb is the chance the batter swings. diff = Eye − (Movement +
// Grade)/2; a good eye swings more at strikes and chases less. Two strikes
// widen the zone, 3-0 is a take, and aggressive hitters swing more.
func SwingProb(c engine.PitchConstants, inZone bool, eye, movement, grade float64, balls, strikes int, aggressiveness float64) float64 {
	term := c.SwingOutZone
	if inZone {
		term = c.SwingInZone
	}
	p := prob.LogisticAdjust(term.Base, term.KEye, eye-(movement+grade)/2)
	shift := c.SwingCount.Aggressiveness * (aggressiveness - 0.5)
	switch {
	case strikes == 2 && inZone:
		shift += c.SwingCount.TwoStrikesInZone
	case strikes == 2:
		shift += c.SwingCount.TwoStrikesOutZone
	case balls == 3 && strikes == 0:
		shift += c.SwingCount.ThreeZero
	}
	return prob.Sigmoid(prob.Logit(p) + shift)
}

// PlatoonDiff is the platoon term added to the contact diff, in rating
// points: the batter's split against the pitcher's hand, scaled by K, and a
// penalty for same-side matchups (a bonus for opposite sides).
func PlatoonDiff(c engine.PitchConstants, side, pitcherThrows domain.Hand, split float64) float64 {
	d := c.Platoon.K * split
	if side == pitcherThrows {
		return d - c.Platoon.SameHandPenalty
	}
	return d + c.Platoon.SameHandPenalty
}

// ContactProb is P(contact | swing). diff = Contact − (Movement + Velocity
// + Grade)/3 + platoon.
func ContactProb(c engine.PitchConstants, inZone bool, contact, movement, velocity, grade, platoon float64) float64 {
	term := c.ContactOutZone
	if inZone {
		term = c.ContactInZone
	}
	return prob.LogisticAdjust(term.Base, term.KContact, contact-(movement+velocity+grade)/3+platoon)
}

// FoulProb is the share of contact that goes foul. With two strikes the
// batter fights pitches off: a bonus, adjusted by AvoidK.
func FoulProb(c engine.PitchConstants, strikes int, avoidK float64) float64 {
	if strikes < 2 {
		return c.FoulShare.Base
	}
	return prob.LogisticAdjust(c.FoulShare.Base+c.FoulShare.TwoStrikeAvoidKBonus, c.FoulShare.KAvoidK, avoidK-50)
}

// HBPProb is the chance a taken inside ball hits the batter; better
// control hits fewer.
func HBPProb(c engine.PitchConstants, control float64) float64 {
	return prob.LogisticAdjust(c.HBP.Base, c.HBP.KControl, control-50)
}

// FramingProb is the chance a taken borderline ball is called a strike.
func FramingProb(c engine.PitchConstants, framing float64) float64 {
	return prob.LogisticAdjust(c.Framing.StrikeRate, c.Framing.KFraming, framing-50)
}

// Velocity is the pitch speed in mph: the rating's place in the fastball
// band, plus the pitch's offset (negative for off-speed), plus noise.
func Velocity(c engine.PitchConstants, rating, veloOff, noise float64) float64 {
	return c.Velocity.Min + (c.Velocity.Max-c.Velocity.Min)*rating/100 + veloOff + c.Velocity.SD*noise
}

// typicalContactDistance is the average distance from the middle of the
// zone (zone units) of pitches put in play. The location penalty is
// measured from it, so average contact on an average pitch scores 0.5.
const typicalContactDistance = 0.8

// ContactQuality scores fair contact 0..1 for the ball-in-play model:
// 0.5 plus noise, plus the batter's Contact against Movement and Grade,
// minus a penalty for pitches farther from the middle than usual (a bonus
// for meatballs).
func ContactQuality(c engine.PitchConstants, contact, movement, grade, distance, noise float64) float64 {
	q := 0.5 + c.ContactQuality.SD*noise + c.ContactQuality.KDiff*(contact-(movement+grade)/2)/50 -
		c.ContactQuality.LocationPenalty*(distance-typicalContactDistance)
	return prob.Clamp(q, 0, 1)
}

// selectionWeight is a pitch's weight: its Usage, with breaking stuff
// favored when the pitcher is ahead and fastballs when behind.
func selectionWeight(c engine.PitchConstants, pt domain.PitchType, balls, strikes int) float64 {
	w := pt.Usage
	fastball := pt.Kind == domain.PitchFourSeam || pt.Kind == domain.PitchSinker
	switch {
	case strikes > balls && !fastball:
		w *= c.Selection.AheadBreaking
	case balls > strikes && fastball:
		w *= c.Selection.BehindFastball
	}
	return w
}
