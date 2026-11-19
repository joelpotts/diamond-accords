package domain

import "math"

// Park is a ballpark.
type Park struct {
	Name       string       `json:"name"`
	Dimensions FenceProfile `json:"dimensions"`
	HRFactor   float64      `json:"hrFactor"`
	HitFactor  float64      `json:"hitFactor"`
	Wind       WindExposure `json:"wind"` // how windy it gets (E10.1); was "climate", a temperature range, before
	Dome       bool         `json:"dome"` // no wind under a dome
}

// FenceProfile is the outfield wall, sorted by spray angle (-45..+45).
type FenceProfile struct {
	Points []FencePoint `json:"points"`
}

// FencePoint is the wall distance and height at one spray angle.
type FencePoint struct {
	SprayDeg     float64 `json:"sprayDeg"` // negative = left field
	DistanceFt   float64 `json:"distanceFt"`
	WallHeightFt float64 `json:"wallHeightFt"`
}

// WindExposure is how windy a park gets (E10.1): each game's wind speed
// is drawn around MeanMph, and Prevailing (if set) is the direction it
// favours. In the Sprawl the wind is the only weather: it's always 72°F and
// it never rains (lore §7.6).
type WindExposure struct {
	MeanMph    float64 `json:"meanMph"`
	SDMph      float64 `json:"sdMph"`
	Prevailing WindDir `json:"prevailing,omitempty"` // "" = none
}

// WindDir is where the wind blows, from the batter's point of view.
type WindDir string

// Wind directions. Calm is under 3 mph.
const (
	WindCalm     WindDir = "calm"
	WindOutToLF  WindDir = "out_to_lf"
	WindOutToCF  WindDir = "out_to_cf"
	WindOutToRF  WindDir = "out_to_rf"
	WindInFromLF WindDir = "in_from_lf"
	WindInFromCF WindDir = "in_from_cf"
	WindInFromRF WindDir = "in_from_rf"
	WindLToR     WindDir = "l_to_r" // across, left field to right
	WindRToL     WindDir = "r_to_l"
)

// WindDirs are the eight directions a wind can blow (not calm), in a fixed
// order: generators index into it.
var WindDirs = []WindDir{WindOutToLF, WindOutToCF, WindOutToRF, WindInFromLF, WindInFromCF, WindInFromRF, WindLToR, WindRToL}

// Valid reports whether d is calm or one of WindDirs.
func (d WindDir) Valid() bool {
	if d == WindCalm {
		return true
	}
	for _, w := range WindDirs {
		if d == w {
			return true
		}
	}
	return false
}

// Out reports a wind blowing out to the outfield; In, blowing in.
func (d WindDir) Out() bool { return d == WindOutToLF || d == WindOutToCF || d == WindOutToRF }

// In reports a wind blowing in from the outfield.
func (d WindDir) In() bool { return d == WindInFromLF || d == WindInFromCF || d == WindInFromRF }

// Cross reports a crosswind.
func (d WindDir) Cross() bool { return d == WindLToR || d == WindRToL }

// Vector is the direction the wind blows, as a unit vector in field
// coordinates (E10.3): +x toward right field (the first-base side), +y
// toward center field. Out to left and right blow along the foul lines
// (±45°), in from them back toward home plate. Calm is (0, 0).
func (d WindDir) Vector() (x, y float64) {
	const r = math.Sqrt2 / 2
	switch d {
	case WindOutToLF:
		return -r, r
	case WindOutToCF:
		return 0, 1
	case WindOutToRF:
		return r, r
	case WindInFromLF:
		return r, -r
	case WindInFromCF:
		return 0, -1
	case WindInFromRF:
		return -r, -r
	case WindLToR:
		return 1, 0
	case WindRToL:
		return -1, 0
	}
	return 0, 0
}

// Toward is how much of the wind blows along a ball hit at sprayDeg
// (negative is left field): 1 straight behind it (a tailwind), −1 straight
// into it, 0 across it or calm. Multiply by the speed for the mph of
// tailwind.
func (d WindDir) Toward(sprayDeg float64) float64 {
	wx, wy := d.Vector()
	r := sprayDeg * math.Pi / 180
	return float64(wx*math.Sin(r)) + float64(wy*math.Cos(r))
}
