package bip

import (
	"math/rand/v2"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
)

// More Power (as the pressure shift adds, E24.1) never lowers exit velocity
// for the same draws.
func TestPowerRaisesExitVelocity(t *testing.T) {
	cfg := constants().BIP.BattedBall
	for seed := range uint64(200) {
		prev := -1.0
		for power := 35.0; power <= 115; power += 5 {
			in := Input{Batter: BatterView{Power: power, Gap: 50, Bats: domain.HandR, Traits: domain.Traits{PullPct: 0.4, GroundBallPct: 0.44}},
				Pitcher: PitcherView{Throws: domain.HandR}, Pitch: PitchInfo{Kind: domain.PitchFourSeam, Grade: 50}, ContactQ: 0.5}
			ev := Generate(in, rand.New(rand.NewPCG(seed, 1)), cfg).ExitVelo
			if ev < prev {
				t.Fatalf("seed %d: EV fell from %v to %v at Power %v", seed, prev, ev, power)
			}
			prev = ev
		}
	}
	_ = engine.ClutchShift
}
