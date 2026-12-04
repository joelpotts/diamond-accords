package engine_test

import (
	"os"
	"strconv"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
)

// shiftProbe wraps the pitch model and records each pitch's PitcherShift
// with the pitcher's effective Composure (E24.2's measurement).
type shiftProbe struct {
	engine.PitchResolver
	sum, n *[2]float64 // [0] every pitch, [1] pitchers at Composure 45..55
}

func (p shiftProbe) ResolvePitch(v engine.PitchView, s engine.Streams) engine.PitchOutcome {
	p.sum[0] += v.PitcherShift
	p.n[0]++
	if c := v.Players.Eff(v.PitcherID, domain.Composure); c >= 45 && c <= 55 {
		p.sum[1] += v.PitcherShift
		p.n[1]++
	}
	return p.PitchResolver.ResolvePitch(v, s)
}

// meanShift plays games and returns the mean PitcherShift over every pitch
// and over pitches by pitchers at Composure 45..55.
func meanShift(t *testing.T, c engine.Constants, mode gen.Mode, games int) (all, average float64) {
	t.Helper()
	var sum, n [2]float64
	for seed := range uint64(games) {
		s := enginetest.RandomSetup(seed+1, c, enginetest.WithMode(mode))
		s.Pitch = shiftProbe{PitchResolver: s.Pitch, sum: &sum, n: &n}
		enginetest.RunGame(t, s)
	}
	return sum[0] / n[0], sum[1] / n[1]
}

// The average pitcher's mean shift is about 0 (E24.2 §5): calmBonus is
// k × the mean load at Composure 50, so the mean shift is within ±0.1 of 0
// both in an all-average league (everyone Composure 50) and for pitchers at
// Composure 45..55 in a normal league. RATTLE_GAMES=20000 reruns it at
// calibration size with the ±0.1 bound (the numbers in
// docs/calibration.md); smaller runs are noisier and check ±0.25.
func TestRattleNeutralOnAverage(t *testing.T) {
	c := engine.TestConstants()
	games := 2000
	if testing.Short() {
		games = 400
	}
	if s := os.Getenv("RATTLE_GAMES"); s != "" {
		var err error
		if games, err = strconv.Atoi(s); err != nil {
			t.Fatal(err)
		}
	}
	r := c.Pitch.Rattle
	all, _ := meanShift(t, c, gen.ModeAllAverage, games)
	t.Logf("all-average league, %d games: mean shift %+.3f, mean load %.3f (calmBonus %.2f, k %.2f)",
		games, all, (r.CalmBonus-all)/r.K, r.CalmBonus, r.K)
	_, avg := meanShift(t, c, gen.ModeNormal, games)
	t.Logf("normal league, %d games: mean shift %+.3f for pitchers at Composure 45..55", games, avg)
	tol := 0.25
	if games >= 20000 {
		tol = 0.1
	}
	for _, m := range []struct {
		name string
		x    float64
	}{{"all-average league", all}, {"normal league, Composure 45..55", avg}} {
		if m.x < -tol || m.x > tol {
			t.Errorf("%s: mean shift %+.3f, want within ±%.2f of 0", m.name, m.x, tol)
		}
	}
}
