package items

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Clutch Inheritance (M5 plan §8.2, E19.3): the player with the most RBIs
// in one-run games learns Clutch Gene, or another clutch ability.
func init() {
	offseason.Register(abilityItem{
		Base: offseason.Base{M: offseason.Meta{
			ID: "clutch_inheritance", Name: "Clutch Inheritance",
			Description: "The player with the most RBIs in one-run games learns Clutch Gene, or another clutch ability.",
			Kind:        offseason.KindAbility, Tags: []string{"clutch"},
			Faction: "Synthexa", Origin: "A Synthexa splice taken from whoever drove in the big runs. The clinic calls it an inheritance.",
			Version: 1,
		}},
		order:   byStat("rbi_one_run", offseason.OrderHighest),
		choices: clutchChoices,
	})
}

// ClutchSet is Clutch Inheritance's fallback when the player can't
// receive clutch_gene, sorted (E19.3 §2.6; bases_loaded_calm only reaches
// a pitcher).
var ClutchSet = []string{"bases_loaded_calm", "code_of_honor", "night_owl", "pack_mentality", "seventh_heaven"}

func clutchChoices(c *offseason.Context, p domain.PlayerID) []string {
	if ids := c.Receivable(p, []string{"clutch_gene"}); len(ids) > 0 {
		return ids
	}
	return c.Receivable(p, ClutchSet)
}
