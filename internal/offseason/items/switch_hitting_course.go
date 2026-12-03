package items

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Switch-Hitting Course (M5 plan §8.3, E19.4): the hitter who struggles
// most against same-side pitching learns to switch-hit.
func init() {
	offseason.Register(switchHittingCourse{offseason.Base{M: offseason.Meta{
		ID: "switch_hitting_course", Name: "Switch-Hitting Course",
		Description: "The hitter who struggles most against same-side pitching learns to switch-hit.",
		Kind:        offseason.KindRole, Tags: []string{"contact", "oddity"},
		Faction: "Aurelian", Origin: "Six weeks at an Aurelian academy, batting with the other hand and a book on the head.",
		Version: 1,
	}}})
}

type switchHittingCourse struct{ offseason.Base }

// switchCandidate is the L or R batter with the lowest same-side split
// (VsRHP for R, VsLHP for L), then lower Contact, then the earlier slot.
func switchCandidate(c *offseason.Context, team domain.TeamID) (domain.PlayerID, bool) {
	type row struct {
		id                 domain.PlayerID
		split, contact, at int
	}
	var rows []row
	for i, id := range c.Members(team, offseason.AmongAll) {
		p := c.League.Player(id)
		switch p.Bats {
		case domain.HandR:
			rows = append(rows, row{id, p.Attrs.Get(domain.VsRHP), p.Attrs.Get(domain.Contact), i})
		case domain.HandL:
			rows = append(rows, row{id, p.Attrs.Get(domain.VsLHP), p.Attrs.Get(domain.Contact), i})
		}
	}
	if len(rows) == 0 {
		return "", false
	}
	best := slices.MinFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(a.split, b.split), cmp.Compare(a.contact, b.contact), cmp.Compare(a.at, b.at))
	})
	return best.id, true
}

func (switchHittingCourse) Eligible(c *offseason.Context, team domain.TeamID) bool {
	_, ok := switchCandidate(c, team)
	return ok
}

func (switchHittingCourse) ChooseTargets(c *offseason.Context, team domain.TeamID, _ *rand.Rand) (offseason.Targets, error) {
	id, ok := switchCandidate(c, team)
	if !ok {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Players: []domain.PlayerID{id}}, nil
}

func (switchHittingCourse) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	id, ok := switchCandidate(c, team)
	if !ok || len(t.Players) != 1 || t.Players[0] != id {
		return nil, offseason.ErrNoTarget
	}
	ch, err := c.SetBats(id, domain.HandS)
	if err != nil {
		return nil, err
	}
	return []offseason.Change{ch}, nil
}
