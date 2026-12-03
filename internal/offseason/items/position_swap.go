package items

import (
	"math/rand/v2"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Position Swap (M5 plan §8.3, E19.4): the two fielders who'd field
// better in each other's positions swap them. Never P or C.
func init() {
	offseason.Register(positionSwap{offseason.Base{M: offseason.Meta{
		ID: "position_swap", Name: "Position Swap",
		Description: "The two fielders who'd field better in each other's positions swap them.",
		Kind:        offseason.KindRole, Tags: []string{"defense"},
		Faction: "Sanitron", Origin: "A Sanitron sorting robot puts everyone back where they belong. We'll Take It From Here.",
		Version: 1,
	}}})
}

type positionSwap struct{ offseason.Base }

// bestSwap is E19.4 rule 2.3: of the pairs among 1B..RF where nobody
// fields worse and the total gain is at least 1, the largest total, then
// the larger smaller gain, then the lowest earlier batting slot, then the
// lowest other slot. ok is false when no pair is valid.
func bestSwap(c *offseason.Context, team domain.TeamID) (a, b domain.PlayerID, ok bool) {
	t := c.League.Team(team)
	var cands []domain.LineupSlot
	for _, s := range t.Lineup { // batting order
		if s.Position != domain.PosP && s.Position != domain.PosC {
			cands = append(cands, s)
		}
	}
	bestTotal, bestMin := 0, 0
	for i := range cands {
		for j := i + 1; j < len(cands); j++ {
			x, y := cands[i], cands[j]
			gainX := fieldingAt(c, x.PlayerID, y.Position) - fieldingAt(c, x.PlayerID, x.Position)
			gainY := fieldingAt(c, y.PlayerID, x.Position) - fieldingAt(c, y.PlayerID, y.Position)
			total, low := gainX+gainY, min(gainX, gainY)
			if gainX < 0 || gainY < 0 || total < 1 {
				continue
			}
			if !ok || total > bestTotal || total == bestTotal && low > bestMin {
				a, b, ok, bestTotal, bestMin = x.PlayerID, y.PlayerID, true, total, low
			}
		}
	}
	return a, b, ok
}

func (positionSwap) Eligible(c *offseason.Context, team domain.TeamID) bool {
	_, _, ok := bestSwap(c, team)
	return ok
}

func (positionSwap) ChooseTargets(c *offseason.Context, team domain.TeamID, _ *rand.Rand) (offseason.Targets, error) {
	a, b, ok := bestSwap(c, team)
	if !ok {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Players: []domain.PlayerID{a, b}}, nil
}

func (positionSwap) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	a, b, ok := bestSwap(c, team)
	if !ok || len(t.Players) != 2 || t.Players[0] != a || t.Players[1] != b {
		return nil, offseason.ErrNoTarget
	}
	tm := c.League.Team(team)
	pa, pb := tm.Lineup[slotOf(tm, a)].Position, tm.Lineup[slotOf(tm, b)].Position
	lineup := swapPositions(tm, a, b)
	ca, err := c.SetRole(a, []domain.PositionRating{{Position: pb, Proficiency: proficiency(c.League.Player(a))}}, nil)
	if err != nil {
		return nil, err
	}
	cb, err := c.SetRole(b, []domain.PositionRating{{Position: pa, Proficiency: proficiency(c.League.Player(b))}}, nil)
	if err != nil {
		return nil, err
	}
	l, err := c.SetLineup(team, lineup)
	if err != nil {
		return nil, err
	}
	return []offseason.Change{ca, cb, l}, nil
}
