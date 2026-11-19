package prob

import (
	"math"
	"math/rand/v2"
	"testing"
)

func newRand(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, seed^0xabcdef)) }

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestLogisticAdjust(t *testing.T) {
	for _, base := range []float64{0.01, 0.2, 0.5, 0.9} {
		for _, k := range []float64{0, 0.3, 1, 5, -2} {
			if got := LogisticAdjust(base, k, 0); !near(got, base, 1e-12) {
				t.Errorf("LogisticAdjust(%v, %v, 0) = %v, want base", base, k, got)
			}
		}
		// Strictly increasing in diff for k > 0, always inside (0, 1).
		prev := -1.0
		for diff := -99.0; diff <= 99; diff++ {
			p := LogisticAdjust(base, 5, diff)
			if p <= 0 || p >= 1 {
				t.Fatalf("LogisticAdjust(%v, 5, %v) = %v, outside (0,1)", base, diff, p)
			}
			if p <= prev {
				t.Fatalf("not increasing at base %v diff %v: %v <= %v", base, diff, p, prev)
			}
			prev = p
		}
	}
	// A 50-point gap moves the log-odds by exactly k.
	if got := Logit(LogisticAdjust(0.3, 0.7, 50)) - Logit(0.3); !near(got, 0.7, 1e-9) {
		t.Errorf("50-point gap shifted log-odds by %v, want k=0.7", got)
	}
}

func TestLogitClamps(t *testing.T) {
	for _, p := range []float64{0, 1, -3, 2} {
		if v := Logit(p); math.IsInf(v, 0) || math.IsNaN(v) {
			t.Errorf("Logit(%v) = %v, want finite", p, v)
		}
	}
	if !near(Sigmoid(Logit(0.37)), 0.37, 1e-12) {
		t.Error("Sigmoid(Logit(p)) != p")
	}
}

func TestLog5(t *testing.T) {
	const L = 0.26
	if got := Log5(L, L, L); !near(got, L, 1e-12) {
		t.Errorf("Log5(L, L, L) = %v", got)
	}
	if got := Log5(0.31, L, L); !near(got, 0.31, 1e-12) {
		t.Errorf("Log5(b, L, L) = %v, want b", got)
	}
	// .300 hitter vs .250 pitcher in a .260 league. Worked by hand:
	// x = .3·.25/.26 = .288462, y = .7·.75/.74 = .709459, x/(x+y) = .289063.
	if got := Log5(0.300, 0.250, 0.260); !near(got, 0.289063, 1e-6) {
		t.Errorf("Log5(.300, .250, .260) = %.6f, want .289063", got)
	}
}

func TestBernoulliDrawsOnce(t *testing.T) {
	for _, p := range []float64{0, 0.5, 1} {
		a, b := newRand(1), newRand(1)
		Bernoulli(a, p)
		b.Float64()
		if a.Uint64() != b.Uint64() {
			t.Errorf("Bernoulli(p=%v) did not consume exactly one draw", p)
		}
	}
	r := newRand(2)
	hits := 0
	for range 100_000 {
		if Bernoulli(r, 0.3) {
			hits++
		}
	}
	if f := float64(hits) / 100_000; !near(f, 0.3, 0.005) {
		t.Errorf("Bernoulli(0.3) frequency %v", f)
	}
}

func TestTruncNormal(t *testing.T) {
	r := newRand(3)
	const n = 1_000_000
	// Bounds hold, even when the window is far in the tail (forcing the clamp).
	for range n / 10 {
		if x := TruncNormal(r, 0, 1, 3.5, 3.6); x < 3.5 || x > 3.6 {
			t.Fatalf("tail draw %v outside [3.5, 3.6]", x)
		}
	}
	var sum, sumSq float64
	for range n {
		x := TruncNormal(r, 0, 1, -10, 10)
		if x < -10 || x > 10 {
			t.Fatalf("draw %v outside [-10, 10]", x)
		}
		sum += x
		sumSq += x * x
	}
	mean := sum / n
	sd := math.Sqrt(sumSq/n - mean*mean)
	if !near(mean, 0, 0.01) || !near(sd, 1, 0.01) {
		t.Errorf("mean %v sd %v, want 0 and 1 within 0.01", mean, sd)
	}
	if got := TruncNormal(r, 5, 0, 0, 3); got != 3 {
		t.Errorf("sd 0 should return mu clamped, got %v", got)
	}
}

func TestWeightedIndex(t *testing.T) {
	r := newRand(4)
	weights := []float64{1, 0, 3, -2, 6}
	const n = 1_000_000
	counts := make([]int, len(weights))
	for range n {
		counts[WeightedIndex(r, weights)]++
	}
	want := []float64{0.1, 0, 0.3, 0, 0.6}
	for i, c := range counts {
		if f := float64(c) / n; !near(f, want[i], 0.005) {
			t.Errorf("index %d frequency %.4f, want %.2f ± 0.005", i, f, want[i])
		}
	}
	if counts[1] != 0 || counts[3] != 0 {
		t.Errorf("zero/negative weights were chosen: %v", counts)
	}
	for _, ws := range [][]float64{nil, {}, {0, 0}, {-1, 0}} {
		if got := WeightedIndex(r, ws); got != -1 {
			t.Errorf("WeightedIndex(%v) = %d, want -1", ws, got)
		}
	}
}

func TestWeightedChoice(t *testing.T) {
	type pitch struct {
		name  string
		usage float64
	}
	items := []pitch{{"fastball", 0}, {"slider", 2}}
	r := newRand(5)
	for range 1000 {
		if got := WeightedChoice(r, items, func(p pitch) float64 { return p.usage }); got.name != "slider" {
			t.Fatalf("picked %s with zero weight", got.name)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("all-zero weights should panic")
		}
	}()
	WeightedChoice(r, []pitch{{"a", 0}}, func(p pitch) float64 { return p.usage })
}

// Every sampler gives the same sequence for the same seed.
func TestSamplersAreDeterministic(t *testing.T) {
	run := func() []float64 {
		r := newRand(99)
		var out []float64
		for range 200 {
			b := 0.0
			if Bernoulli(r, 0.4) {
				b = 1
			}
			out = append(out, b, Normal(r, 90, 5), TruncNormal(r, 12, 15, -10, 50),
				float64(WeightedIndex(r, []float64{1, 2, 3})))
		}
		return out
	}
	a, b := run(), run()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("draw %d differs: %v vs %v", i, a[i], b[i])
		}
	}
}

// TruncNormalInv: one draw per call whatever the parameters, always in
// the band, and the right mean and spread.
func TestTruncNormalInv(t *testing.T) {
	a, b := rand.New(rand.NewPCG(3, 4)), rand.New(rand.NewPCG(3, 4))
	for range 1000 {
		TruncNormalInv(a, 0, 1, -1, 1)
		TruncNormalInv(a, 50, 0, 0, 10)  // sd 0 still draws
		TruncNormalInv(a, 1000, 3, 0, 1) // far outside the band
		b.Float64()
		b.Float64()
		b.Float64()
	}
	if a.Float64() != b.Float64() {
		t.Fatal("TruncNormalInv doesn't draw exactly once per call")
	}
	r := rand.New(rand.NewPCG(1, 2))
	var sum, sq float64
	const n = 200000
	for range n {
		x := TruncNormalInv(r, 88, 9, 35, 120)
		if x < 35 || x > 120 {
			t.Fatalf("%v outside [35, 120]", x)
		}
		sum += x
		sq += x * x
	}
	mean := sum / n
	sd := math.Sqrt(sq/n - mean*mean)
	if math.Abs(mean-88) > 0.1 || math.Abs(sd-9) > 0.1 {
		t.Errorf("mean %.3f sd %.3f, want about 88 and 9", mean, sd)
	}
	if x := TruncNormalInv(rand.New(rand.NewPCG(1, 1)), 1000, 3, 0, 1); x != 1 {
		t.Errorf("far tail: %v, want clamped to 1", x)
	}
	for _, p := range []float64{0.01, 0.3, 0.5, 0.9} {
		if got := NormalCDF(NormalQuantile(p)); math.Abs(got-p) > 1e-12 {
			t.Errorf("Φ(Φ⁻¹(%v)) = %v", p, got)
		}
	}
}
