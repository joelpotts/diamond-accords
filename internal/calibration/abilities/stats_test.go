package abilities

import (
	"math"
	"testing"
)

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v ± %v", name, got, want, tol)
	}
}

func TestNormalQuantile(t *testing.T) {
	near(t, "q(0.975)", normalQuantile(0.975), 1.959964, 1e-5)
	near(t, "q(0.5)", normalQuantile(0.5), 0, 1e-9)
	near(t, "q(0.995)", normalQuantile(0.995), 2.575829, 1e-5)
	near(t, "symmetry", normalQuantile(0.01), -normalQuantile(0.99), 1e-9)
	near(t, "tail", normalQuantile(0.001), -3.090232, 1e-5)
}

func TestPairedMean(t *testing.T) {
	e := PairedMean([]float64{1, 2, 3}, []float64{0, 0, 0}, 2)
	near(t, "delta", e.Delta, 2, 1e-9)
	near(t, "se", e.SE, 1/math.Sqrt(3), 1e-5)
	near(t, "ci low", e.CILow, 2-2/math.Sqrt(3), 1e-5)
	near(t, "ci high", e.CIHigh, 2+2/math.Sqrt(3), 1e-5)
	if e.Contains(0) {
		t.Error("the CI of 2 ± 1.15 shouldn't include 0")
	}

	// The same games on both sides: exactly nothing.
	same := PairedMean([]float64{1, 0, 1, 1}, []float64{1, 0, 1, 1}, 1.96)
	if same != (Estimate{}) || same.Z() != 0 {
		t.Errorf("identical games: %+v", same)
	}
	if got := PairedMean(nil, nil, 1.96); got != (Estimate{}) {
		t.Errorf("no games: %+v", got)
	}
}

func rec(h, ab int) *Rec { return &Rec{Bat: Line{H: h, AB: ab}} }

func TestRateDelta(t *testing.T) {
	ba := []Term{{Num: func(r *Rec) float64 { return float64(r.Bat.H) }, Den: func(r *Rec) float64 { return float64(r.Bat.AB) }}}
	xs := []*Rec{rec(2, 5), rec(1, 5), rec(3, 5), rec(0, 5)}
	ys := []*Rec{rec(1, 5), rec(1, 5), rec(1, 5), rec(1, 5)}
	e := RateDelta(ba, xs, ys, 1.96)
	near(t, "pooled delta", e.Delta, 6.0/20-4.0/20, 1e-9) // .300 - .200
	if e.SE <= 0 {
		t.Errorf("games differ, so the SE is positive: %+v", e)
	}
	near(t, "CI is symmetric", e.Delta-e.CILow, e.CIHigh-e.Delta, 1e-5)
	// Hand-computed: residuals of x are (h - .3·5)/5 = .1, -.1, .3, -.3 and
	// of y all 0, so the SD of the differences is √(.2/3) and SE = that/2.
	near(t, "se", e.SE, math.Sqrt(0.2/3)/2, 1e-5)

	if e := RateDelta(ba, xs, xs, 1.96); e != (Estimate{}) {
		t.Errorf("the same games on both sides: %+v", e)
	}
	empty := []*Rec{rec(0, 0), rec(0, 0)}
	if e := RateDelta(ba, empty, ys[:2], 1.96); e != (Estimate{}) {
		t.Errorf("no at-bats has no rate: %+v", e)
	}

	// A rate of two ratios (OPS) adds them; Scale multiplies (R/9).
	two := []Term{ba[0], {Num: func(r *Rec) float64 { return float64(r.Bat.TB) }, Den: func(r *Rec) float64 { return float64(r.Bat.AB) }}}
	a, b := &Rec{Bat: Line{H: 1, AB: 4, TB: 2}}, &Rec{Bat: Line{H: 1, AB: 4, TB: 1}}
	near(t, "OPS delta", RateDelta(two, []*Rec{a}, []*Rec{b}, 1.96).Delta, 0.25, 1e-9)
	scaled := []Term{{Num: func(r *Rec) float64 { return float64(r.RA) }, Den: func(r *Rec) float64 { return float64(r.Outs) }, Scale: 27}}
	near(t, "R/9", RateDelta(scaled, []*Rec{{RA: 3, Outs: 27}}, []*Rec{{RA: 1, Outs: 27}}, 1.96).Delta, 2, 1e-9)
}
