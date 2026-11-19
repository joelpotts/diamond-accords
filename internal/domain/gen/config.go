// Package gen generates fully random, deterministic players and teams from a
// seed. Nothing is optimised or tuned to a role: every player draws every
// attribute from the same distribution, and lineups, batting orders,
// rotations and bullpen roles are random. Only the structure a legal game
// needs is guaranteed (13 pitchers, every fielding position coverable, a
// 5-man rotation, bullpen roles).
//
// It is not engine code, but follows the same rules: no global RNG, no
// clocks, no map iteration while drawing random numbers.
package gen

import (
	"errors"
	"fmt"
	"math"
)

// BatsRatio is the probability of each batting hand.
type BatsRatio struct{ R, L, S float64 }

// Config controls generation. Start from DefaultConfig.
type Config struct {
	Bats         BatsRatio
	ThrowsL      float64 // probability of throwing left-handed
	NicknameRate float64
	Names        Names
	Abilities    AbilityConfig
}

// AbilityConfig is how often players get abilities (E9.3), drawn at
// random: no archetypes, no stat thresholds. Each player gets exactly one
// ability with probability One, two different ones with probability Two,
// else none. All-average (calibration) players never get one.
type AbilityConfig struct {
	One, Two float64
	// Pool is what each kind of player may roll (abilities.Registry
	// Drawable). Empty pools give nobody an ability, which is the default.
	Pool AbilityPool
}

// AbilityPool is the ability IDs each kind of player may roll, drawn
// uniformly: position players from batter, runner, fielder and any
// abilities; pitchers, who bat, from pitcher, batter and any abilities.
type AbilityPool struct {
	Position, Pitcher []string
}

// DefaultConfig returns the default ratios with the given names.
func DefaultConfig(names Names) Config {
	return Config{
		Bats:         BatsRatio{R: 0.60, L: 0.30, S: 0.10},
		ThrowsL:      0.28,
		NicknameRate: 0.30, // lore §8.2: "often a nickname" (E1.7)
		Names:        names,
		Abilities:    AbilityConfig{One: 0.20, Two: 0.03},
	}
}

// Validate reports every problem with the configuration.
func (c Config) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if sum := c.Bats.R + c.Bats.L + c.Bats.S; math.Abs(sum-1) > 1e-9 || c.Bats.R < 0 || c.Bats.L < 0 || c.Bats.S < 0 {
		add("bats ratios %+v must be non-negative and sum to 1", c.Bats)
	}
	if c.ThrowsL < 0 || c.ThrowsL > 1 {
		add("throwsL %g, want 0..1", c.ThrowsL)
	}
	if c.NicknameRate < 0 || c.NicknameRate > 1 {
		add("nicknameRate %g, want 0..1", c.NicknameRate)
	}
	if a := c.Abilities; a.One < 0 || a.Two < 0 || a.One+a.Two > 1 {
		add("abilities: shares one %g and two %g must be non-negative and sum to at most 1", a.One, a.Two)
	}
	for kind, pool := range [][]string{c.Abilities.Pool.Position, c.Abilities.Pool.Pitcher} {
		seen := map[string]bool{}
		for _, id := range pool {
			if id == "" || seen[id] {
				add("abilities: %s pool: empty or repeated id %q", []string{"position", "pitcher"}[kind], id)
			}
			seen[id] = true
		}
	}
	if len(c.Names.First) == 0 || len(c.Names.Last) == 0 {
		add("names: first and last lists must not be empty")
	}
	if c.NicknameRate > 0 && len(c.Names.Nicknames) == 0 {
		add("names: nicknameRate > 0 but no nicknames")
	}
	return errors.Join(errs...)
}
