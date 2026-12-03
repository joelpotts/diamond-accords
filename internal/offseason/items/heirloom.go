package items

import (
	"cmp"
	"maps"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Heirloom (M5 plan §8.2, E19.3): a random player learns an ability held
// by a player of the latest Hopper reset (Context.HopperHistory), with
// that holder's params. Never eligible before the first reset (E22.1).
func init() {
	offseason.Register(abilityItem{
		Base: offseason.Base{M: offseason.Meta{
			ID: "heirloom", Name: "Heirloom",
			Description: "A random player learns an ability once held by the last team to go into the Hopper.",
			Kind:        offseason.KindAbility, Tags: []string{"oddity"},
			Faction: "Order of the Horsehide", Origin: "Something left behind when a dynasty went back into the Hopper, kept and handed on.",
			Version: 1,
		}},
		order: shuffledAll,
		choices: func(c *offseason.Context, p domain.PlayerID) []string {
			pool := heirloomPool(c)
			return c.Receivable(p, slices.Sorted(maps.Keys(pool)))
		},
		ref: func(c *offseason.Context, abilityID string) (domain.AbilityRef, map[string]any) {
			h := heirloomPool(c)[abilityID]
			return domain.AbilityRef{ID: abilityID, Params: h.params}, map[string]any{"fromPlayerId": string(h.holder)}
		},
	})
}

type heirloomHolder struct {
	holder domain.PlayerID
	params map[string]any
}

// heirloomPool is every ability of the latest reset's players, each with
// its holder (the lowest player ID when several hold it) and their
// params; nil before the first reset.
func heirloomPool(c *offseason.Context) map[string]heirloomHolder {
	players, ok := c.HopperHistory().LastReset()
	if !ok {
		return nil
	}
	players = slices.Clone(players)
	slices.SortFunc(players, func(a, b offseason.HopperPlayer) int { return cmp.Compare(a.ID, b.ID) })
	pool := map[string]heirloomHolder{}
	for _, p := range players {
		for _, a := range p.Abilities {
			if _, seen := pool[a.ID]; !seen {
				pool[a.ID] = heirloomHolder{holder: p.ID, params: maps.Clone(a.Params)}
			}
		}
	}
	return pool
}
