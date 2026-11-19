package bip

import (
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/trajectory"
)

// CarryParam is the sim parameter the wind sets (E10.3): extra carry in
// feet on every fly ball, 0 without wind.
const CarryParam = "bip.carry_ft"

// Conditions are a park's and the wind's effect on how far balls carry
// (E2b.2): the park's carry 1 + parkK·(HRFactor − 1), and the wind's feet.
func Conditions(t engine.TrajectoryConstants, park domain.Park, carryFt float64) trajectory.Conditions {
	hr := park.HRFactor
	if hr <= 0 {
		hr = 1
	}
	return trajectory.Conditions{ParkCarry: 1 + float64(t.ParkK*(hr-1)), CarryFt: carryFt}
}

// Flight is a ball in the air checked against the fence (plan §6.4 steps
// 3–5).
type Flight struct {
	trajectory.Flight
	X, Y    float64 // landing point, feet: home plate at (0, 0), +x toward right field
	FenceFt float64 // the wall at its spray angle
	WallFt  float64
	HR      bool // over the fence: past it, and higher than the wall when it gets there
	OffWall bool // reached the fence below the top of the wall: a carom (E2b.3, E2b.4)
}

// Fly flies a batted ball and checks it against the fence.
func Fly(ev, la, spray float64, c trajectory.Conditions, fence domain.FenceProfile) Flight {
	f := Flight{Flight: trajectory.Fly(ev, la, c)}
	f.X, f.Y = trajectory.LandingPoint(f.DistanceFt, spray)
	f.FenceFt, f.WallFt = fence.At(spray)
	if f.DistanceFt >= f.FenceFt {
		if f.DistanceFt > f.FenceFt && f.HeightAt(f.FenceFt) > f.WallFt {
			f.HR = true
		} else {
			f.OffWall = true
		}
	}
	return f
}

// GroundPath is a grounder after its first bounce, for the fielder race
// (E2b.3): its speed along the ground and how fast it slows.
type GroundPath struct {
	SpeedFtS      float64
	DecelFtS2     float64
	FirstBounceFt float64
}

// Ground is a grounder's path: it bounces where its flight comes down,
// then rolls at groundSpeedK × its horizontal speed.
func Ground(ev, la float64, t engine.TrajectoryConstants) GroundPath {
	horizontal := float64(ev*1.4666667) * math.Cos(la*math.Pi/180)
	return GroundPath{
		SpeedFtS:      float64(t.GroundSpeedK * horizontal),
		DecelFtS2:     t.GroundDecelFtS2,
		FirstBounceFt: trajectory.Fly(ev, la, trajectory.Conditions{}).DistanceFt,
	}
}

// RollFt is how far the grounder would go untouched.
func (g GroundPath) RollFt() float64 {
	if g.DecelFtS2 <= 0 {
		return math.Inf(1)
	}
	return g.FirstBounceFt + float64(g.SpeedFtS*g.SpeedFtS)/(2*g.DecelFtS2)
}

// Zone names a ball in play's zone (plan §9.2) from its spray and how far
// it went: one of ZoneNames. hole is the table's roll for a grounder
// through the infield.
func Zone(bb BattedBall, fl Flight, g GroundPath, hole bool, z engine.ZoneClasses) string {
	return zoneOf(bb, fl, g, hole, z).name
}

// zoneOf places a ball in play (E2b.2): grounders by spray (on the grass
// when slow or short); air balls on the infield when they land short of
// infieldAirFt, else in an outfield band, on the warning track near the
// fence, in the upper deck far past it.
func zoneOf(bb BattedBall, fl Flight, g GroundPath, hole bool, z engine.ZoneClasses) zone {
	if bb.HitType == events.GroundBall {
		if bb.ExitVelo < z.InfieldInEV || g.RollFt() < z.InfieldInFt {
			return popupZone(bb.Spray) // a dribbler: the nearest infielder, or the catcher near the lines
		}
		return groundZone(bb.Spray, hole)
	}
	if fl.DistanceFt < z.InfieldAirFt {
		if bb.HitType == events.LineDrive {
			return groundZone(bb.Spray, false) // a liner at an infielder
		}
		return popupZone(bb.Spray)
	}
	o := outfieldZone(bb.Spray, z.Outfield)
	switch {
	case fl.HR && fl.DistanceFt > fl.FenceFt+z.UpperDeckFt:
		o.name = "upper_deck"
	case !fl.HR && fl.DistanceFt >= fl.FenceFt-z.WarningTrackFt:
		o.name = "warning_track"
	}
	return o
}
