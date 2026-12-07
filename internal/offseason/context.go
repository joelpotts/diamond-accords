package offseason

import (
	"slices"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
)

// Context is everything an item may read, and the only way to change the
// league.
type Context struct {
	Season       string // the season just played and audited
	SeasonNumber int    // its number (E16.3)
	Seed         uint64 // its seed (SeasonConfig.Seed)
	League       *League
	Stats        *SeasonStats // E18.3, the audited season
	Abilities    *abilities.Registry
	Weights      ratings.Weights
	Caps         Caps
	Defendant    domain.TeamID // set only while applying a Settlement (E21.2)
	// Items is the item registry, set only while applying a Settlement
	// (E21.2's Out-of-Court Settlement applies an upgrade item).
	Items  *Registry
	Hopper HopperHistory // the latest Hopper reset (E22.1); nil: none yet (Heirloom, E19.3)
	// Polished is how much Pitch Polish (E19.4) already raised each
	// pitcher's pitch grades in earlier offseasons, by kind, from the
	// ledger (store.PitchPolished); nil: none.
	Polished map[domain.PlayerID]map[domain.PitchKind]int
}

// ScalesWith reports whether player p holds an ability that scales with
// attr (E24.4's amount_from/limit_from, or a code ability's ScalesWith):
// only then does an item raise Leadership, Stamina or Durability for them.
func (c *Context) ScalesWith(p domain.PlayerID, attr domain.AttrID) bool {
	pl := c.League.Player(p)
	if pl == nil || c.Abilities == nil {
		return false
	}
	return slices.ContainsFunc(pl.Abilities, func(a domain.AbilityRef) bool {
		return slices.Contains(c.Abilities.ScalesWith(a.ID), attr.String())
	})
}

// Above lists the teams that finished above team, best first (FinalRank).
// Teams without a rank, and team itself without one, give none.
func (c *Context) Above(team domain.TeamID) []domain.TeamID {
	me := c.League.Team(team)
	if me == nil || me.FinalRank == 0 {
		return nil
	}
	var above []*Team
	for _, t := range c.League.Teams {
		if t.FinalRank > 0 && t.FinalRank < me.FinalRank {
			above = append(above, t)
		}
	}
	slices.SortFunc(above, func(a, b *Team) int { return a.FinalRank - b.FinalRank })
	out := make([]domain.TeamID, len(above))
	for i, t := range above {
		out[i] = t.ID
	}
	return out
}
