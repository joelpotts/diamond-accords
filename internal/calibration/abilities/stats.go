package abilities

import "math"

// Estimate is a difference with its uncertainty: Delta, its standard error
// and a CI at the report's confidence.
type Estimate struct {
	Delta  float64 `json:"delta"`
	SE     float64 `json:"se"`
	CILow  float64 `json:"ciLow"`
	CIHigh float64 `json:"ciHigh"`
}

func newEstimate(delta, se, z float64) Estimate {
	return Estimate{Delta: round6(delta), SE: round6(se), CILow: round6(delta - z*se), CIHigh: round6(delta + z*se)}
}

// Z is Delta in standard errors (0 when the SE is 0: nothing varied, as
// when an ability changes nothing).
func (e Estimate) Z() float64 {
	if e.SE == 0 {
		return 0
	}
	return e.Delta / e.SE
}

// Contains reports whether the CI includes v.
func (e Estimate) Contains(v float64) bool { return e.CILow <= v && v <= e.CIHigh }

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// normalQuantile is the standard normal quantile (Acklam's rational
// approximation, accurate to about 1e-9).
func normalQuantile(p float64) float64 {
	a := [...]float64{-3.969683028665376e+01, 2.209460984245205e+02, -2.759285104469687e+02, 1.383577518672690e+02, -3.066479806614716e+01, 2.506628277459239e+00}
	b := [...]float64{-5.447609879822406e+01, 1.615858368580409e+02, -1.556989798598866e+02, 6.680131188771972e+01, -1.328068155288572e+01}
	c := [...]float64{-7.784894002430293e-03, -3.223964580411365e-01, -2.400758277161838e+00, -2.549732539343734e+00, 4.374664141464968e+00, 2.938163982698783e+00}
	d := [...]float64{7.784695709041462e-03, 3.224671290700398e-01, 2.445134137142996e+00, 3.754408661907416e+00}
	const lo = 0.02425
	switch {
	case p <= 0:
		return math.Inf(-1)
	case p >= 1:
		return math.Inf(1)
	case p < lo:
		q := math.Sqrt(-2 * math.Log(p))
		return (((((c[0]*q+c[1])*q+c[2])*q+c[3])*q+c[4])*q + c[5]) / ((((d[0]*q+d[1])*q+d[2])*q+d[3])*q + 1)
	case p > 1-lo:
		q := math.Sqrt(-2 * math.Log(1-p))
		return -(((((c[0]*q+c[1])*q+c[2])*q+c[3])*q+c[4])*q + c[5]) / ((((d[0]*q+d[1])*q+d[2])*q+d[3])*q + 1)
	}
	q := p - 0.5
	r := q * q
	return (((((a[0]*r+a[1])*r+a[2])*r+a[3])*r+a[4])*r + a[5]) * q / (((((b[0]*r+b[1])*r+b[2])*r+b[3])*r+b[4])*r + 1)
}

// sampleSD is the sample standard deviation of xs (0 for fewer than two).
func sampleSD(xs []float64) float64 {
	n := float64(len(xs))
	if n < 2 {
		return 0
	}
	var sum float64
	for _, x := range xs {
		sum += x
	}
	mean := sum / n
	var ss float64
	for _, x := range xs {
		ss += (x - mean) * (x - mean)
	}
	return math.Sqrt(ss / (n - 1))
}

// PairedMean is mean(x - y) over paired games, with its CI. The pairing is
// the point: games on the same seed differ only by the ability, so the
// differences vary far less than either side.
func PairedMean(x, y []float64, z float64) Estimate {
	n := min(len(x), len(y))
	if n == 0 {
		return Estimate{}
	}
	d := make([]float64, n)
	var sum float64
	for i := range n {
		d[i] = x[i] - y[i]
		sum += d[i]
	}
	return newEstimate(sum/float64(n), sampleSD(d)/math.Sqrt(float64(n)), z)
}

// Term is one pooled ratio of a rate: Scale × Σ Num / Σ Den over games. A
// rate is the sum of its terms (OPS is two).
type Term struct {
	Num, Den func(*Rec) float64
	Scale    float64
}

func (t Term) scale() float64 {
	if t.Scale == 0 {
		return 1
	}
	return t.Scale
}

// RateDelta is the rate on xs minus the rate on ys, where xs[i] and ys[i]
// are the same game's records. Rates are pooled (total hits over total
// at-bats), and the CI uses the delta method on per-game residuals: for a
// ratio R = ΣN/ΣD each game's contribution is (N - R·D) / mean(D), and the
// standard error of the paired difference is the SD of those differences
// over √games. A rate with no denominator on either side has no estimate
// (the zero Estimate).
func RateDelta(terms []Term, xs, ys []*Rec, z float64) Estimate {
	n := min(len(xs), len(ys))
	if n == 0 {
		return Estimate{}
	}
	w := make([]float64, n)
	var delta float64
	for _, t := range terms {
		rx, zx, okx := residuals(t, xs[:n])
		ry, zy, oky := residuals(t, ys[:n])
		if !okx || !oky {
			return Estimate{}
		}
		delta += t.scale() * (rx - ry)
		for i := range n {
			w[i] += t.scale() * (zx[i] - zy[i])
		}
	}
	return newEstimate(delta, sampleSD(w)/math.Sqrt(float64(n)), z)
}

// residuals returns a term's pooled ratio over rs and each game's
// linearised contribution to it.
func residuals(t Term, rs []*Rec) (ratio float64, z []float64, ok bool) {
	var num, den float64
	for _, r := range rs {
		num += t.Num(r)
		den += t.Den(r)
	}
	if den == 0 {
		return 0, nil, false
	}
	ratio = num / den
	meanDen := den / float64(len(rs))
	z = make([]float64, len(rs))
	for i, r := range rs {
		z[i] = (t.Num(r) - ratio*t.Den(r)) / meanDen
	}
	return ratio, z, true
}
