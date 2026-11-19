package bip

import (
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/prob"
	"baseball-sim/internal/engine/trajectory"
)

// Ground balls (E2b.3): the ball's path is sampled every groundDt seconds.
// The first infielder who can be at a point by the time the ball gets there
// fields it; one who'd get there within the dive window may dive for it if
// nobody fields it cleanly before it's through the infield. A ball through
// the infield is run down by an outfielder.
const (
	groundDt      = 0.05
	groundSamples = 160 // 8 s: well past any grounder stopping or reaching the outfield
)

// groundPos is where a grounder is t seconds after contact, in feet along
// its spray line: in the air to its first bounce, then rolling and slowing.
// stopped reports it has stopped.
func groundPos(g GroundPath, firstBounceS, t float64) (float64, bool) {
	if t <= firstBounceS {
		if firstBounceS <= 0 {
			return 0, false
		}
		return g.FirstBounceFt * t / firstBounceS, false
	}
	tau := t - firstBounceS
	stopAt := g.SpeedFtS / g.DecelFtS2
	if tau >= stopAt {
		return g.FirstBounceFt + float64(g.SpeedFtS*stopAt)/2, true
	}
	return g.FirstBounceFt + float64(g.SpeedFtS*tau) - float64(g.DecelFtS2*tau*tau)/2, false
}

// ground races for a grounder.
func (rc *race) ground(bb placed) FieldingResult {
	g := bb.ground
	firstBounce := trajectory.Fly(bb.ExitVelo, bb.LaunchAngle, trajectory.Conditions{}).HangTimeS
	dive := FieldingResult{Diver: -1}
	k := 1
	for ; k <= groundSamples; k++ {
		t := float64(k) * groundDt
		s, stopped := groundPos(g, firstBounce, t)
		p := polar(s, bb.Spray)
		if s > rc.c.InfieldDepthFt {
			break
		}
		for i := range rc.def {
			if isOutfield(rc.def[i].Pos) {
				continue
			}
			need := rc.def[i].reach(p) - t
			switch {
			case need <= 0:
				return rc.fieldGrounder(FieldingResult{Kind: Fielded, Fielder: i, Diver: -1, At: p, Time: t, Margin: -need})
			case need <= rc.c.DiveWindow && !dive.Diving:
				dive = FieldingResult{Kind: Fielded, Fielder: i, Diver: i, At: p, Time: t + need, Margin: -need, Diving: true}
			}
		}
		if stopped { // a slow roller dies on the infield: whoever gets there first
			best, bestT := -1, math.Inf(1)
			for i := range rc.def {
				if t := rc.def[i].reach(p); !isOutfield(rc.def[i].Pos) && t < bestT {
					best, bestT = i, t
				}
			}
			return rc.fieldGrounder(FieldingResult{Kind: Fielded, Fielder: best, Diver: -1, At: p, Time: math.Max(bestT, t)})
		}
	}
	if dive.Diving {
		hands := rc.eff(dive.Fielder, domain.Hands)
		if rc.r.catch < prob.LogisticAdjust(rc.c.Catch.DiveStop, rc.c.Catch.HandsK, hands-50) {
			dive.Made = true
			dive.Time += rc.c.PickupS // back on his feet
			return rc.fieldGrounder(dive)
		}
	}
	// Through the infield: an outfielder runs it down along its path.
	res := FieldingResult{Kind: Hit, Diver: dive.Diver, Diving: dive.Diving, Margin: dive.Margin}
	for ; k <= groundSamples; k++ {
		t := float64(k) * groundDt
		s, stopped := groundPos(g, firstBounce, t)
		p := polar(s, bb.Spray)
		for i := range rc.def {
			if isOutfield(rc.def[i].Pos) && (rc.def[i].reach(p) <= t || stopped) {
				res.Fielder, res.At, res.Time = i, p, math.Max(t, rc.def[i].reach(p))+rc.c.PickupS
				res.Bases = rc.bases(i, p, res.Time)
				return res
			}
		}
	}
	// Still rolling after 8 s (can't happen with sane constants): the
	// nearest outfielder gets it where it is.
	s, _ := groundPos(g, firstBounce, groundSamples*groundDt)
	return rc.retrieve(bb, res, polar(s, bb.Spray), groundSamples*groundDt)
}

// fieldGrounder: a grounder fielded at r.At at r.Time. It's an error with
// the fielding-error chance (doubled on a diving stop); otherwise he
// throws to first and the throw races the batter (a throwing error only
// when the throw would have got him).
func (rc *race) fieldGrounder(r FieldingResult) FieldingResult {
	i := r.Fielder
	hands := rc.eff(i, domain.Hands)
	pErr := prob.LogisticAdjust(rc.errs.Base, rc.errs.KHands, hands-50)
	if r.Diving {
		pErr = math.Min(1, 2*pErr)
	}
	if rc.r.err < pErr {
		r.Error = events.ErrorFielding
		return r
	}
	r.ThrowFt = r.At.dist(firstBase)
	ball := r.Time + rc.transfer(i) + r.ThrowFt/rc.throwSpeed(i)
	if f := &rc.def[i]; f.Pos == domain.Pos1B {
		// The first baseman takes it to the bag himself when that's quicker.
		ball = math.Min(ball, r.Time+r.ThrowFt/f.Speed)
	}
	diff := rc.homeToFirst() - ball
	r.BatterOut = diff > 0
	r.Close = math.Abs(diff) < rc.c.CloseMargin
	if r.BatterOut {
		// Longer throws go wrong more often.
		acc := rc.eff(i, domain.ArmAccuracy)
		pThrow := prob.LogisticAdjust(rc.errs.Base*rc.errs.ThrowingShare, rc.errs.KArm, acc-50) * math.Max(0.25, r.ThrowFt/120)
		if rc.r.throw < pThrow {
			r.Error = events.ErrorThrowing
		}
	}
	return r
}
