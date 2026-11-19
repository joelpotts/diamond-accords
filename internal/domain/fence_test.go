package domain

import (
	"math"
	"strings"
	"testing"
)

// Three sample parks (E2b.2): symmetric, a short porch in right, a deep
// center field with a tall wall.
var (
	symmetric  = DefaultFence
	shortPorch = FenceProfile{Points: []FencePoint{
		{-45, 335, 8}, {-30, 360, 8}, {-15, 385, 8}, {0, 405, 8}, {15, 360, 10}, {30, 320, 12}, {45, 305, 14},
	}}
	deepCenter = FenceProfile{Points: []FencePoint{
		{-45, 330, 10}, {-30, 365, 10}, {-15, 400, 12}, {0, 435, 20}, {15, 400, 12}, {30, 365, 10}, {45, 330, 10},
	}}
)

func TestFenceAt(t *testing.T) {
	cases := []struct {
		name         string
		f            FenceProfile
		spray        float64
		dist, wallFt float64
	}{
		{"symmetric, center", symmetric, 0, 400, 10},
		{"symmetric, mirror", symmetric, 20, 366.6666666666667, 10},
		{"symmetric, left gap", symmetric, -20, 366.6666666666667, 10},
		{"short porch, right line", shortPorch, 45, 305, 14},
		{"short porch, between points", shortPorch, 37.5, 312.5, 13},
		{"short porch, left is deep", shortPorch, -37.5, 347.5, 8},
		{"deep center", deepCenter, 0, 435, 20},
		{"deep center, halfway out", deepCenter, 7.5, 417.5, 16},
		{"beyond the points", deepCenter, 50, 330, 10},
		{"empty is the default", FenceProfile{}, 0, 400, 10},
	}
	for _, c := range cases {
		d, w := c.f.At(c.spray)
		if math.Abs(d-c.dist) > 1e-9 || math.Abs(w-c.wallFt) > 1e-9 {
			t.Errorf("%s: %v ft, %v ft wall; want %v, %v", c.name, d, w, c.dist, c.wallFt)
		}
	}
	for _, f := range []FenceProfile{symmetric, shortPorch, deepCenter, {}} {
		if err := f.Validate(); err != nil {
			t.Errorf("%v: %v", f, err)
		}
	}
}

func TestFenceValidate(t *testing.T) {
	cases := map[string]struct {
		pts  []FencePoint
		want string
	}{
		"angles out of order": {[]FencePoint{{0, 400, 10}, {-45, 330, 10}}, "ascending"},
		"too short":           {[]FencePoint{{0, 280, 10}}, "300-450"},
		"too deep":            {[]FencePoint{{0, 460, 10}}, "300-450"},
		"wall too low":        {[]FencePoint{{0, 400, 2}}, "wall 2 ft"},
		"wall too high":       {[]FencePoint{{0, 400, 41}}, "wall 41 ft"},
		"angle past the line": {[]FencePoint{{-50, 330, 10}}, "-45..45"},
	}
	for name, c := range cases {
		err := FenceProfile{Points: c.pts}.Validate()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}
