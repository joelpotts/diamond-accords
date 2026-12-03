package items

import (
	"cmp"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Signature Move (M5 plan §8.2, E19.3): the team's best hitter by OPS
// learns an ability that fits their best skill.
func init() {
	offseason.Register(abilityItem{
		Base: offseason.Base{M: offseason.Meta{
			ID: "signature_move", Name: "Signature Move",
			Description: "The team's best hitter by OPS learns an ability that fits their best skill.",
			Kind:        offseason.KindAbility, Tags: []string{"power", "contact", "speed"},
			Faction: "NovaCast", Origin: "NovaCast gives the team's best hitter a signature move, and a camera angle to go with it.",
			Version: 1,
		}},
		order:   byStat("ops", offseason.OrderHighest),
		choices: signatureChoices,
	})
}

// SignatureSkills are the skills Signature Move ranks, in tie order, each
// with the abilities that fit it (E19.3 §2.2; a test checks every ID
// exists).
var SignatureSkills = []struct {
	Attr      domain.AttrID
	Abilities []string
}{
	{domain.Contact, []string{"home_cooking", "sugar_rush"}},
	{domain.Power, []string{"hydraulic_swing", "moonshot", "showboat"}},
	{domain.Eye, []string{"third_eye"}},
	{domain.AvoidK, []string{"sewer_rat"}},
	{domain.Gap, []string{"pack_mentality"}},
	{domain.Speed, []string{"speed_demon"}},
	{domain.Clutch, []string{"clutch_gene", "code_of_honor", "night_owl"}},
}

// signatureChoices are the abilities of the player's best skill (by
// current value, ties in SignatureSkills order) that has any they can
// receive; none when no skill has any.
func signatureChoices(c *offseason.Context, p domain.PlayerID) []string {
	pl := c.League.Player(p)
	if pl == nil {
		return nil
	}
	skills := slices.Clone(SignatureSkills)
	slices.SortStableFunc(skills, func(a, b struct {
		Attr      domain.AttrID
		Abilities []string
	}) int {
		return cmp.Compare(pl.Attrs.Get(b.Attr), pl.Attrs.Get(a.Attr))
	})
	for _, s := range skills {
		if ids := c.Receivable(p, s.Abilities); len(ids) > 0 {
			return ids
		}
	}
	return nil
}
