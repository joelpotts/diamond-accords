package bip

import (
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
)

// Point is a spot on the field in feet: home plate at (0, 0), +x toward
// right field, +y toward center field.
type Point struct{ X, Y float64 }

// polar is a point at distance ft along spray degrees.
func polar(distFt, sprayDeg float64) Point {
	r := sprayDeg * math.Pi / 180
	return Point{float64(distFt * math.Sin(r)), float64(distFt * math.Cos(r))}
}

func (p Point) dist(q Point) float64 { return math.Hypot(p.X-q.X, p.Y-q.Y) }

// The bases.
var (
	firstBase  = Point{63.64, 63.64}
	secondBase = Point{0, 127.28}
	thirdBase  = Point{-63.64, 63.64}
	homePlate  = Point{0, 0}
	baseOf     = [5]Point{homePlate, firstBase, secondBase, thirdBase, homePlate}
)

// fieldOrder is the order fielders are considered in: ties go to the
// earlier one (E2b.3 determinism).
var fieldOrder = [9]domain.Position{
	domain.PosP, domain.PosC, domain.Pos1B, domain.Pos2B, domain.Pos3B, domain.PosSS, domain.PosLF, domain.PosCF, domain.PosRF,
}

// callOff ranks who takes a ball two fielders can both catch comfortably:
// center fielder first, then the corners, the middle infield, and so on.
var callOff = map[domain.Position]int{
	domain.PosCF: 9, domain.PosLF: 8, domain.PosRF: 8, domain.PosSS: 7, domain.Pos2B: 6,
	domain.Pos3B: 5, domain.Pos1B: 4, domain.PosP: 3, domain.PosC: 2,
}

func isOutfield(p domain.Position) bool {
	return p == domain.PosLF || p == domain.PosCF || p == domain.PosRF
}

// FielderView is a fielder in the race: where he starts and how fast he
// gets anywhere (effective attributes, so abilities count).
type FielderView struct {
	ID       domain.PlayerID
	Pos      domain.Position
	At       Point
	Reaction float64 // seconds before moving
	Speed    float64 // top speed, ft/s
	Accel    float64 // ft/s² to top speed
}

// reach is how long he takes to get to p: his reaction, then accelerating
// from a standstill to top speed (short runs never get there).
func (f *FielderView) reach(p Point) float64 {
	d := f.At.dist(p)
	if f.Accel <= 0 {
		return f.Reaction + d/f.Speed
	}
	if full := float64(f.Speed*f.Speed) / (2 * f.Accel); d < full {
		return f.Reaction + math.Sqrt(2*d/f.Accel)
	}
	return f.Reaction + d/f.Speed + f.Speed/(2*f.Accel)
}

// defense lines up the fielding team at the default positions, with their
// reaction and running speed from Reaction, Range and Speed. These are
// read for all nine on every ball in play: everyone is in the race.
func defense(c engine.Fielding, v engine.PlayView) [9]FielderView {
	var out [9]FielderView
	for i, pos := range fieldOrder {
		id := v.Defense[pos]
		at := c.Positions[pos.String()]
		st, accel := c.Infield, c.AccelFtS2[0]
		if isOutfield(pos) {
			st, accel = c.Outfield, c.AccelFtS2[1]
		}
		rangeR, speed, react := v.Players.Eff(id, domain.Range), v.Players.Eff(id, domain.Speed), v.Players.Eff(id, domain.Reaction)
		out[i] = FielderView{
			ID: id, Pos: pos, At: polar(at[0], at[1]),
			Reaction: math.Max(0.05, c.Reaction.Base-float64(c.Reaction.K*(react-50))/50),
			Speed:    math.Max(5, st.Base+float64(st.RangeK*(rangeR-50))/50+float64(st.SpeedK*(speed-50))/50),
			Accel:    accel,
		}
	}
	return out
}
