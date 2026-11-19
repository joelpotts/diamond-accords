package trajectory

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/fly.golden")

// The story's spot checks, neutral conditions, within ±5% (E2b.2).
func TestSpotChecks(t *testing.T) {
	cases := []struct {
		ev, la, want float64
		hang         [2]float64
	}{
		{100, 25, 380, [2]float64{0, 99}},
		{95, 30, 350, [2]float64{4.5, 5.0}},
		{110, 27, 440, [2]float64{0, 99}},
		{70, 60, 150, [2]float64{5, 6.5}},
	}
	for _, c := range cases {
		f := Fly(c.ev, c.la, Conditions{})
		if math.Abs(f.DistanceFt-c.want) > 0.05*c.want || f.HangTimeS < c.hang[0] || f.HangTimeS > c.hang[1] {
			t.Errorf("%v mph at %v°: %.0f ft, %.2f s; want %v ft ± 5%%, hang %v", c.ev, c.la, f.DistanceFt, f.HangTimeS, c.want, c.hang)
		}
	}
	if f := Fly(105, 28, Conditions{}); f.DistanceFt < 390 || f.DistanceFt > 420 {
		t.Errorf("105/28: %.0f ft", f.DistanceFt)
	}
}

// Interpolation: exact on the grid, between neighbours off it, and the
// table's edges clamp.
func TestInterpolation(t *testing.T) {
	a, b := Fly(100, 25, Conditions{}), Fly(101, 25, Conditions{})
	mid := Fly(100.5, 25, Conditions{})
	if math.Abs(mid.DistanceFt-(a.DistanceFt+b.DistanceFt)/2) > 1e-9 {
		t.Errorf("halfway: %v between %v and %v", mid.DistanceFt, a.DistanceFt, b.DistanceFt)
	}
	if got := float64(table[100-EVMin][25-LAMin][0]) / 10; a.DistanceFt != got {
		t.Errorf("on the grid: %v, table %v", a.DistanceFt, got)
	}
	if Fly(500, 200, Conditions{}) != Fly(EVMax, LAMax, Conditions{}) || Fly(0, -90, Conditions{}) != Fly(EVMin, LAMin, Conditions{}) {
		t.Error("out-of-range inputs should clamp to the table")
	}
	// Harder and (up to about 30°) higher go farther.
	for ev := 60.0; ev < 120; ev++ {
		if Fly(ev+1, 25, Conditions{}).DistanceFt <= Fly(ev, 25, Conditions{}).DistanceFt {
			t.Fatalf("%v mph didn't carry farther than %v", ev+1, ev)
		}
	}
}

// Conditions stretch the flight: the park multiplies, the wind adds, and
// the height profile stretches with it. Neutral changes nothing.
func TestConditions(t *testing.T) {
	base := Fly(100, 28, Conditions{})
	if Fly(100, 28, Conditions{ParkCarry: 1}) != base {
		t.Error("ParkCarry 1 isn't neutral")
	}
	park := Fly(100, 28, Conditions{ParkCarry: 1.02, CarryFt: 20})
	if math.Abs(park.DistanceFt-(base.DistanceFt*1.02+20)) > 1e-9 || park.HangTimeS != base.HangTimeS {
		t.Errorf("carry: %v", park.DistanceFt)
	}
	s := park.DistanceFt / base.DistanceFt
	if math.Abs(park.HeightAt(350*s)-base.HeightAt(350)) > 1e-9 {
		t.Errorf("the height profile didn't stretch: %v vs %v", park.HeightAt(350*s), base.HeightAt(350))
	}
}

// HeightAt: rises then falls along the flight, 0 once it has landed.
func TestHeightAt(t *testing.T) {
	f := Fly(108, 30, Conditions{})
	if h := f.HeightAt(f.DistanceFt + 1); h != 0 {
		t.Errorf("past the landing point: %v", h)
	}
	if !(f.HeightAt(300) > f.HeightAt(400)) || f.HeightAt(400) <= 0 {
		t.Errorf("heights %v at 300, %v at 400 (lands at %.0f)", f.HeightAt(300), f.HeightAt(400), f.DistanceFt)
	}
	if f.HeightAt(f.DistanceFt-1) > 10 {
		t.Errorf("a foot before landing it's still %v ft up", f.HeightAt(f.DistanceFt-1))
	}
	if h := Fly(70, 60, Conditions{}).HeightAt(300); h != 0 {
		t.Errorf("a pop-up at 300 ft: %v", h)
	}
}

// 10,000 random flights, bit for bit (testdata/fly.golden; go test
// -update rewrites it). Committed from arm64 and checked on amd64 in CI:
// the lookup must give the same bits everywhere.
func TestGolden(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 26))
	var b bytes.Buffer
	for range 10000 {
		ev, la, carry := 30+95*r.Float64(), -30+115*r.Float64(), 40*r.Float64()-20
		f := Fly(ev, la, Conditions{ParkCarry: 0.9 + 0.2*r.Float64(), CarryFt: carry})
		fmt.Fprintf(&b, "%x %x %x %x\n", math.Float64bits(f.DistanceFt), math.Float64bits(f.HangTimeS),
			math.Float64bits(f.ApexFt), math.Float64bits(f.HeightAt(350)))
	}
	const path = "testdata/fly.golden"
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b.Bytes(), want) {
		gs, ws := bufio.NewScanner(&b), bufio.NewScanner(bytes.NewReader(want))
		for i := 1; gs.Scan() && ws.Scan(); i++ {
			if gs.Text() != ws.Text() {
				t.Fatalf("flight %d differs: %s, golden %s (go test -update if the table changed on purpose)", i, gs.Text(), ws.Text())
			}
		}
		t.Fatal("the golden file has a different length")
	}
}
