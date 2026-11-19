package engine_test

import (
	"fmt"
	"testing"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
)

// Every invariant holds after every event of 10,000 random games: random
// teams, generator modes and parks, with the real models (500 games with
// -short). A violation names the seed, seq and reason; reproduce it with
// enginetest.RandomSetup(seed, ...).
func TestInvariants(t *testing.T) {
	n := 10000
	if testing.Short() {
		n = 500
	}
	c := engine.TestConstants()
	const shards = 20
	for shard := range shards {
		t.Run(fmt.Sprint(shard), func(t *testing.T) {
			t.Parallel()
			for i := shard; i < n; i += shards {
				seed := uint64(100_000 + i)
				if _, err := enginetest.Play(enginetest.RandomSetup(seed, c)); err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
			}
		})
	}
}

// The automatic-runner rule keeps every invariant too.
func TestInvariantsWithExtraInningRunner(t *testing.T) {
	c := engine.TestConstants()
	rules := engine.DefaultRules()
	rules.ExtraInningRunner, rules.MaxInnings = true, 50
	for seed := range uint64(300) {
		if _, err := enginetest.Play(enginetest.RandomSetup(seed, c, enginetest.WithRules(rules))); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
	}
}
