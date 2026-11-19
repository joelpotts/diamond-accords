package engine_test

import (
	"testing"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
)

// BenchmarkGameNoHooks plays a whole game with no hooks: the baseline that
// E8.1's dispatch must not slow down by more than 5%.
func BenchmarkGameNoHooks(b *testing.B) {
	c := engine.TestConstants()
	for i := 0; i < b.N; i++ {
		enginetest.RunGame(b, enginetest.RandomSetup(uint64(i%50+1), c))
	}
}
