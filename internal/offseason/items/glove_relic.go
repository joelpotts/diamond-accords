package items

import (
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Glove Relic (M5 plan §8.2, E19.3): the fielder with the fewest errors
// learns a fielding ability that fits their position.
func init() {
	offseason.Register(abilityItem{
		Base: offseason.Base{M: offseason.Meta{
			ID: "glove_relic", Name: "Glove Relic",
			Description: "The fielder with the fewest errors learns a fielding ability.",
			Kind:        offseason.KindAbility, Tags: []string{"defense"},
			Faction: "Church of the Infinite Inning", Origin: "A glove relic from the Church's vault, lent for one season at a time, forever.",
			Version: 1,
		}},
		order:   gloveOrder,
		choices: gloveChoices,
	})
}

// GloveFits are the positions each fielder ability fits (E19.3 §2.4).
// GloveEveryPosition lists the fielder abilities deliberately given to
// every position; a test fails on a fielder ability in neither.
var (
	GloveFits = map[string][]domain.Position{
		"human_vacuum": {domain.Pos1B, domain.Pos2B, domain.Pos3B, domain.PosSS}, // actor.IsInfielder
		"cannon_arm":   {domain.PosLF, domain.PosCF, domain.PosRF},               // outfield throws
	}
	// E24.5: Field General and Short Memory read no position (any fielder,
	// the catcher too).
	GloveEveryPosition = []string{"field_general", "short_memory"}
)

// gloveOrder is the eight position players by errors, fewest first, then
// chances, most first, then seeded.
func gloveOrder(c *offseason.Context, team domain.TeamID, _ *rand.Rand) []domain.PlayerID {
	ids := c.ByStat(team, offseason.AmongPosition, "chances", offseason.OrderHighest) // seeded ties
	errs := map[domain.PlayerID]int{}
	for _, id := range ids {
		if s := c.Stats.Player(id); s != nil {
			errs[id] = s.Errors
		}
	}
	slices.SortStableFunc(ids, func(a, b domain.PlayerID) int { return errs[a] - errs[b] })
	return ids
}

// gloveChoices are the fielder abilities the player can receive that fit
// their lineup position.
func gloveChoices(c *offseason.Context, p domain.PlayerID) []string {
	pos, ok := lineupPosition(c, p)
	if !ok {
		return nil
	}
	var out []string
	for _, id := range ownedBy(c, c.AllReceivable(p), abilities.OwnerFielder) {
		fits, listed := GloveFits[id]
		if !listed || slices.Contains(fits, pos) {
			out = append(out, id)
		}
	}
	return out
}

// lineupPosition is the player's position in their team's lineup.
func lineupPosition(c *offseason.Context, p domain.PlayerID) (domain.Position, bool) {
	pl := c.League.Player(p)
	if pl == nil {
		return 0, false
	}
	t := c.League.Team(pl.TeamID)
	if t == nil {
		return 0, false
	}
	for _, s := range t.Lineup {
		if s.PlayerID == p {
			return s.Position, true
		}
	}
	return 0, false
}
