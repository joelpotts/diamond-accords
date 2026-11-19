// Package prob is the engine's probability toolkit: logistic adjustments,
// Log5, samplers and weighted choice. Every model (pitch, contact, batted
// ball, chaos) builds on these, so they are written once and tested here.
//
// Samplers take the *rand.Rand to draw from (a named stream from
// internal/engine/rng) and never use a global generator, so results are
// deterministic for a given seed. The package is pure: no I/O.
package prob

import (
	"math"
	"math/rand/v2"
)

// eps keeps Logit finite: probabilities are clamped to [eps, 1-eps].
const eps = 1e-9

// Sigmoid is the logistic function 1 / (1 + e^-x), mapping any real number
// into (0, 1).
func Sigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// Logit is the inverse of Sigmoid: ln(p / (1-p)). p is clamped to
// [1e-9, 1-1e-9] so 0 and 1 give large finite values instead of ±Inf.
func Logit(p float64) float64 {
	p = Clamp(p, eps, 1-eps)
	return math.Log(p / (1 - p))
}

// LogisticAdjust shifts a base probability by a rating difference:
//
//	sigmoid(logit(base) + k * diff / 50)
//
// diff is offense minus defense on the 1-100 scale (e.g. batter Contact −
// pitcher Stuff), so a 50-point gap moves the log-odds by k. With diff = 0
// (two average players) the result is exactly base, which is what lets
// league averages be tuned through base alone (§17). Each caller documents
// the sign it uses. The result is always strictly inside (0, 1).
func LogisticAdjust(base, k, diff float64) float64 {
	if diff == 0 {
		return base // exact, rather than base after a logit/sigmoid round trip
	}
	return Sigmoid(Logit(base) + k*diff/50)
}

// Log5 combines a batter rate b and a pitcher rate p against league rate L
// (Bill James):
//
//	(b·p/L) / (b·p/L + (1−b)(1−p)/(1−L))
//
// All three must be in (0, 1). Log5(b, L, L) == b: an average opponent
// leaves a rate unchanged.
func Log5(b, p, league float64) float64 {
	x := b * p / league
	y := (1 - b) * (1 - p) / (1 - league)
	return x / (x + y)
}

// Bernoulli reports true with probability p. It always draws exactly one
// Float64, whatever p is, so the number of draws never depends on the
// outcome.
func Bernoulli(r *rand.Rand, p float64) bool { return r.Float64() < p }

// Normal draws from N(mu, sd²).
func Normal(r *rand.Rand, mu, sd float64) float64 { return mu + sd*r.NormFloat64() }

// truncAttempts caps TruncNormal's rejection sampling.
const truncAttempts = 32

// TruncNormal draws from N(mu, sd²) restricted to [lo, hi] (lo <= hi) by
// rejection: up to 32 draws, and if none lands inside, the last one is
// clamped. The result is always in [lo, hi]. The number of draws varies with
// the values drawn, which is fine: for a given seed it is still the same
// every time. sd <= 0 returns mu clamped, without drawing.
func TruncNormal(r *rand.Rand, mu, sd, lo, hi float64) float64 {
	if sd <= 0 {
		return Clamp(mu, lo, hi)
	}
	var x float64
	for range truncAttempts {
		x = Normal(r, mu, sd)
		if x >= lo && x <= hi {
			return x
		}
	}
	return Clamp(x, lo, hi)
}

// NormalCDF is the standard normal CDF Φ(x).
func NormalCDF(x float64) float64 { return 0.5 * math.Erfc(-x/math.Sqrt2) }

// NormalQuantile is Φ⁻¹(p), the standard normal quantile: −Inf at 0, +Inf
// at 1.
func NormalQuantile(p float64) float64 { return math.Sqrt2 * math.Erfinv(2*p-1) }

// TruncNormalInv draws from N(mu, sd²) restricted to [lo, hi] (lo <= hi)
// by the inverse CDF: always exactly one Float64 draw, whatever mu and sd
// are, so a model's constants never shift the stream (E2b.1). With
// sd <= 0 it still draws once and returns mu clamped. When the band is so far out in a
// tail that it holds no probability, it returns the bound nearest mu.
func TruncNormalInv(r *rand.Rand, mu, sd, lo, hi float64) float64 {
	u := r.Float64()
	if sd <= 0 {
		return Clamp(mu, lo, hi)
	}
	a, b := NormalCDF((lo-mu)/sd), NormalCDF((hi-mu)/sd)
	if b-a < 1e-12 { // the band is far out in a tail: the bound nearest mu
		return Clamp(mu, lo, hi)
	}
	x := mu + sd*NormalQuantile(a+u*(b-a))
	if math.IsNaN(x) {
		x = mu
	}
	return Clamp(x, lo, hi)
}

// WeightedIndex picks index i with probability weights[i] / sum(weights),
// using exactly one Float64 draw and a linear scan of the running sum.
// Negative weights count as 0, and a zero-weight index is never picked.
// If no weight is positive (or the slice is empty) it returns -1 without
// drawing: that is a caller or config bug, which Constants.Validate and
// callers' tests should rule out.
func WeightedIndex(r *rand.Rand, weights []float64) int {
	var total float64
	last := -1
	for i, w := range weights {
		if w > 0 {
			total += w
			last = i
		}
	}
	if last < 0 {
		return -1
	}
	x := r.Float64() * total
	for i, w := range weights {
		if w <= 0 {
			continue
		}
		if x < w {
			return i
		}
		x -= w
	}
	// Floating-point rounding can leave x a hair above the final weight.
	return last
}

// WeightedChoice picks an item with probability proportional to
// weight(item). Pass items in a stable order (a slice, never a map's
// iteration order). It panics if no item has a positive weight, since that
// is a programming or config error, not a game event.
func WeightedChoice[T any](r *rand.Rand, items []T, weight func(T) float64) T {
	weights := make([]float64, len(items))
	for i, it := range items {
		weights[i] = weight(it)
	}
	i := WeightedIndex(r, weights)
	if i < 0 {
		panic("prob: WeightedChoice with no positive weight")
	}
	return items[i]
}

// Clamp limits x to [lo, hi].
func Clamp(x, lo, hi float64) float64 { return math.Min(math.Max(x, lo), hi) }
