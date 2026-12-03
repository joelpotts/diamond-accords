package items

import (
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Patch Notes v2.0 (M5 plan §8.1, E19.2): a random player gets +2 to every
// attribute in one random group (hitting, running, fielding or pitching).
// Code because it picks a group per player.
func init() {
	offseason.Register(patchNotes{offseason.Base{M: offseason.Meta{
		ID: "patch_notes_v2", Name: "Patch Notes v2.0",
		Description: "A random player: +2 to every attribute in one random group (hitting, running, fielding or pitching).",
		Kind:        offseason.KindUpgrade, Tags: []string{"team", "oddity"},
		Faction: "Byte Knights", Origin: "The Byte Knights push an overnight update. The changelog just says 'improvements'.",
		Version: 1,
	}}})
}

// patchNotesAmount is each attribute's raise.
const patchNotesAmount = 2

// patchGroups are the groups a patch can land in, in draw order. Never
// General (Durability, Consistency, Leadership).
var patchGroups = []domain.Group{domain.GroupHitting, domain.GroupRunning, domain.GroupFielding, domain.GroupPitching}

type patchNotes struct{ offseason.Base }

func (patchNotes) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return slices.ContainsFunc(c.Members(team, offseason.AmongAll), func(p domain.PlayerID) bool {
		return len(openGroups(c, p)) > 0
	})
}

// ChooseTargets: the first player of one shuffle with a group that has
// room, then one of their open groups, drawn uniformly.
func (patchNotes) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	for _, p := range offseason.Shuffled(r, c.Members(team, offseason.AmongAll)) {
		if groups := openGroups(c, p); len(groups) > 0 {
			g := groups[r.IntN(len(groups))]
			return offseason.Targets{Players: []domain.PlayerID{p}, Group: g.String()}, nil
		}
	}
	return offseason.Targets{}, offseason.ErrNoTarget
}

// Apply raises every attribute of the group by up to 2 (clamped to the
// cap; the platoon attributes count as hitting and move on their own
// -15..15 scale). The change records the group for the Reveal's line.
func (patchNotes) Apply(c *offseason.Context, _ domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	g, ok := parseGroup(t.Group)
	if len(t.Players) != 1 || !ok {
		return nil, offseason.ErrNoTarget
	}
	var adds []offseason.AttrAdd
	for _, d := range domain.AttrsInGroup(g) {
		adds = append(adds, offseason.AttrAdd{Attr: d.ID, Amount: patchNotesAmount})
	}
	ch, raised := c.Raise(t.Players[0], adds)
	if !raised {
		return nil, offseason.ErrNoTarget
	}
	ch.Targets.Group = t.Group
	return []offseason.Change{ch}, nil
}

// openGroups are the patch groups where p has room in some attribute.
func openGroups(c *offseason.Context, p domain.PlayerID) []domain.Group {
	var out []domain.Group
	for _, g := range patchGroups {
		if slices.ContainsFunc(domain.AttrsInGroup(g), func(d domain.AttrDef) bool { return c.Headroom(p, d.ID) > 0 }) {
			out = append(out, g)
		}
	}
	return out
}

func parseGroup(s string) (domain.Group, bool) {
	for _, g := range patchGroups {
		if g.String() == s {
			return g, true
		}
	}
	return 0, false
}
