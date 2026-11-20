package engine_test

import (
	"testing"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
)

// A home run's RBI is the number of run_scored events that follow it before
// the next plate appearance (or the end of the game) (E7.1e). The Live Board
// ticker relies on this to fold those runs into the home run's own entry.
func TestHomeRunRBIEqualsRunScoredEvents(t *testing.T) {
	n := uint64(300)
	if testing.Short() {
		n = 60
	}
	c := engine.TestConstants()
	homers := 0
	for seed := uint64(1); seed <= n; seed++ {
		evs := enginetest.RunGame(t, enginetest.RandomSetup(seed, c))
		for i, ev := range evs {
			hr, ok := ev.Payload.(events.HomeRun)
			if !ok {
				continue
			}
			homers++
			runs := 0
			for _, next := range evs[i+1:] {
				if next.Type == events.TypePlateAppearanceStart || next.Type == events.TypeGameEnd {
					break
				}
				if next.Type == events.TypeRunScored {
					runs++
				}
			}
			if runs != hr.RBI {
				t.Fatalf("seed %d, seq %d: home run RBI %d, but %d run_scored events follow", seed, ev.Seq, hr.RBI, runs)
			}
		}
	}
	if homers == 0 {
		t.Fatal("no home runs in the sample")
	}
}
