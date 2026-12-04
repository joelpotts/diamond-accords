package teamabilities

import (
	"math/rand/v2"
	"slices"
	"sync"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
)

// AwardInput is what an awarder reads: the closed season's results.
type AwardInput struct {
	Closed   int           // the season just played
	Champion domain.TeamID // E18.2's flags; empty if unknown
	RunnerUp domain.TeamID
	Last     domain.TeamID
	RNG      *rand.Rand // rng.New(seed of season Closed+1).Stream("team_abilities:" + name)
}

// Awarder turns a closed season's results into grants for the next one.
// Pure: it reads only its input.
type Awarder func(AwardInput) []Grant

var awarders = struct {
	sync.RWMutex
	m map[string]Awarder
}{m: map[string]Awarder{}}

// RegisterAwarder adds an awarder, from init. A duplicate name panics.
func RegisterAwarder(name string, fn Awarder) {
	awarders.Lock()
	defer awarders.Unlock()
	if _, dup := awarders.m[name]; dup || name == "" || fn == nil {
		panic("teamabilities: awarder " + name + " registered twice or invalid")
	}
	awarders.m[name] = fn
}

// Award runs every awarder in name order, each with its own stream of the
// next season's seed, and returns their grants sorted. Same inputs, same
// grants.
func Award(in AwardInput, nextSeed uint64) []Grant {
	awarders.RLock()
	names := make([]string, 0, len(awarders.m))
	for n := range awarders.m {
		names = append(names, n)
	}
	fns := make(map[string]Awarder, len(names))
	for _, n := range names {
		fns[n] = awarders.m[n]
	}
	awarders.RUnlock()
	slices.Sort(names)
	var out []Grant
	for _, n := range names {
		in.RNG = rng.New(nextSeed).Stream("team_abilities:" + n)
		out = append(out, fns[n](in)...)
	}
	SortGrants(out)
	return out
}
