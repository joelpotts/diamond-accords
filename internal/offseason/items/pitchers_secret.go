package items

import (
	"math/rand/v2"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Pitcher's Secret (M5 plan §8.2, E19.3): the pitcher, and only the
// pitcher, learns a random pitching ability.
func init() {
	offseason.Register(abilityItem{
		Base: offseason.Base{M: offseason.Meta{
			ID: "pitchers_secret", Name: "Pitcher's Secret",
			Description: "The pitcher learns a random pitching ability.",
			Kind:        offseason.KindAbility, Tags: []string{"pitching", "control"},
			Faction: "Phreak Show", Origin: "Someone at the Phreak Show whispers a trick to the pitcher. It cost a ticket.",
			Version: 1,
		}},
		order: func(c *offseason.Context, team domain.TeamID, _ *rand.Rand) []domain.PlayerID {
			return c.Members(team, offseason.AmongPitcher)
		},
		choices: func(c *offseason.Context, p domain.PlayerID) []string {
			return ownedBy(c, c.AllReceivable(p), abilities.OwnerPitcher)
		},
	})
}

// ownedBy keeps the abilities whose owner is owner, in order.
func ownedBy(c *offseason.Context, ids []string, owner string) []string {
	var out []string
	for _, id := range ids {
		if info, ok := c.Abilities.Info(id); ok && info.Owner == owner {
			out = append(out, id)
		}
	}
	return out
}
