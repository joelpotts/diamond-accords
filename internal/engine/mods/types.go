// Package mods is the modifier system (E8.2, plan §8.3): temporary,
// stackable, self-expiring changes to players' attributes and to a few
// simulation parameters, which hooks request (abilities, the wind, flavor
// events). Every roll reads attributes through a Table, so a modifier
// changes the simulation without the roll code knowing about it.
//
// It is a leaf of the engine: pure, deterministic, no I/O.
package mods

import (
	"fmt"
	"strconv"
	"strings"

	"baseball-sim/internal/domain"
)

// Op is how a modifier changes a value.
type Op uint8

// Ops. Effective value: (base + Σ add) × Π multiply, then the latest set
// replaces it, then clamp.
const (
	OpAdd Op = iota + 1
	OpMultiply
	OpSet
)

var opNames = map[Op]string{OpAdd: "add", OpMultiply: "multiply", OpSet: "set"}

func (o Op) String() string {
	if n, ok := opNames[o]; ok {
		return n
	}
	return fmt.Sprintf("Op(%d)", o)
}

// ParseOp parses "add", "multiply" or "set".
func ParseOp(s string) (Op, error) {
	for o, n := range opNames {
		if n == s {
			return o, nil
		}
	}
	return 0, fmt.Errorf("mods: unknown op %q", s)
}

// StackRule says what happens when a modifier with the same ID and target
// is already active.
type StackRule uint8

// Stack rules.
const (
	Stack   StackRule = iota // both apply
	Replace                  // the new one replaces the old
	Max                      // the larger change wins; a tie goes to the new one
)

var stackNames = map[StackRule]string{Stack: "stack", Replace: "replace", Max: "max"}

func (r StackRule) String() string {
	if n, ok := stackNames[r]; ok {
		return n
	}
	return fmt.Sprintf("StackRule(%d)", r)
}

// ParseStackRule parses "stack", "replace" or "max".
func ParseStackRule(s string) (StackRule, error) {
	for r, n := range stackNames {
		if n == s {
			return r, nil
		}
	}
	return 0, fmt.Errorf("mods: unknown stacking %q", s)
}

// DurationKind is how long a modifier lasts.
type DurationKind uint8

// Durations.
const (
	DurPitch        DurationKind = iota + 1 // through the next pitch and its play
	DurPA                                   // until the plate appearance ends
	DurInning                               // until the half-inning ends
	DurGame                                 // the rest of the game
	DurUntilRemoved                         // until its hook removes it
	DurEvents                               // for the next N events
)

var durNames = map[DurationKind]string{
	DurPitch: "ThisPitch", DurPA: "ThisPA", DurInning: "ThisInning", DurGame: "ThisGame",
	DurUntilRemoved: "UntilRemoved", DurEvents: "NEvents",
}

// Duration is a modifier's lifetime. N is the event count for DurEvents.
type Duration struct {
	Kind DurationKind
	N    int
}

// Durations as values, for hook code: mods.ThisPA, mods.NEvents(3).
var (
	ThisPitch    = Duration{Kind: DurPitch}
	ThisPA       = Duration{Kind: DurPA}
	ThisInning   = Duration{Kind: DurInning}
	ThisGame     = Duration{Kind: DurGame}
	UntilRemoved = Duration{Kind: DurUntilRemoved}
)

// NEvents lasts for the next n events, custom events included.
func NEvents(n int) Duration { return Duration{Kind: DurEvents, N: n} }

func (d Duration) String() string {
	if d.Kind == DurEvents {
		return fmt.Sprintf("NEvents(%d)", d.N)
	}
	if n, ok := durNames[d.Kind]; ok {
		return n
	}
	return fmt.Sprintf("Duration(%d)", d.Kind)
}

// ParseDuration parses "ThisPitch", "ThisPA", "ThisInning", "ThisGame",
// "UntilRemoved" or "NEvents(n)".
func ParseDuration(s string) (Duration, error) {
	if rest, ok := strings.CutPrefix(s, "NEvents("); ok {
		n, err := strconv.Atoi(strings.TrimSuffix(rest, ")"))
		if err != nil || !strings.HasSuffix(rest, ")") || n < 1 {
			return Duration{}, fmt.Errorf("mods: duration %q: want NEvents(n) with n >= 1", s)
		}
		return NEvents(n), nil
	}
	for k, n := range durNames {
		if n == s && k != DurEvents {
			return Duration{Kind: k}, nil
		}
	}
	return Duration{}, fmt.Errorf("mods: unknown duration %q", s)
}

// WhoKind is what a modifier targets.
type WhoKind uint8

// Target kinds.
const (
	WhoPlayer WhoKind = iota + 1
	WhoSide           // every player on one team (all nine, the pitcher too)
	WhoAll            // every player in the game
)

// Who is a modifier's target: one player, one team, or everyone.
type Who struct {
	Kind   WhoKind
	Player domain.PlayerID // WhoPlayer
	Side   int             // WhoSide: state.Away (0) or state.Home (1)
}

// Player targets one player.
func Player(id domain.PlayerID) Who { return Who{Kind: WhoPlayer, Player: id} }

// Side targets one team: 0 away, 1 home.
func Side(side int) Who { return Who{Kind: WhoSide, Side: side} }

// All targets every player in the game.
func All() Who { return Who{Kind: WhoAll} }

func (w Who) String() string {
	switch w.Kind {
	case WhoPlayer:
		return string(w.Player)
	case WhoSide:
		if w.Side == 1 {
			return "home"
		}
		return "away"
	case WhoAll:
		return "all"
	}
	return fmt.Sprintf("Who(%d)", w.Kind)
}

// Target is who a modifier applies to and what it changes: an attribute
// key from the domain registry ("Contact") or a sim parameter key
// ("bip.carry_ft").
type Target struct {
	Who  Who
	Attr string
}

// Modifier is a requested change (§8.3).
type Modifier struct {
	ID       string // with Target, the stacking key
	Target   Target
	Op       Op
	Amount   float64
	Duration Duration
	// Condition is an optional expr evaluated each time the modifier would
	// apply, against {state, actor} (CondEnv). False: it doesn't apply.
	Condition string
	Source    string // "ability:clutch_gene", "wind", "flavor:brownout"
	Stacking  StackRule
}

// ParamDef is a sim parameter modifiers can target: its value with no
// modifiers, and its range (config/sim.yaml, params).
type ParamDef struct {
	Neutral, Min, Max float64
}
