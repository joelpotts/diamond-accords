// Package engine simulates a baseball game. It is pure: no I/O, no clocks,
// no global randomness. The same Setup always produces the same events.
//
// A game is driven one beat at a time with Next: one pitch and its
// consequences, or one game-flow step (game start, inning start or end,
// plate appearance start, game end). The rules live in internal/engine/state;
// what happens on each pitch and ball in play is decided by the resolvers
// (E2.3, E2.4) behind PitchResolver and BIPResolver.
package engine

import "errors"

// Errors.
var (
	// ErrGameOver is returned by Next after game_end.
	ErrGameOver = errors.New("engine: game over")
	// ErrVersionMismatch means Setup.Version doesn't match Setup.Constants.
	ErrVersionMismatch = errors.New("engine: version does not match constants")
	// ErrInningCap means a game passed RuleSet.MaxInnings still tied: a
	// safety stop for broken resolvers, never part of a real game.
	ErrInningCap = errors.New("engine: inning cap reached")
)
