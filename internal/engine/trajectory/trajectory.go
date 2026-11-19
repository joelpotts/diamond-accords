// Package trajectory is how far a batted ball flies (E2b.2, plan §6.4
// step 3): distance, hang time, apex and height along the way, looked up
// in a table over exit velocity × launch angle.
//
// The table is generated once from a drag-and-lift projectile model
// (./gen) and committed as Go source; at run time there is only lookup and
// bilinear interpolation. That keeps games identical on every CPU: Go may
// fuse a multiply and an add into one instruction on arm64 but not on
// amd64, so the integrator itself could differ in the last bits. Every
// product here is wrapped in an explicit float64 conversion, which the
// spec says rounds and so prevents fusion.
//
// TableHash is part of the engine version: regenerating the table changes
// games.
//
// It's a leaf package (no engine imports) so the engine's version can hash
// the table and internal/engine/bip can fly balls.
package trajectory

//go:generate go run ./gen

import "math"

// Table ranges: must match ./gen.
const (
	EVMin, EVMax = 30, 125 // mph
	LAMin, LAMax = -30, 85 // degrees
	xMin, xStep  = 200, 25 // height samples: at 200, 225, ..., 475 ft
	xCount       = 12
)

// Conditions change how far a ball carries:
//
//	distance' = distance × ParkCarry + CarryFt
//
// ParkCarry is the park's (1 + parkK·(HRFactor − 1), config), CarryFt the
// wind's (the bip.carry_ft param, E10.3). The zero value is neutral.
type Conditions struct {
	ParkCarry float64 // 0 reads as 1
	CarryFt   float64
}

// Flight is a batted ball in the air.
type Flight struct {
	DistanceFt float64 // where it lands, after the conditions
	HangTimeS  float64
	ApexFt     float64

	ev, la float64 // clamped to the table
	base   float64 // distance before the conditions
	scale  float64 // DistanceFt / base: the conditions stretch the flight
}

// clampTo limits x to [lo, hi].
func clampTo(x, lo, hi float64) float64 { return math.Min(math.Max(x, lo), hi) }

// cell is where (ev, la) falls in the table: the lower corner and the
// fractions toward the next.
func cell(ev, la float64) (i, j int, fe, fl float64) {
	e := ev - EVMin
	l := la - LAMin
	i, j = int(e), int(l)
	if i >= EVMax-EVMin {
		i = EVMax - EVMin - 1
	}
	if j >= LAMax-LAMin {
		j = LAMax - LAMin - 1
	}
	return i, j, e - float64(i), l - float64(j)
}

// lerp2 interpolates column k of the table bilinearly.
func lerp2(i, j int, fe, fl float64, k int) float64 {
	a, b := float64(table[i][j][k]), float64(table[i][j+1][k])
	c, d := float64(table[i+1][j][k]), float64(table[i+1][j+1][k])
	lo := a + float64((b-a)*fl)
	hi := c + float64((d-c)*fl)
	return lo + float64((hi-lo)*fe)
}

// Fly looks up a batted ball's flight: exit velocity in mph, launch angle
// in degrees (both clamped to the table), under conditions c.
func Fly(ev, la float64, c Conditions) Flight {
	ev, la = clampTo(ev, EVMin, EVMax), clampTo(la, LAMin, LAMax)
	i, j, fe, fl := cell(ev, la)
	f := Flight{
		ev: ev, la: la,
		base:      lerp2(i, j, fe, fl, 0) / 10,
		HangTimeS: lerp2(i, j, fe, fl, 1) / 1000,
		ApexFt:    lerp2(i, j, fe, fl, 2) / 10,
	}
	carry := c.ParkCarry
	if carry == 0 {
		carry = 1
	}
	f.DistanceFt = math.Max(0, float64(f.base*carry)+c.CarryFt)
	f.scale = 1
	if f.base > 0 {
		f.scale = f.DistanceFt / f.base
	}
	return f
}

// HeightAt is how high the ball is, in feet, when it's x feet from home
// plate (the conditions stretch the flight evenly). 0 past where it lands,
// or before 200 ft (heights are only kept where fences can be).
func (f Flight) HeightAt(x float64) float64 {
	if x >= f.DistanceFt || f.scale <= 0 {
		return 0
	}
	xo := x / f.scale // in the table's neutral flight
	s := (xo - xMin) / xStep
	if s < 0 {
		return 0
	}
	n := int(s)
	if n >= xCount-1 {
		n = xCount - 2
	}
	fs := s - float64(n)
	i, j, fe, fl := cell(f.ev, f.la)
	lo, hi := lerp2(i, j, fe, fl, 3+n)/10, lerp2(i, j, fe, fl, 4+n)/10
	if hi == 0 && fs > 0 { // it lands between the samples: down to 0 at the landing point
		land := (f.base - (xMin + float64(n)*xStep)) / xStep
		if land <= 0 {
			return 0
		}
		return math.Max(0, lo*(1-fs/land))
	}
	return math.Max(0, lo+float64((hi-lo)*fs))
}

// LandingPoint is where the ball comes down in field coordinates (feet,
// home plate at the origin, +x toward right field, +y toward center), for a
// spray angle in degrees (negative is left field).
func LandingPoint(distanceFt, sprayDeg float64) (x, y float64) {
	r := sprayDeg * math.Pi / 180
	return float64(distanceFt * math.Sin(r)), float64(distanceFt * math.Cos(r))
}
