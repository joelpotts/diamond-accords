// Package rng provides the engine's seeded random streams.
//
// A game has one root seed. Every subsystem draws from its own named
// stream, whose seed is derived from (root, name). Streams are independent:
// drawing more or fewer numbers from one never shifts another, so adding a
// hook or changing how often the pitch model rolls only changes that
// subsystem's own numbers. The same root always reproduces the same game.
//
// Determinism contract: the derivation below, the stream names and the
// math/rand/v2 PCG source are frozen. Changing any of them changes every
// game and needs a deliberate golden-file update (E2.9).
//
// Concurrency: an *RNG belongs to one game, and a game runs on one
// goroutine (§10.5). It is not safe for concurrent use and deliberately has
// no mutex.
package rng

import "math/rand/v2"

// Well-known stream names. They are part of the determinism contract.
const (
	Pitch      = "pitch"
	Swing      = "swing"
	Contact    = "contact"
	BattedBall = "battedball"
	Fielding   = "fielding"
	Running    = "running"
	Chaos      = "chaos" // random attempts: steals, pickoff throws, bunts
	Narration  = "narration"
	Form       = "form" // daily form offsets, drawn once at game start (E24.3)
)

// HookStream is the stream name for a hook, e.g. "hook:clutch_gene".
func HookStream(hookID string) string { return "hook:" + hookID }

// RNG hands out one memoized stream per name for a game's lifetime.
type RNG struct {
	root    uint64
	streams map[string]*rand.Rand
}

// New returns the streams for a game seeded with root.
func New(root uint64) *RNG {
	return &RNG{root: root, streams: map[string]*rand.Rand{}}
}

// Root returns the seed the streams derive from.
func (r *RNG) Root() uint64 { return r.root }

// Stream returns the generator for name, creating it on first use. Later
// calls return the same generator, so draws continue its sequence instead
// of restarting it.
func (r *RNG) Stream(name string) *rand.Rand {
	if s, ok := r.streams[name]; ok {
		return s
	}
	s := rand.New(rand.NewPCG(DeriveSeed(r.root, name)))
	r.streams[name] = s
	return s
}

// DeriveSeed returns the two PCG seed words for stream name under root:
//
//	h     = FNV1a64(name)
//	seed1 = SplitMix64(root ^ h)
//	seed2 = SplitMix64(seed1 ^ 0x9E3779B97F4A7C15)
//
// Frozen: see the package comment.
func DeriveSeed(root uint64, name string) (seed1, seed2 uint64) {
	seed1 = SplitMix64(root ^ FNV1a64(name))
	seed2 = SplitMix64(seed1 ^ 0x9E3779B97F4A7C15)
	return seed1, seed2
}

// Hash64 derives a seed from a parent seed and labels, e.g. a game's seed
// from its season's: Hash64(seasonSeed, gameID). Labels are mixed in one at
// a time, so ("ab") and ("a", "b") give different seeds:
//
//	h = SplitMix64(root)
//	for each part: h = SplitMix64(h ^ FNV1a64(part))
//
// Frozen: see the package comment.
func Hash64(root uint64, parts ...string) uint64 {
	h := SplitMix64(root)
	for _, p := range parts {
		h = SplitMix64(h ^ FNV1a64(p))
	}
	return h
}

// SplitMix64 is the splitmix64 finalizer: it turns similar inputs (1, 2,
// 3, ...) into well-spread, unrelated-looking outputs.
func SplitMix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

// FNV1a64 is the 64-bit FNV-1a hash of s. It matches hash/fnv's New64a but
// doesn't allocate.
func FNV1a64(s string) uint64 {
	const (
		offset = 14695981039346656037
		prime  = 1099511628211
	)
	h := uint64(offset)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime
	}
	return h
}
