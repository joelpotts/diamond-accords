package offseason

import (
	"slices"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
)

// Ability items (E19.3): who may receive what, and the Hopper's history.

// DrawGroup is a player's draw group (abilities.DrawPitcher for the
// lineup's pitcher, else abilities.DrawPosition): what the generator could
// have given them, and so what an item may.
func (c *Context) DrawGroup(id domain.PlayerID) string {
	p := c.League.Player(id)
	if p != nil {
		if t := c.League.Team(p.TeamID); t != nil && t.Pitcher() == id {
			return abilities.DrawPitcher
		}
	}
	return abilities.DrawPosition
}

// Holds reports whether the player already has the ability.
func (c *Context) Holds(id domain.PlayerID, abilityID string) bool {
	p := c.League.Player(id)
	return p != nil && slices.ContainsFunc(p.Abilities, func(a domain.AbilityRef) bool { return a.ID == abilityID })
}

// Receivable keeps, in order, the abilities of ids the player may be
// given: drawable for their draw group (never negative, never another
// group's) and not already held.
func (c *Context) Receivable(id domain.PlayerID, ids []string) []string {
	if c.Abilities == nil || c.League.Player(id) == nil {
		return nil
	}
	drawable := c.Abilities.Drawable(c.DrawGroup(id))
	var out []string
	for _, a := range ids {
		if slices.Contains(drawable, a) && !c.Holds(id, a) {
			out = append(out, a)
		}
	}
	return out
}

// AllReceivable is every ability the player may be given, sorted.
func (c *Context) AllReceivable(id domain.PlayerID) []string {
	if c.Abilities == nil {
		return nil
	}
	return c.Receivable(id, c.Abilities.Drawable(c.DrawGroup(id)))
}

// HopperHistory tells Heirloom (E19.3) who went into the Hopper pool in
// the latest reset, with the abilities they hold now. E22.1 provides it
// (the Audit and the Reveal set Context.Hopper); until then there is no
// reset, and ok is false. Implementations are read-only and pure.
type HopperHistory interface {
	LastReset() (players []HopperPlayer, ok bool)
}

// HopperPlayer is one player of the latest reset and their abilities.
type HopperPlayer struct {
	ID        domain.PlayerID
	Abilities []domain.AbilityRef
}

// NoHopperHistory is the history before the first Hopper reset.
type NoHopperHistory struct{}

// LastReset reports no reset.
func (NoHopperHistory) LastReset() ([]HopperPlayer, bool) { return nil, false }

var _ HopperHistory = NoHopperHistory{}

// HopperHistory is c.Hopper, or NoHopperHistory when unset.
func (c *Context) HopperHistory() HopperHistory {
	if c.Hopper == nil {
		return NoHopperHistory{}
	}
	return c.Hopper
}
