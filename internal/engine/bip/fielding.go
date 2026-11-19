package bip

import (
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/prob"
)

// The fielder race (E2b.3, plan §6.4 steps 6–7): who gets to the ball,
// when, and whether he catches it or fields it cleanly. With bip.model
// physics it replaces the outcome table for every ball that stays in the
// park. Other runners still move by the E2.4 rules until E2b.4.

// FieldKind is how a ball in play ended up.
type FieldKind uint8

// Field kinds.
const (
	Caught  FieldKind = iota + 1 // in the air: an out
	Dropped                      // a routine catch dropped: an error
	Fielded                      // a grounder stopped by an infielder (out at first, infield hit or error)
	Hit                          // nobody caught it or stopped it in time: a hit (Bases)
	OffWall                      // off the wall: a hit, played off the carom
)

// FieldingResult is the race's result.
type FieldingResult struct {
	Kind    FieldKind
	Fielder int     // index in fieldOrder: who caught, dropped, fielded or retrieved it
	Diver   int     // who dove, -1 for nobody
	At      Point   // where he got it
	Time    float64 // seconds after contact
	Margin  float64 // seconds to spare when he got there; negative: he dove
	Diving  bool    // a dive (made or not)
	Made    bool    // the dive came up with it
	// Grounders: the throw to first beat the batter (an out), how close it
	// was, and the throw's distance.
	BatterOut bool
	Close     bool
	ThrowFt   float64
	// Hits: the bases the batter takes, 1-3.
	Bases int
	// An error on the play, "" for none.
	Error events.ErrorKind
}

// rolls are the race's three fielding-stream draws, always taken: the
// catch (or diving stop), the fielding error and the throwing error.
type fieldRolls struct{ catch, err, throw float64 }

// race is one ball in play's race.
type race struct {
	// batterHead: the batter's head start out of the box (a bunt, E2b.6).
	batterHead float64
	run        engine.RunningConstants
	c          engine.Fielding
	errs       engine.ErrorRates
	v          engine.PlayView
	def        [9]FielderView
	r          fieldRolls
}

func (rc *race) eff(i int, a domain.AttrID) float64 { return rc.v.Players.Eff(rc.def[i].ID, a) }

// catchChance is the chance of catching a ball with margin seconds to
// spare (negative: a dive), by Hands. 0 out of reach.
func (rc *race) catchChance(margin, hands float64) float64 {
	c := rc.c
	var p float64
	switch {
	case margin >= c.ComfortMargin:
		p = c.Catch.Routine
	case margin >= 0:
		p = c.Catch.AtZero + float64((c.Catch.Routine-c.Catch.AtZero)*margin)/c.ComfortMargin
	case margin >= -c.DiveWindow:
		p = c.Catch.Dive + float64((c.Catch.DiveEnd-c.Catch.Dive)*-margin)/c.DiveWindow
	default:
		return 0
	}
	return prob.LogisticAdjust(p, c.Catch.HandsK, hands-50)
}

// approxHeight is how high a ball in the air is x feet out: a parabola
// from 3 ft at the plate, leaving at its launch angle and coming down at
// distance d. Only used to tell whether an infielder can catch it on the
// way (liners); the fence check uses the trajectory table.
func approxHeight(x, d, laDeg float64) float64 {
	if d <= 0 {
		return 0
	}
	f := x / d
	return 3 + float64(x*math.Tan(laDeg*math.Pi/180))*(1-f) - 3*f
}

// air races for a ball in the air that stayed in the park.
func (rc *race) air(bb placed) FieldingResult {
	fl := bb.flight
	land := polar(fl.DistanceFt, bb.Spray)
	hang := fl.HangTimeS
	if fl.OffWall {
		return rc.retrieve(bb, FieldingResult{Kind: OffWall, Diver: -1}, rc.offWallPoint(bb), hang+rc.c.CaromS)
	}

	// Each fielder's margin: at the landing point, or for an infielder at
	// the point the ball passes him low enough to catch.
	dir := polar(1, bb.Spray)
	var margins [9]float64
	var spots [9]Point
	var times [9]float64
	for i := range rc.def {
		f := &rc.def[i]
		margins[i], spots[i], times[i] = hang-f.reach(land), land, hang
		if isOutfield(f.Pos) || bb.HitType == events.PopUp {
			continue
		}
		along := float64(f.At.X*dir.X) + float64(f.At.Y*dir.Y)
		if along <= 0 || along >= fl.DistanceFt || approxHeight(along, fl.DistanceFt, bb.LaunchAngle) > rc.c.ReachFt {
			continue
		}
		p := polar(along, bb.Spray)
		t := hang * along / fl.DistanceFt
		if m := t - f.reach(p); m > margins[i] {
			margins[i], spots[i], times[i] = m, p, t
		}
	}

	// Who takes it: with two or more comfortable, the call-off order;
	// otherwise the most time to spare. Ties go to the earlier position.
	pick, comfy := -1, 0
	for i := range rc.def {
		if margins[i] >= rc.c.ComfortMargin {
			comfy++
		}
	}
	for i := range rc.def {
		switch {
		case margins[i] < -rc.c.DiveWindow:
		case pick < 0:
			pick = i
		case comfy >= 2:
			if margins[i] >= rc.c.ComfortMargin && (margins[pick] < rc.c.ComfortMargin || callOff[rc.def[i].Pos] > callOff[rc.def[pick].Pos]) {
				pick = i
			}
		case margins[i] > margins[pick]:
			pick = i
		}
	}
	if pick < 0 { // nobody near it: it drops
		return rc.retrieve(bb, FieldingResult{Kind: Hit, Diver: -1}, land, hang)
	}

	m := margins[pick]
	res := FieldingResult{Fielder: pick, Diver: -1, At: spots[pick], Time: times[pick], Margin: m}
	if m < 0 {
		res.Diving, res.Diver = true, pick
	}
	if rc.r.catch < rc.catchChance(m, rc.eff(pick, domain.Hands)) {
		res.Kind, res.Made = Caught, res.Diving
		return res
	}
	if m >= rc.c.ComfortMargin { // it hit him in the glove: an error
		res.Kind, res.Error = Dropped, events.ErrorFielding
		return res
	}
	// It fell in: a hit, picked up where it lands (or past him, if he dove).
	return rc.retrieve(bb, res, land, hang)
}

// offWallPoint is where a ball off the wall is played: back off the fence.
func (rc *race) offWallPoint(bb placed) Point {
	return polar(math.Max(bb.flight.FenceFt-15, 0), bb.Spray)
}

// retrieve finishes a hit: the nearest fielder runs the ball down where it
// lands (from).
//   - If he gets there after the ball has landed, it has rolled on toward
//     the wall at rollFtS for as long as he was late.
//   - The batter then takes extra bases by the time budget: his time to
//     each base against the ball's retrieval plus the throw there.
func (rc *race) retrieve(bb placed, res FieldingResult, from Point, ready float64) FieldingResult {
	if res.Kind != OffWall {
		res.Kind = Hit
	}
	best, bestT := -1, math.Inf(1)
	for i := range rc.def {
		if t := rc.def[i].reach(from); t < bestT {
			best, bestT = i, t
		}
	}
	at, t := from, math.Max(bestT, ready)
	if late := bestT - ready; late > 0 && res.Kind != OffWall {
		// It rolled on toward the fence while he got there.
		fence, _ := rc.v.Park.Dimensions.At(bb.Spray)
		d := math.Min(math.Hypot(from.X, from.Y)+float64(late*rc.c.RollFtS), math.Max(fence-5, 0))
		at = polar(d, bb.Spray)
		t = rc.def[best].reach(at)
	}
	res.Fielder, res.At, res.Time = best, at, t+rc.c.PickupS
	res.Bases = rc.bases(best, at, res.Time)
	return res
}

// bases is how far the batter gets on a hit fielded by fielder i at p at
// time t: each base he can reach with extraBaseMarginS to spare before
// the throw there.
func (rc *race) bases(i int, p Point, t float64) int {
	c := rc.c
	h2f := rc.homeToFirst()
	throw := rc.throwSpeed(i)
	transfer := rc.transfer(i)
	n := 1
	for next := 2; next <= 3; next++ {
		runner := h2f + float64(c.BaseS)*float64(next-1)
		ball := t + transfer + p.dist(baseOf[next])/throw
		if runner+c.ExtraBaseMarginS >= ball {
			break
		}
		n = next
	}
	return n
}

// homeToFirst is the batter's time to first, by Speed.
func (rc *race) homeToFirst() float64 {
	h := rc.c.HomeToFirst
	speed := prob.Clamp(rc.v.Players.Eff(rc.v.BatterID, domain.Speed), 1, 100)
	return h[0] - float64((h[0]-h[1])*(speed-1))/99 - rc.batterHead
}

// transfer is fielder i's time to get rid of the ball, by Hands: an
// infielder's set and throw, or an outfielder's crow hop.
func (rc *race) transfer(i int) float64 {
	t := rc.c.Transfer
	if isOutfield(rc.def[i].Pos) {
		t = rc.c.OutfieldTransfer
	}
	return math.Max(0.2, t.Base-float64(t.K*(rc.eff(i, domain.Hands)-50))/50)
}

// throwSpeed is fielder i's throw in ft/s, by ArmStrength.
func (rc *race) throwSpeed(i int) float64 {
	return math.Max(40, rc.c.Throw.Base+float64(rc.c.Throw.K*(rc.eff(i, domain.ArmStrength)-50))/50)
}
