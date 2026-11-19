package bip

import (
	"math"
	"math/rand/v2"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/prob"
)

// Config is the batted-ball generator's constants (config/sim.yaml
// bip.battedBall).
type Config = engine.BattedBallConstants

// BatterView is the batter as the batted ball sees them: effective Power
// and Gap (modifiers applied), the side they bat from against this pitcher
// (switch hitters resolved) and their tendencies. Contact works through
// the contact quality (E2.3), so it isn't read again here: every read
// attribute counts as changing the roll (E8.2 debug, ability_active tags).
type BatterView struct {
	Power, Gap float64
	Bats       domain.Hand // HandL or HandR
	Traits     domain.Traits
}

// PitcherView is the pitcher. Their stuff works through the pitch's grade
// and the contact quality, so no attribute is read here.
type PitcherView struct {
	Throws domain.Hand
}

// PitchInfo is the pitch that was hit.
type PitchInfo struct {
	Kind     domain.PitchKind
	Grade    float64 // 1-100; 0 reads as 50
	Location events.Location
	Velocity float64 // mph
}

// Input is everything a batted ball depends on.
type Input struct {
	Batter   BatterView
	Pitcher  PitcherView
	Pitch    PitchInfo
	ContactQ float64 // 0..1: how square the contact was (the pitch model's contact quality, E2.3)
}

// BattedBall is the ball off the bat, classified.
type BattedBall struct {
	ExitVelo    float64 // mph
	LaunchAngle float64 // degrees; negative is into the ground
	Spray       float64 // degrees; negative is left field, ±45 the foul lines
	HitType     events.HitType
	Quality     events.Quality
	Bunt        bool // E2b.6
}

// zoneCenterFt is the middle of the strike zone's height, feet.
const zoneCenterFt = 2.5

// Generate draws a batted ball (plan §6.4, steps 1–2). It always takes
// exactly three Float64 draws from r, in this order: exit velocity, launch
// angle, spray. Each is an inverse-CDF truncated normal
// (prob.TruncNormalInv), so the draw count never depends on the values or
// the constants.
func Generate(in Input, r *rand.Rand, cfg Config) BattedBall {
	q := prob.Clamp(in.ContactQ, 0, 1)
	b := in.Batter
	grade := in.Pitch.Grade
	if grade == 0 {
		grade = 50
	}

	e := cfg.EV
	evMean := e.Base + e.PowerK*(b.Power-50)/50 + e.ContactK*(q-0.5) - e.PitchK*(grade-50)/50
	ev := prob.TruncNormalInv(r, evMean, e.SD, e.Min, e.Max)

	l := cfg.LA
	laMean := l.Base + l.TendencyK*((1-b.Traits.GroundBallPct)-0.5) + l.PitchKind[in.Pitch.Kind.String()]
	if in.Pitch.Location.Z != 0 { // unknown location: no height effect
		laMean += l.HighK * (in.Pitch.Location.Z - zoneCenterFt)
	}
	laSD := l.SD * (1 + l.WeakWiden*(1-q)) * (1 - l.GapK*(b.Gap-50)/50)
	la := prob.TruncNormalInv(r, laMean, laSD, l.Min, l.Max)

	s := cfg.Spray
	side := pullSide(b.Bats)
	spMean := side*s.PullK*b.Traits.PullPct - side*s.LateK*(1-q)
	spray := prob.TruncNormalInv(r, spMean, s.SD, -45, 45)

	ht, quality := Classify(ev, la, cfg)
	return BattedBall{ExitVelo: ev, LaunchAngle: la, Spray: spray, HitType: ht, Quality: quality}
}

// pullSide is the sign of a batter's pull field: −1 (left field) for a
// right-handed batter, +1 for a left-handed one.
func pullSide(bats domain.Hand) float64 {
	if bats == domain.HandL {
		return 1
	}
	return -1
}

// Classify buckets a batted ball (plan §6.4 step 2): the hit type by
// launch angle, and the quality by exit velocity and launch angle, checked
// in order barrel, solid, flare, under, topped, weak.
func Classify(ev, la float64, cfg Config) (events.HitType, events.Quality) {
	h := cfg.HitType
	var ht events.HitType
	switch {
	case la < h.GroundBall:
		ht = events.GroundBall
	case la < h.LineDrive:
		ht = events.LineDrive
	case la <= h.FlyBall:
		ht = events.FlyBall
	default:
		ht = events.PopUp
	}
	return ht, classifyQuality(ev, la, cfg.Quality)
}

func classifyQuality(ev, la float64, q engine.QualityCuts) events.Quality {
	if ev >= q.BarrelEV {
		widen := q.BarrelWiden * (ev - q.BarrelEV)
		lo := math.Max(q.BarrelLA[0]-widen, q.BarrelMaxLA[0])
		hi := math.Min(q.BarrelLA[1]+widen, q.BarrelMaxLA[1])
		if la >= lo && la <= hi {
			return events.QualityBarrel
		}
	}
	switch {
	case ev >= q.SolidEV && la >= q.SolidLA[0] && la <= q.SolidLA[1]:
		return events.QualitySolid
	case ev >= q.FlareEV && ev < q.SolidEV && la >= q.FlareLA[0] && la <= q.FlareLA[1]:
		return events.QualityFlare
	case la > q.UnderLA:
		return events.QualityUnder
	case la < q.ToppedLA:
		return events.QualityTopped
	}
	return events.QualityWeak
}

// Direction is where a batted ball went relative to the batter.
type Direction string

// Directions.
const (
	Pull   Direction = "pull"
	Center Direction = "center"
	Oppo   Direction = "oppo"
)

// centerBand is half the width of straightaway, degrees.
const centerBand = 15

// DirectionOf is pull, center (|spray| < 15°) or opposite field for a batter
// hitting from bats (the side they batted from; switch hitters resolved).
// For the narration tagger (E4.1) and the spray chart (E12.5).
func DirectionOf(spray float64, bats domain.Hand) Direction {
	switch {
	case math.Abs(spray) < centerBand:
		return Center
	case spray*pullSide(bats) > 0:
		return Pull
	}
	return Oppo
}

// GenerateBunt draws a bunt (E2b.6): a slow ball, down into the ground or
// popped up (pop), within ±sprayMax. Three draws, like Generate.
func GenerateBunt(r *rand.Rand, b engine.BuntTerms, pop bool, cfg Config) BattedBall {
	ev := prob.TruncNormalInv(r, b.EV[0], b.EV[1], 5, 70)
	la := prob.TruncNormalInv(r, b.LA[0], b.LA[1], -60, 9)
	if pop {
		la = prob.TruncNormalInv(r, b.PopLA[0], b.PopLA[1], 30, 85)
	}
	spray := prob.TruncNormalInv(r, 0, b.SprayMax/2, -b.SprayMax, b.SprayMax)
	ht, q := Classify(ev, la, cfg)
	return BattedBall{ExitVelo: ev, LaunchAngle: la, Spray: spray, HitType: ht, Quality: q, Bunt: true}
}
