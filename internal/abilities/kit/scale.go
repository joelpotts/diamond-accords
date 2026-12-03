package kit

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"baseball-sim/internal/domain"
)

// ScalingAttrs are the attributes abilities may scale with (E24.4): the
// ability-only ones, which the engine never reads.
var ScalingAttrs = []string{"Leadership", "Stamina", "Durability"}

// Scaled is an owner's ability-only attributes at game start. An ability
// reads them once, when it is built, so they never change mid-game.
type Scaled struct{ Leadership, Stamina, Durability int }

// ScaledOf picks the scaling attributes out of a player's attributes.
func ScaledOf(a domain.Attributes) Scaled {
	return Scaled{Leadership: a.Get(domain.Leadership), Stamina: a.Get(domain.Stamina), Durability: a.Get(domain.Durability)}
}

// Get returns the value of a scaling attribute; any other is an error.
func (s Scaled) Get(attr string) (int, error) {
	switch attr {
	case "Leadership":
		return s.Leadership, nil
	case "Stamina":
		return s.Stamina, nil
	case "Durability":
		return s.Durability, nil
	}
	return 0, errAttr(attr)
}

func errAttr(attr string) error {
	return fmt.Errorf("%q: want %s", attr, strings.Join(ScalingAttrs[:len(ScalingAttrs)-1], ", ")+" or "+ScalingAttrs[len(ScalingAttrs)-1])
}

// MaxScaledAmount caps AmountFrom.Max.
const MaxScaledAmount = 20

// AmountFrom is an amount that scales with an attribute:
// clamp(floor((value - above) / per), min, max). Above defaults to 50.
// Min is at least 1, so a low-attribute owner still gets something (the
// generator draws abilities without looking at attributes).
type AmountFrom struct {
	Attr  string `yaml:"attr" json:"attr"`
	Above *int   `yaml:"above" json:"above,omitempty"` // default 50
	Per   int    `yaml:"per" json:"per"`
	Min   int    `yaml:"min" json:"min"`
	Max   int    `yaml:"max" json:"max"`
}

// Validate checks the fields, each error naming its field.
func (a AmountFrom) Validate() error {
	var errs []error
	if !slices.Contains(ScalingAttrs, a.Attr) {
		errs = append(errs, fmt.Errorf("amount_from.attr %w", errAttr(a.Attr)))
	}
	if a.Per < 1 {
		errs = append(errs, fmt.Errorf("amount_from.per %d: want at least 1", a.Per))
	}
	if a.Min < 1 {
		errs = append(errs, fmt.Errorf("amount_from.min %d: want at least 1", a.Min))
	}
	if a.Max < a.Min || a.Max > MaxScaledAmount {
		errs = append(errs, fmt.Errorf("amount_from.max %d: want %d to %d", a.Max, max(a.Min, 1), MaxScaledAmount))
	}
	return errors.Join(errs...)
}

// Amount is the amount for s. Call only on a valid AmountFrom.
func (a AmountFrom) Amount(s Scaled) int {
	v, _ := s.Get(a.Attr)
	above := 50
	if a.Above != nil {
		above = *a.Above
	}
	n := int(math.Floor(float64(v-above) / float64(a.Per)))
	return min(max(n, a.Min), a.Max)
}

// LimitFrom is a per-game limit that scales with an attribute:
// clamp(floor(value / per), min, max). Min defaults to 1; Max 0 is no cap.
type LimitFrom struct {
	Attr string `yaml:"attr" json:"attr"`
	Per  int    `yaml:"per" json:"per"`
	Min  int    `yaml:"min" json:"min"`           // default 1
	Max  int    `yaml:"max" json:"max,omitempty"` // 0: no cap
}

// Validate checks the fields (after the Min default), each error naming
// its field.
func (l LimitFrom) Validate() error {
	var errs []error
	if !slices.Contains(ScalingAttrs, l.Attr) {
		errs = append(errs, fmt.Errorf("limit_from.attr %w", errAttr(l.Attr)))
	}
	if l.Per < 1 {
		errs = append(errs, fmt.Errorf("limit_from.per %d: want at least 1", l.Per))
	}
	if l.Min < 1 {
		errs = append(errs, fmt.Errorf("limit_from.min %d: want at least 1", l.Min))
	}
	if l.Max != 0 && l.Max < l.Min {
		errs = append(errs, fmt.Errorf("limit_from.max %d: want at least min (%d), or none", l.Max, l.Min))
	}
	return errors.Join(errs...)
}

// Limit is the per-game limit for s. Call only on a valid LimitFrom.
func (l LimitFrom) Limit(s Scaled) int {
	v, _ := s.Get(l.Attr)
	n := max(v/l.Per, l.Min) // v >= 1, so integer division floors
	if l.Max > 0 {
		n = min(n, l.Max)
	}
	return n
}

// Limiter counts fires against a per-game limit (Max 0: unlimited). Keep
// it in the hook: a replay builds the hook again and counts from zero.
type Limiter struct{ Max, Used int }

// Done reports whether the limit is used up.
func (l *Limiter) Done() bool { return l.Max > 0 && l.Used >= l.Max }

// Take counts a fire; false (counting nothing) once the limit is used up.
func (l *Limiter) Take() bool {
	if l.Done() {
		return false
	}
	l.Used++
	return true
}
