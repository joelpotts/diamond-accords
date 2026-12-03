package gen

import (
	"fmt"
	"math"
	"math/rand/v2"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
)

// Mode selects how attributes are drawn.
type Mode uint8

const (
	ModeNormal     Mode = iota // every attribute ~ N(50, 12)
	ModeAllAverage             // every attribute at its default (50, platoon 0), grades 50: calibration baseline
	ModeSpread                 // like Normal with 1.5x the SD: wider extremes
)

var modeNames = []string{"normal", "all-average", "spread"}

// String returns the mode's name, e.g. "all-average".
func (m Mode) String() string {
	if int(m) < len(modeNames) {
		return modeNames[m]
	}
	return fmt.Sprintf("Mode(%d)", m)
}

// Options steers one generated player. The zero value is a position player
// with a random primary position.
type Options struct {
	// Position is the player's position. PosP makes a pitcher; PosUnknown
	// gives a fielder at a random position (C through RF).
	Position  domain.Position
	Mode      Mode
	Overrides map[string]int // force attributes by key after sampling, e.g. {"Contact": 90}
}

// Sampling constants. The same distributions apply to every player: no
// role or position changes how good anyone is at anything.
const (
	attrSD       = 12.0
	spreadFactor = 1.5
	platoonSD    = 5.0
	profMean     = 50.0
	profSD       = 15.0
	traitSD      = 0.05
)

// Base batting tendencies; each player varies randomly around them.
var baseTraits = domain.Traits{PullPct: 0.40, GroundBallPct: 0.44, Aggressiveness: 0.50}

// fieldPositions are the eight non-pitcher positions (the lineup adds P).
var fieldPositions = []domain.Position{domain.PosC, domain.Pos1B, domain.Pos2B, domain.Pos3B, domain.PosSS, domain.PosLF, domain.PosCF, domain.PosRF}

// PlayerGenerator produces players deterministically from a seed: the n-th
// player is always the same for the same seed and config.
type PlayerGenerator struct {
	seed uint64
	cfg  Config
	next uint64
}

// NewPlayerGenerator validates cfg and returns a generator.
func NewPlayerGenerator(seed uint64, cfg Config) (*PlayerGenerator, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("gen: invalid config: %w", err)
	}
	return &PlayerGenerator{seed: seed, cfg: cfg}, nil
}

// Player generates the next player. It panics on an unknown override key
// (a programming error).
func (g *PlayerGenerator) Player(opts Options) domain.Player {
	g.next++
	n := g.next
	p := domain.Player{ID: domain.PlayerID(fmt.Sprintf("p_%d", n))}
	pitcher := opts.Position == domain.PosP

	g.hands(g.stream(n, "hands"), &p)
	attributes(g.stream(n, "attrs"), &p, opts)
	positions(g.stream(n, "positions"), &p, opts)
	if pitcher {
		p.Pitches = repertoire(g.stream(n, "pitches"), opts.Mode)
	}
	p.Traits = traits(g.stream(n, "traits"), opts.Mode)
	g.names(g.stream(n, "names"), &p)
	g.abilities(g.stream(n, "abilities"), &p, opts)
	return p
}

// abilities gives the player none, one or two different abilities at
// random from the pool for their kind (E9.3). Its own stream, so adding
// abilities never changes anything else about a player.
func (g *PlayerGenerator) abilities(r *rand.Rand, p *domain.Player, opts Options) {
	if opts.Mode == ModeAllAverage {
		return
	}
	a := g.cfg.Abilities
	pool := a.Pool.Position
	if opts.Position == domain.PosP {
		pool = a.Pool.Pitcher
	}
	if len(pool) == 0 {
		return
	}
	n := 0
	switch x := r.Float64(); {
	case x < a.Two:
		n = 2
	case x < a.Two+a.One:
		n = 1
	}
	for _, i := range r.Perm(len(pool))[:min(n, len(pool))] {
		p.Abilities = append(p.Abilities, domain.AbilityRef{ID: pool[i]})
	}
}

// stream returns an independent RNG for one section of item n. Separate
// streams mean a change to one section (say, adding an attribute) doesn't
// reshuffle the others (names, positions...). The building blocks are
// shared with the engine (internal/engine/rng), so all seed math lives in
// one place; the formula itself is the generator's own and is frozen by
// the golden files.
func (g *PlayerGenerator) stream(n uint64, section string) *rand.Rand {
	return rand.New(rand.NewPCG(rng.SplitMix64(g.seed^rng.SplitMix64(n)), rng.FNV1a64(section)))
}

func (g *PlayerGenerator) hands(r *rand.Rand, p *domain.Player) {
	b := r.Float64()
	switch {
	case b < g.cfg.Bats.R:
		p.Bats = domain.HandR
	case b < g.cfg.Bats.R+g.cfg.Bats.L:
		p.Bats = domain.HandL
	default:
		p.Bats = domain.HandS
	}
	p.Throws = domain.HandR
	if r.Float64() < g.cfg.ThrowsL {
		p.Throws = domain.HandL
	}
}

func attributes(r *rand.Rand, p *domain.Player, opts Options) {
	sd := attrSD
	if opts.Mode == ModeSpread {
		sd *= spreadFactor
	}
	for _, d := range domain.AllAttrs() { // registry order: never a map while drawing
		z := r.NormFloat64() // always drawn, so every mode consumes the stream identically
		var v float64
		switch {
		case opts.Mode == ModeAllAverage:
			v = float64(d.Default)
		case d.ID == domain.VsLHP || d.ID == domain.VsRHP:
			v = z * platoonSD
		default:
			v = 50 + z*sd
		}
		p.Attrs.Set(d.ID, int(math.Round(v))) // Set clamps to the registry range
	}
	for key, v := range opts.Overrides { // no random draws here, so map order is harmless
		d, ok := domain.AttrByKey(key)
		if !ok {
			panic(fmt.Sprintf("gen: unknown override attribute %q", key))
		}
		p.Attrs.Set(d.ID, v)
	}
}

// positions gives each player exactly one position (given or random) with a
// random proficiency. Positions are fixed within a season; only offseason
// items (E19.4) change them between seasons.
func positions(r *rand.Rand, p *domain.Player, opts Options) {
	pos := opts.Position
	if pos == domain.PosUnknown {
		pos = fieldPositions[r.IntN(len(fieldPositions))]
	}
	p.Positions = []domain.PositionRating{{Position: pos, Proficiency: proficiency(r, opts.Mode)}}
}

func proficiency(r *rand.Rand, mode Mode) int {
	z := r.NormFloat64()
	if mode == ModeAllAverage {
		return int(profMean)
	}
	return clamp(int(math.Round(profMean+z*profSD)), 1, 100)
}

func traits(r *rand.Rand, mode Mode) domain.Traits {
	noise := [3]float64{r.NormFloat64(), r.NormFloat64(), r.NormFloat64()}
	if mode == ModeAllAverage {
		return baseTraits
	}
	return domain.Traits{
		PullPct:        trait(baseTraits.PullPct + noise[0]*traitSD),
		GroundBallPct:  trait(baseTraits.GroundBallPct + noise[1]*traitSD),
		Aggressiveness: trait(baseTraits.Aggressiveness + noise[2]*traitSD),
	}
}

// trait clamps to 0.05..0.95 and rounds to 3 decimals for readable JSON.
func trait(x float64) float64 {
	return math.Round(min(max(x, 0.05), 0.95)*1000) / 1000
}

func (g *PlayerGenerator) names(r *rand.Rand, p *domain.Player) {
	n := g.cfg.Names
	p.FirstName = n.First[r.IntN(len(n.First))]
	p.LastName = n.Last[r.IntN(len(n.Last))]
	if r.Float64() < g.cfg.NicknameRate {
		p.Nickname = n.Nicknames[r.IntN(len(n.Nicknames))]
	}
}

func clamp(v, lo, hi int) int { return min(max(v, lo), hi) }
