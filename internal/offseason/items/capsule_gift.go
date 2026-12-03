package items

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Capsule Gift (M5 plan §8.2, E19.3): a random player learns a random
// ability they can receive.
func init() {
	offseason.Register(abilityItem{
		Base: offseason.Base{M: offseason.Meta{
			ID: "capsule_gift", Name: "Capsule Gift",
			Description: "A random player learns a random ability.",
			Kind:        offseason.KindAbility, Tags: []string{"oddity"},
			Faction: "Accord League", Origin: "A spare capsule from the Great Hopper, delivered unopened. Something useful was inside.",
			Version: 1,
		}},
		order:   shuffledAll,
		choices: func(c *offseason.Context, p domain.PlayerID) []string { return c.AllReceivable(p) },
	})
}
