package bip

import (
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
)

// IsInfieldFly is the infield fly rule (E2b.7, official rule 5.09(a)(5)):
// with the rule on, fewer than two outs and runners on first and second (or
// the bases loaded), a fair fly ball or pop-up (not a line drive, not a
// bunt) an infielder can catch with ordinary effort: the fielder taking it
// is an infielder, or it comes down within infieldFlyFt, with margin
// seconds to spare (at least comfortMargin). The batter is out, caught or
// not, and the runners aren't forced. Pure: no draws.
func IsInfieldFly(v engine.PlayView, bb BattedBall, infielder bool, landingFt, margin float64, f engine.Fielding) bool {
	switch {
	case !v.InfieldFly, v.Outs >= 2, v.Bases[0] == "" || v.Bases[1] == "":
		return false
	case bb.Bunt, bb.HitType != events.PopUp && bb.HitType != events.FlyBall:
		return false
	case !infielder && landingFt > f.InfieldFlyFt:
		return false
	}
	return margin >= f.ComfortMargin
}
