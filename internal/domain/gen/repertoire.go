package gen

import (
	"math"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
)

const (
	gradeSD      = 12.0
	veloOffNoise = 1.5
)

// secondaryKinds are the non-fastball pitches, all equally likely.
var secondaryKinds = []domain.PitchKind{
	domain.PitchCutter, domain.PitchSlider, domain.PitchCurve,
	domain.PitchChangeup, domain.PitchSplitter, domain.PitchKnuckle,
}

// baseVeloOff is the typical mph below the fastball per pitch kind. This is
// physics, not tuning: it describes the pitch, not how good the pitcher is.
var baseVeloOff = map[domain.PitchKind]float64{
	domain.PitchCutter:   -3,
	domain.PitchSlider:   -7,
	domain.PitchSplitter: -7,
	domain.PitchChangeup: -8,
	domain.PitchCurve:    -12,
	domain.PitchKnuckle:  -18,
}

// IsFastball reports whether k is a fastball kind.
func IsFastball(k domain.PitchKind) bool {
	return k == domain.PitchFourSeam || k == domain.PitchSinker
}

// repertoire builds a random repertoire of 2-5 pitches: one fastball (the
// velocity reference, VeloOff 0) plus random distinct secondaries. Usage
// and grades are random; the fastball is not favoured.
func repertoire(r *rand.Rand, mode Mode) []domain.PitchType {
	n := 2 + r.IntN(4)

	kinds := []domain.PitchKind{domain.PitchFourSeam}
	if r.IntN(2) == 0 {
		kinds[0] = domain.PitchSinker
	}
	pool := slices.Clone(secondaryKinds) // shuffled: never mutate the package var
	r.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	kinds = append(kinds, pool[:n-1]...)

	raw := make([]float64, n)
	var total float64
	for i := range raw {
		raw[i] = 0.1 + 0.9*r.Float64()
		total += raw[i]
	}

	pitches := make([]domain.PitchType, n)
	for i, k := range kinds {
		z, noise := r.NormFloat64(), (r.Float64()*2-1)*veloOffNoise
		grade := 50
		if mode != ModeAllAverage {
			grade = clamp(int(math.Round(50+z*gradeSD)), 1, 100)
		}
		veloOff := 0.0
		if i > 0 {
			veloOff = math.Round((baseVeloOff[k]+noise)*10) / 10
		}
		pitches[i] = domain.PitchType{Kind: k, Grade: grade, Usage: raw[i] / total, VeloOff: veloOff}
	}
	return pitches
}
