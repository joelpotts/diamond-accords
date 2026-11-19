package engine

import "baseball-sim/internal/engine/state"

// Test-only access for the engine_test package (files ending in _test.go
// are compiled only for tests, so none of this is API).

// TestConstants mirrors config/sim.yaml.
var TestConstants = testConstants

// Edit changes the state directly and makes the next beat a plate
// appearance, so scenario tests can start from any situation.
func (g *Game) Edit(f func(s *state.GameState)) {
	f(&g.s)
	g.next = beatPAStart
}
