// Package models builds the engine's real models from the constants: the
// pitch resolver (E2.3, with bunts, E2b.6), the ball-in-play resolver
// (E2.4, E2b.1–E2b.4) and the running game (E2b.5). Every real game (the
// server, simcli, the store's fixtures, engine tests) builds them here, so
// they can't drift apart.
package models

import (
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/bip"
	"baseball-sim/internal/engine/chaos"
	"baseball-sim/internal/engine/pitch"
)

// New returns the models for c.
func New(c engine.Constants) (engine.PitchResolver, engine.BIPResolver, engine.ChaosResolver) {
	return pitch.NewResolver(c.Pitch).WithBunts(c.Chaos.Bunt), bip.NewTableResolver(c.BIP).WithBunts(c.Chaos.Bunt), chaos.NewResolver(c.Chaos)
}

// Apply sets s's models from its constants.
func Apply(s *engine.Setup) {
	s.Pitch, s.BIP, s.Chaos = New(s.Constants)
}
