package items

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Gene Polish (M5 plan §8.1): a random player gets +3 to their three
// lowest attributes. Code because it picks attributes per player.
func init() {
	offseason.Register(genePolish{offseason.Base{M: offseason.Meta{
		ID: "gene_polish", Name: "Gene Polish",
		Description: "A random player: +3 to their three lowest attributes.",
		Kind:        offseason.KindUpgrade, Tags: []string{"underdog", "oddity"},
		Faction: "Synthexa", Origin: "A complimentary wellness voucher. Side effects pending review.",
		Version: 2, // E19.2: ability-only attributes for holders of a scaling ability
	}}})
}

// genePolishAmount is each attribute's raise.
const genePolishAmount = 3

type genePolish struct{ offseason.Base }

func (genePolish) Eligible(c *offseason.Context, team domain.TeamID) bool {
	return slices.ContainsFunc(c.Members(team, offseason.AmongAll), func(p domain.PlayerID) bool {
		return len(lowestThree(c, p)) > 0
	})
}

func (genePolish) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	for _, p := range offseason.Shuffled(r, c.Members(team, offseason.AmongAll)) {
		if attrs := lowestThree(c, p); len(attrs) > 0 {
			return offseason.Targets{Players: []domain.PlayerID{p}, Attrs: attrs}, nil
		}
	}
	return offseason.Targets{}, offseason.ErrNoTarget
}

func (genePolish) Apply(c *offseason.Context, _ domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	if len(t.Players) != 1 {
		return nil, offseason.ErrNoTarget
	}
	var adds []offseason.AttrAdd
	for _, key := range t.Attrs {
		d, ok := domain.AttrByKey(key)
		if !ok {
			return nil, offseason.ErrNoTarget
		}
		adds = append(adds, offseason.AttrAdd{Attr: d.ID, Amount: genePolishAmount})
	}
	ch, ok := c.Raise(t.Players[0], adds)
	if !ok {
		return nil, offseason.ErrNoTarget
	}
	return []offseason.Change{ch}, nil
}

// lowestThree is the player's three lowest attributes that still have
// headroom (ties by AttrID order). It skips the platoon attributes (a
// different scale), the ability-only ones unless the player holds an
// ability that scales with them (E24.4, E19.2 §4.1) and Composure for
// non-pitchers: a polish never lands where it does nothing.
func lowestThree(c *offseason.Context, id domain.PlayerID) []string {
	p := c.League.Player(id)
	if p == nil {
		return nil
	}
	var cands []domain.AttrDef
	for _, d := range domain.AllAttrs() {
		switch {
		case d.ID == domain.VsLHP || d.ID == domain.VsRHP, d.AbilityOnly && !c.ScalesWith(id, d.ID),
			d.ID == domain.Composure && !p.CanPitch(),
			c.Headroom(id, d.ID) == 0:
			continue
		}
		cands = append(cands, d)
	}
	slices.SortStableFunc(cands, func(a, b domain.AttrDef) int { return cmp.Compare(p.Attrs.Get(a.ID), p.Attrs.Get(b.ID)) })
	var out []string
	for _, d := range cands[:min(3, len(cands))] {
		out = append(out, d.Key)
	}
	return out
}
