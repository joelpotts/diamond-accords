// Package hooks is how abilities, the wind and flavor events plug into a
// game (D6, §8; E8.1). A Hook asks for phases (§8.1) and the engine calls
// it there with a Context: a copy of the state, the players involved, the
// hook's own random stream, and capabilities to ask for changes. Hooks
// never change the game directly.
//
// Order is deterministic: by Priority, then ID, never by map order or the
// order hooks were listed. A hook that panics is disabled for the rest of
// the game; one that returns an error loses that call's requests. Either
// way the game goes on, and the failure becomes a Diagnostic.
//
// This package sits below the engine: it imports the engine's leaf packages
// (state, events) and the engine imports it, never the reverse (ADR 0012).
// It's part of the engine for purity: no I/O, clocks or global randomness.
//
// SetFlag, AddModifier, RemoveModifier, Emit and Interrupt work (E8.1 to
// E8.3). Override returns false until E8.4.
package hooks
