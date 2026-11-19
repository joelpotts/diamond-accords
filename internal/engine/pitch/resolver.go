package pitch

import (
	"math"
	"math/rand/v2"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/prob"
	"baseball-sim/internal/engine/rng"
)

// Strike-zone geometry, for reporting locations in feet (the event
// contract) from zone units (|x|, |z| <= 1 is the zone).
const (
	halfZoneWidthFt  = 0.83 // half the plate plus the ball
	zoneCenterFt     = 2.5
	halfZoneHeightFt = 1.0
)

// Resolver resolves pitches from ratings. It is stateless apart from its
// constants, so one Resolver serves every game.
type Resolver struct {
	c    engine.PitchConstants
	bunt *engine.BuntTerms // nil: a batter who squares around swings away
}

var _ engine.PitchResolver = (*Resolver)(nil)

// NewResolver returns a resolver using c (validated with the rest of the
// constants by engine.New).
func NewResolver(c engine.PitchConstants) *Resolver { return &Resolver{c: c} }

// WithBunts lets batters bunt when they square around (E2b.6).
func (r *Resolver) WithBunts(b engine.BuntTerms) *Resolver {
	r.bunt = &b
	return r
}

// defaultPitch is thrown by a pitcher with no repertoire (never generated;
// a safety net so a bad roster can't crash a game).
var defaultPitch = domain.PitchType{Kind: domain.PitchFourSeam, Grade: 50, Usage: 1}

// ResolvePitch resolves one pitch. Each stream gets the same number of
// draws on every pitch, whatever happens, so changing one step (say, the
// swing model) never shifts another's rolls.
func (r *Resolver) ResolvePitch(v engine.PitchView, streams engine.Streams) engine.PitchOutcome {
	c := r.c
	eff := func(id domain.PlayerID, a domain.AttrID) float64 { return float64(v.Players.Eff(id, a)) }
	pitcher, batter := v.Players.Player(v.PitcherID), v.Players.Player(v.BatterID)

	control, movement := eff(v.PitcherID, domain.Control), eff(v.PitcherID, domain.Movement)
	if v.Bases[1] != "" || v.Bases[2] != "" { // runners in scoring position
		adj := (eff(v.PitcherID, domain.Composure) - 50) * c.ComposureK
		control += adj
		movement += adj
	}

	// Pitch stream: 8 draws (selection, in-zone, location 4 uniform + 1 normal, velocity 1 normal).
	ps := streams.Stream(rng.Pitch)
	pt := r.selectPitch(ps, pitcher.Pitches, v.Balls, v.Strikes)
	grade := float64(pt.Grade)
	inZone := ps.Float64() < ZoneProb(c, control, v.Balls, v.Strikes)
	loc := r.locate(ps, inZone, v.BattingSide)
	velo := Velocity(c, eff(v.PitcherID, domain.Velocity), pt.VeloOff, ps.NormFloat64())

	out := engine.PitchOutcome{
		Kind: pt.Kind, Intent: loc.intent(c), InZone: inZone, Velocity: velo,
		Location: events.Location{X: loc.x * halfZoneWidthFt, Z: zoneCenterFt + loc.z*halfZoneHeightFt},
	}

	// Swing stream: 3 draws (swing, HBP, framing).
	ss := streams.Stream(rng.Swing)
	swingRoll := ss.Float64()
	swing := swingRoll < SwingProb(c, inZone, eff(v.BatterID, domain.Eye), movement, grade,
		v.Balls, v.Strikes, batter.Traits.Aggressiveness)
	hbpRoll, frameRoll := ss.Float64(), ss.Float64()

	// Contact stream: 3 draws (contact, foul, quality noise).
	cs := streams.Stream(rng.Contact)
	contactRoll, foulRoll, qualityNoise := cs.Float64(), cs.Float64(), cs.NormFloat64()

	bunting := v.Bunt && r.bunt != nil
	switch {
	case v.Take:
		swing = false // a runner is stealing: he takes it (E2b.5)
	case bunting:
		// Squared around (E2b.6): he bunts at it, unless he pulls back on a
		// ball out of the zone (by Eye).
		out.Bunt = true
		b := r.bunt
		pull := prob.LogisticAdjust(b.PullBack, b.KEye, eff(v.BatterID, domain.Eye)-50)
		swing = inZone || swingRoll >= pull
		if swing {
			r.buntAt(&out, v, eff(v.BatterID, domain.Bunting)-(movement+grade)/2, inZone, contactRoll, pt.Kind, grade, velo)
			return out
		}
	}

	if !swing {
		switch {
		case inZone:
			out.Result = events.ResultCalledStrike
		case loc.inside && hbpRoll < HBPProb(c, control):
			out.Result = events.ResultHBP
		case loc.borderline(c) && frameRoll < FramingProb(c, eff(v.CatcherID, domain.Framing)):
			out.Result = events.ResultCalledStrike
		default:
			out.Result = events.ResultBall
		}
		return out
	}

	split := domain.VsRHP
	if pitcher.Throws == domain.HandL {
		split = domain.VsLHP
	}
	platoon := PlatoonDiff(c, v.BattingSide, pitcher.Throws, eff(v.BatterID, split))
	contact := eff(v.BatterID, domain.Contact)
	switch {
	case contactRoll >= ContactProb(c, inZone, contact, movement, eff(v.PitcherID, domain.Velocity), grade, platoon):
		out.Result = events.ResultSwingingStrike
	case foulRoll < FoulProb(c, v.Strikes, eff(v.BatterID, domain.AvoidK)):
		out.Result = events.ResultFoul
	default:
		out.Result = events.ResultInPlay
		out.Contact = &engine.ContactInfo{
			Quality:   ContactQuality(c, contact, movement, grade, loc.distance(), qualityNoise),
			PitchKind: pt.Kind, Grade: grade, Velocity: velo, Location: out.Location, BatterID: v.BatterID, PitcherID: v.PitcherID,
		}
	}
	return out
}

// selectPitch draws one pitch from the repertoire, weighted by usage and
// the count. It never allocates (repertoires have at most 5 pitches).
func (r *Resolver) selectPitch(ps *rand.Rand, pitches []domain.PitchType, balls, strikes int) domain.PitchType {
	if len(pitches) == 0 {
		ps.Float64() // keep the draw count fixed
		return defaultPitch
	}
	var buf [8]float64
	w := buf[:0]
	for _, pt := range pitches {
		w = append(w, selectionWeight(r.c, pt, balls, strikes))
	}
	i := prob.WeightedIndex(ps, w)
	if i < 0 {
		return pitches[0]
	}
	return pitches[i]
}

// location is where a pitch crosses the plate, in zone units.
type location struct {
	x, z   float64
	inside bool // a ball missing toward the batter
}

// locate places the pitch: anywhere in the zone, or outside it by a
// half-normal distance, inside (toward the batter), outside, high or low.
// It always uses 4 uniform draws and 1 normal draw.
func (r *Resolver) locate(ps *rand.Rand, inZone bool, side domain.Hand) location {
	a, b, u1, u2 := ps.Float64(), ps.Float64(), ps.Float64(), ps.Float64()
	miss := 1 + math.Abs(ps.NormFloat64())*r.c.Location.OutOfZoneSD
	if inZone {
		return location{x: 2*a - 1, z: 2*b - 1}
	}
	// Negative x is the third-base side, where a right-handed batter stands.
	toward := -1.0
	if side == domain.HandL {
		toward = 1
	}
	along := 2*u1 - 1 // position along the missed edge
	switch {
	case a < r.c.Location.InsideShare:
		return location{x: toward * miss, z: along, inside: true}
	case b < 1.0/3:
		return location{x: -toward * miss, z: along}
	case u2 < 0.5:
		return location{x: along, z: miss} // high
	default:
		return location{x: along, z: -miss} // low
	}
}

// edgeDistance is how far outside the zone the pitch is (<= 0 inside it).
func (l location) edgeDistance() float64 { return math.Max(math.Abs(l.x), math.Abs(l.z)) - 1 }

func (l location) borderline(c engine.PitchConstants) bool {
	return l.edgeDistance() > 0 && l.edgeDistance() <= c.Location.BorderlineMargin
}

// distance from the middle of the zone, in zone units.
func (l location) distance() float64 { return math.Hypot(l.x, l.z) }

// intent describes the location for narration: zone, edge or chase.
func (l location) intent(c engine.PitchConstants) string {
	switch d := l.edgeDistance(); {
	case d > c.Location.BorderlineMargin:
		return "chase"
	case d > -c.Location.BorderlineMargin:
		return "edge"
	}
	return "zone"
}

// buntAt resolves a bunt at the pitch (E2b.6), from the contact roll: a
// miss, a foul, a pop-up or a fair bunt. skill is Bunting against the
// pitch's stuff; out of the zone, misses and fouls are likelier.
func (r *Resolver) buntAt(out *engine.PitchOutcome, v engine.PitchView, skill float64, inZone bool, roll float64,
	kind domain.PitchKind, grade, velo float64) {
	b := r.bunt
	wild := 1.0
	if !inZone {
		wild = 1 + b.OutZone
	}
	miss := prob.LogisticAdjust(math.Min(0.9, b.Miss*wild), -b.KExec, skill)
	foul := prob.LogisticAdjust(math.Min(0.9, b.Foul*wild), -b.KExec, skill)
	pop := prob.LogisticAdjust(b.Pop, -b.KExec, skill)
	if total := miss + foul + pop; total > 0.95 {
		miss, foul, pop = 0.95*miss/total, 0.95*foul/total, 0.95*pop/total
	}
	switch {
	case roll < miss:
		out.Result = events.ResultSwingingStrike
	case roll < miss+foul:
		out.Result = events.ResultFoul
	default:
		out.Result = events.ResultInPlay
		out.Contact = &engine.ContactInfo{
			Quality: 0.5, PitchKind: kind, Grade: grade, Velocity: velo, Location: out.Location,
			BatterID: v.BatterID, PitcherID: v.PitcherID, Bunt: true, BuntPop: roll < miss+foul+pop,
		}
	}
}
