package domain

import (
	"errors"
	"fmt"
)

// Fence profile limits (E2b.2): checked by Validate.
const (
	MinFenceFt, MaxFenceFt = 300, 450
	MinWallFt, MaxWallFt   = 3, 40
)

// DefaultFence is the wall of a park with no profile (test fixtures): the
// calibration park's, symmetric, 330 ft down the lines to 400 ft in
// center, 10 ft high.
var DefaultFence = FenceProfile{Points: []FencePoint{
	{-45, 330, 10}, {-30, 350, 10}, {-15, 375, 10}, {0, 400, 10}, {15, 375, 10}, {30, 350, 10}, {45, 330, 10},
}}

// At is the wall's distance and height at a spray angle (degrees,
// negative is left field), interpolated linearly between the points and
// flat beyond the outermost ones. An empty profile is DefaultFence.
func (f FenceProfile) At(spray float64) (distFt, wallFt float64) {
	pts := f.Points
	if len(pts) == 0 {
		pts = DefaultFence.Points
	}
	if spray <= pts[0].SprayDeg {
		return pts[0].DistanceFt, pts[0].WallHeightFt
	}
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		if spray <= b.SprayDeg {
			t := (spray - a.SprayDeg) / (b.SprayDeg - a.SprayDeg)
			return a.DistanceFt + float64((b.DistanceFt-a.DistanceFt)*t), a.WallHeightFt + float64((b.WallHeightFt-a.WallHeightFt)*t)
		}
	}
	last := pts[len(pts)-1]
	return last.DistanceFt, last.WallHeightFt
}

// Validate checks a profile: spray angles ascending inside -45..45,
// distances 300-450 ft and walls 3-40 ft. An empty profile is valid (it
// reads as DefaultFence).
func (f FenceProfile) Validate() error {
	var errs []error
	for i, p := range f.Points {
		switch {
		case p.SprayDeg < -45 || p.SprayDeg > 45 || i > 0 && !(p.SprayDeg > f.Points[i-1].SprayDeg):
			errs = append(errs, fmt.Errorf("fence point %d: spray %v°, want ascending inside -45..45", i+1, p.SprayDeg))
		case p.DistanceFt < MinFenceFt || p.DistanceFt > MaxFenceFt:
			errs = append(errs, fmt.Errorf("fence point %d: %v ft, want %d-%d", i+1, p.DistanceFt, MinFenceFt, MaxFenceFt))
		case p.WallHeightFt < MinWallFt || p.WallHeightFt > MaxWallFt:
			errs = append(errs, fmt.Errorf("fence point %d: wall %v ft, want %d-%d", i+1, p.WallHeightFt, MinWallFt, MaxWallFt))
		}
	}
	return errors.Join(errs...)
}
