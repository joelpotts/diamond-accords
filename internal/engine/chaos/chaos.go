// Package chaos is the running game around a pitch (E2b.5) and bunt
// attempts (E2b.6): before each pitch it rolls whether a runner steals,
// the pitcher throws over or the batter squares around; after it, whether
// a steal beats the throw and whether a pitch got away.
//
// Nobody decides any of it: there's no manager (README assumption 4).
// Attempts are rolled from the players' own attributes and which bases are
// occupied, never the score, inning, count, outs or batter. A runner may
// steal third with a ten-run lead in the ninth; the game is meant to be
// goofy.
//
// Streams: the attempt rolls use chaos, always four draws per pitch (the
// lead runner's steal, the next runner's, the pickoff, the bunt). The
// steal race and a pickoff's success use running; wild throws and
// pitches getting away use fielding.
package chaos

import (
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/prob"
	"baseball-sim/internal/engine/rng"
)

// Resolver implements engine.ChaosResolver.
type Resolver struct{ c engine.ChaosConstants }

var _ engine.ChaosResolver = (*Resolver)(nil)

// NewResolver returns the resolver for c.
func NewResolver(c engine.ChaosConstants) *Resolver { return &Resolver{c: c} }

func diff(x float64) float64 { return (x - 50) / 50 }

// StealChance is a runner's chance of taking off on a pitch: his Stealing
// and Speed against the catcher's arm and the pitcher's hold. Nothing else.
func StealChance(c engine.StealTerms, stealing, speed, catcherArm, holding float64) float64 {
	return prob.Sigmoid(prob.Logit(c.BaseAttempt) + c.KStealing*diff(stealing) + c.KSpeed*diff(speed) -
		c.KArm*diff(catcherArm) - c.KHold*diff(holding))
}

// PickoffChance is the pitcher's chance of throwing over: a bigger lead
// (the runner's Stealing) and a better move (Holding) both draw throws.
func PickoffChance(c engine.PickoffTerms, runnerStealing, holding float64) float64 {
	return prob.Sigmoid(prob.Logit(c.BaseAttempt) + c.KLead*diff(runnerStealing) + c.KHold*diff(holding))
}

// BuntChance is the batter's chance of squaring around: his Bunting and a
// little Speed. Nothing else.
func BuntChance(c engine.BuntTerms, bunting, speed float64) float64 {
	return prob.Sigmoid(prob.Logit(c.BaseAttempt) + c.KBunting*diff(bunting) + c.KSpeed*diff(speed))
}

// eligible are the runners who can steal, lead runner first: the next
// base is open (home only with allowHome).
func (r *Resolver) eligible(bases [3]domain.PlayerID) []int {
	var out []int
	for b := 3; b >= 1; b-- {
		if bases[b-1] == "" {
			continue
		}
		if b == 3 && !r.c.Steal.AllowHome || b < 3 && bases[b] != "" {
			continue
		}
		out = append(out, b)
	}
	return out
}

// PrePitch rolls the attempts: the lead eligible runner's steal, then the
// next one's; if nobody goes, a throw over to the runner nearest first;
// and, unless a runner is stealing, the batter squaring around. Always
// four chaos draws.
func (r *Resolver) PrePitch(v engine.PitchView, streams engine.Streams) engine.PrePitch {
	cs := streams.Stream(rng.Chaos)
	rolls := [4]float64{cs.Float64(), cs.Float64(), cs.Float64(), cs.Float64()}
	eff := v.Players.Eff
	var pre engine.PrePitch
	for k, b := range r.eligible(v.Bases) {
		if k > 1 {
			break
		}
		id := v.Bases[b-1]
		p := StealChance(r.c.Steal, eff(id, domain.Stealing), eff(id, domain.Speed), eff(v.CatcherID, domain.ArmStrength), eff(v.PitcherID, domain.Holding))
		if rolls[k] < p {
			pre.StealFrom = b
			return pre // he takes the pitch: no bunt
		}
	}
	for b := 1; b <= 3; b++ {
		if id := v.Bases[b-1]; id != "" {
			if rolls[2] < PickoffChance(r.c.Pickoff, eff(id, domain.Stealing), eff(v.PitcherID, domain.Holding)) {
				pre.PickoffBase = b
			}
			break
		}
	}
	pre.Bunt = rolls[3] < BuntChance(r.c.Bunt, eff(v.BatterID, domain.Bunting), eff(v.BatterID, domain.Speed))
	return pre
}

// coverer takes a throw at base: the first baseman, the shortstop at
// second, the third baseman, the catcher at home.
func coverer(base int) domain.Position {
	switch base {
	case 1:
		return domain.Pos1B
	case 2:
		return domain.PosSS
	case 3:
		return domain.Pos3B
	}
	return domain.PosC
}

// defender is whoever plays pos for the fielding team.
func defender(v engine.PitchView, pos domain.Position) domain.PlayerID {
	if id := v.Defense[pos]; id != "" {
		return id
	}
	if pos == domain.PosC {
		return v.CatcherID
	}
	return v.PitcherID
}

// Pickoff resolves a throw over to base: out by the pitcher's Holding
// against the runner's BaseRunning (running stream), a wild throw by
// chance (fielding stream). One draw from each.
func (r *Resolver) Pickoff(v engine.PitchView, base int, streams engine.Streams) engine.PickoffOutcome {
	run, fld := streams.Stream(rng.Running).Float64(), streams.Stream(rng.Fielding).Float64()
	id := v.Bases[base-1]
	c := r.c.Pickoff
	out := engine.PickoffOutcome{ReceiverID: defender(v, coverer(base))}
	switch {
	case run < prob.LogisticAdjust(c.Success, c.KSuccess, v.Players.Eff(v.PitcherID, domain.Holding)-v.Players.Eff(id, domain.BaseRunning)):
		out.Out = true
	case fld < c.Error:
		out.Error = true
	}
	return out
}

// Steal resolves a steal from base from after the pitch: the runner's jump
// and run against the delivery, the pitch's flight, the catcher's pop and
// the tag, with a little luck (one running draw); then a wild throw on a
// runner who's safe (one fielding draw).
func (r *Resolver) Steal(v engine.PitchView, from int, _ engine.PitchOutcome, streams engine.Streams) engine.StealOutcome {
	noise := streams.Stream(rng.Running).Float64()
	wild := streams.Stream(rng.Fielding).Float64()
	c := r.c.Steal
	eff := v.Players.Eff
	id := v.Bases[from-1]
	runner := c.Jump.Base - c.Jump.K*diff(eff(id, domain.Stealing)) + c.HoldK*diff(eff(v.PitcherID, domain.Holding)) +
		c.Run.Base - c.Run.K*diff(eff(id, domain.Speed))
	ball := c.Delivery.Base - c.Delivery.K*diff(eff(v.PitcherID, domain.Holding)) + c.FlightS +
		c.Pop.Base - c.Pop.K*diff(eff(v.CatcherID, domain.ArmStrength)) - c.PopHandsK*diff(eff(v.CatcherID, domain.Hands)) + c.TagS
	if from == 2 {
		ball += c.ThirdS
	}
	runner += c.NoiseS * prob.NormalQuantile(prob.Clamp(noise, 1e-6, 1-1e-6))
	out := engine.StealOutcome{TaggerID: defender(v, coverer(from+1))}
	if ball < runner {
		out.Out = true
		return out
	}
	out.Error = wild < prob.LogisticAdjust(c.ThrowError, c.KAccuracy, eff(v.CatcherID, domain.ArmAccuracy)-50)
	return out
}

// GetAway: a pitch not swung at with runners on gets away by the pitch
// kind, how far out of the zone it was and the catcher's Blocking (one
// fielding draw). In the dirt or well wide it's a wild pitch, else a
// passed ball.
func (r *Resolver) GetAway(v engine.PitchView, pitch engine.PitchOutcome, streams engine.Streams) (away, wild bool) {
	roll := streams.Stream(rng.Fielding).Float64()
	c := r.c.WPPB
	k := c.KindK[pitch.Kind.String()]
	if k == 0 {
		k = 1
	}
	out := outOfZoneFt(pitch.Location)
	p := prob.LogisticAdjust(math.Min(0.5, c.Base*k*(1+c.WildK*out)), c.KBlocking, v.Players.Eff(v.CatcherID, domain.Blocking)-50)
	if roll >= p {
		return false, false
	}
	return true, pitch.Location.Z < c.DirtFt || out > c.WideFt
}

// The strike zone, feet: 17 inches wide, about 1.6 to 3.4 ft high.
const (
	zoneHalfWidthFt = 0.83
	zoneLowFt       = 1.6
	zoneHighFt      = 3.4
)

func outOfZoneFt(l events.Location) float64 {
	dx := math.Max(0, math.Abs(l.X)-zoneHalfWidthFt)
	dz := math.Max(0, math.Max(zoneLowFt-l.Z, l.Z-zoneHighFt))
	return math.Hypot(dx, dz)
}
