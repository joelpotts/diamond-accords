package bip

import (
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/trajectory"
)

// wallAt is a fence of one distance and wall height all the way round.
func wallAt(distFt, wallFt float64) domain.FenceProfile {
	return domain.FenceProfile{Points: []domain.FencePoint{{SprayDeg: -45, DistanceFt: distFt, WallHeightFt: wallFt},
		{SprayDeg: 45, DistanceFt: distFt, WallHeightFt: wallFt}}}
}

// The home run check: past the fence and over the wall. A ball that
// reaches the fence below the top of the wall plays off it.
func TestHomeRunOrOffTheWall(t *testing.T) {
	neutral := trajectory.Conditions{}
	// About 380 ft, 11 ft up when it reaches 370.
	low := Fly(102, 26, 0, neutral, wallAt(370, 37))
	if low.DistanceFt < 370 || low.HR || !low.OffWall || low.HeightAt(370) >= 37 {
		t.Errorf("a %.0f ft drive %.1f ft up at a 37 ft wall: HR %v, off the wall %v", low.DistanceFt, low.HeightAt(370), low.HR, low.OffWall)
	}
	if over := Fly(102, 26, 0, neutral, wallAt(370, 5)); !over.HR || over.OffWall {
		t.Errorf("the same drive at a 5 ft wall: HR %v, off the wall %v", over.HR, over.OffWall)
	}
	if short := Fly(90, 30, 0, neutral, wallAt(400, 10)); short.HR || short.OffWall {
		t.Errorf("a %.0f ft fly at a 400 ft fence: HR %v, off the wall %v", short.DistanceFt, short.HR, short.OffWall)
	}
	if bomb := Fly(112, 28, 0, neutral, wallAt(400, 10)); !bomb.HR {
		t.Errorf("a %.0f ft blast isn't a home run", bomb.DistanceFt)
	}
	// The landing point: polar, +x toward right field.
	f := Fly(100, 25, 30, neutral, domain.FenceProfile{})
	if !(f.X > 0 && f.Y > 0 && f.X < f.Y) {
		t.Errorf("landing point (%v, %v) for a ball to right-center", f.X, f.Y)
	}
}

// A short porch gives up home runs a deep park doesn't, and the park's
// carry and the wind add distance.
func TestFencesAndConditions(t *testing.T) {
	c := constants().BIP.Trajectory
	porch := domain.FenceProfile{Points: []domain.FencePoint{
		{SprayDeg: -45, DistanceFt: 335, WallHeightFt: 8}, {SprayDeg: 0, DistanceFt: 405, WallHeightFt: 8},
		{SprayDeg: 30, DistanceFt: 320, WallHeightFt: 12}, {SprayDeg: 45, DistanceFt: 305, WallHeightFt: 14},
	}}
	// A 363 ft fly: out over the 315 ft porch in right, in the park at
	// 382 ft in left-center.
	if !Fly(98, 27, 35, trajectory.Conditions{}, porch).HR || Fly(98, 27, -15, trajectory.Conditions{}, porch).HR {
		t.Error("the same fly should leave the short porch in right and stay in left-center")
	}
	neutral := Conditions(c, domain.Park{HRFactor: 1}, 0)
	hitters := Conditions(c, domain.Park{HRFactor: 1.2}, 0)
	windy := Conditions(c, domain.Park{HRFactor: 1}, 20)
	base := Fly(100, 28, 0, neutral, domain.FenceProfile{}).DistanceFt
	if !(Fly(100, 28, 0, hitters, domain.FenceProfile{}).DistanceFt > base) || Fly(100, 28, 0, windy, domain.FenceProfile{}).DistanceFt != base+20 {
		t.Error("the park's carry and the wind should add distance")
	}
	if Conditions(c, domain.Park{}, 0) != neutral {
		t.Error("an unset HRFactor should be neutral")
	}
}

// Every ball in play lands in a zone narration knows, across a grid of
// hit types, speeds, angles, sprays and fences.
func TestZoneGrid(t *testing.T) {
	cfg := constants().BIP
	names := ZoneNames()
	seen := map[string]bool{}
	for _, fence := range []domain.FenceProfile{{}, wallAt(300, 3), wallAt(450, 40)} {
		for ev := 30.0; ev <= 125; ev += 5 {
			for la := -30.0; la <= 85; la += 5 {
				for spray := -45.0; spray <= 45; spray += 3 {
					for _, hole := range []bool{false, true} {
						ht, q := Classify(ev, la, cfg.BattedBall)
						bb := BattedBall{ExitVelo: ev, LaunchAngle: la, Spray: spray, HitType: ht, Quality: q}
						var fl Flight
						var g GroundPath
						if ht == events.GroundBall {
							g = Ground(ev, la, cfg.Trajectory)
						} else {
							fl = Fly(ev, la, spray, trajectory.Conditions{}, fence)
						}
						z := Zone(bb, fl, g, hole, cfg.Zones)
						if !slices.Contains(names, z) {
							t.Fatalf("%v mph %v° spray %v: zone %q isn't in ZoneNames", ev, la, spray, z)
						}
						seen[z] = true
					}
				}
			}
		}
	}
	for _, z := range names {
		if !seen[z] {
			t.Errorf("zone %s never comes up", z)
		}
	}
}

// Depth overrides: the warning track near the fence, the upper deck far
// past it; slow grounders stay on the grass.
func TestZoneDepth(t *testing.T) {
	z := constants().BIP.Zones
	fly := BattedBall{HitType: events.FlyBall, Spray: 0}
	cases := []struct {
		fl   Flight
		want string
	}{
		{Flight{Flight: trajectory.Fly(95, 30, trajectory.Conditions{}), FenceFt: 360}, "warning_track"},
		{Flight{Flight: trajectory.Fly(90, 30, trajectory.Conditions{}), FenceFt: 400}, "center"},
		{Flight{Flight: trajectory.Fly(120, 28, trajectory.Conditions{}), FenceFt: 380, HR: true}, "upper_deck"},
		{Flight{Flight: trajectory.Fly(104, 28, trajectory.Conditions{}), FenceFt: 380, HR: true}, "center"},
		{Flight{Flight: trajectory.Fly(50, 45, trajectory.Conditions{}), FenceFt: 400}, "infield_in"},
	}
	for _, c := range cases {
		if got := Zone(fly, c.fl, GroundPath{}, false, z); got != c.want {
			t.Errorf("a %.0f ft fly at a %v ft fence (HR %v): %s, want %s", c.fl.DistanceFt, c.fl.FenceFt, c.fl.HR, got, c.want)
		}
	}
	slow := BattedBall{HitType: events.GroundBall, ExitVelo: 50, LaunchAngle: -10, Spray: -20}
	if got := Zone(slow, Flight{}, Ground(50, -10, constants().BIP.Trajectory), true, z); got != "infield_in" {
		t.Errorf("a 50 mph roller: %s", got)
	}
	if Ground(100, 0, constants().BIP.Trajectory).RollFt() <= Ground(70, 0, constants().BIP.Trajectory).RollFt() {
		t.Error("harder grounders should roll farther")
	}
}
