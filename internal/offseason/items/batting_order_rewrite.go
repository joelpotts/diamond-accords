package items

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// Batting Order Rewrite (M5 plan §8.3, E19.4): the order is rewritten by
// last season's numbers. Positions don't change.
func init() {
	offseason.Register(battingOrderRewrite{offseason.Base{M: offseason.Meta{
		ID: "batting_order_rewrite", Name: "Batting Order Rewrite",
		Description: "The batting order is rewritten by last season's numbers: the best on-base hitters lead off and the best sluggers bat in the middle.",
		Kind:        offseason.KindRole, Tags: []string{"team", "contact"},
		Faction: "Byte Knights", Origin: "The Byte Knights refactor the lineup card. It compiles on the first try.",
		Version: 1,
	}}})
}

type battingOrderRewrite struct{ offseason.Base }

// rewrittenOrder is E19.4 rule 2.2: slots 1-2 the two best OBP; of the
// rest, the best SLG 4th, the second 3rd, the third 5th; the last four
// 6th-9th by OPS. Ties: higher OPS, more PA, the earlier current slot.
func rewrittenOrder(c *offseason.Context, team domain.TeamID) [domain.LineupSize]domain.LineupSlot {
	t := c.League.Team(team)
	slots := t.Lineup[:]
	type row struct {
		slot          domain.LineupSlot
		at            int
		obp, slg, ops float64
		pa            int
	}
	rows := make([]row, len(slots))
	for i, s := range slots {
		st := stat(c, s.PlayerID)
		rows[i] = row{slot: s, at: i, obp: st.OBP(), slg: st.SLG(), ops: st.OPS(), pa: st.PA}
	}
	by := func(key func(row) float64) func(a, b row) int {
		return func(a, b row) int {
			return cmp.Or(-cmp.Compare(key(a), key(b)), -cmp.Compare(a.ops, b.ops), -cmp.Compare(a.pa, b.pa), cmp.Compare(a.at, b.at))
		}
	}
	slices.SortFunc(rows, by(func(r row) float64 { return r.obp }))
	top, rest := rows[:2], slices.Clone(rows[2:])
	slices.SortFunc(rest, by(func(r row) float64 { return r.slg }))
	middle, tail := rest[:3], rest[3:]
	slices.SortFunc(tail, by(func(r row) float64 { return r.ops }))
	order := []row{top[0], top[1], middle[1], middle[0], middle[2]}
	order = append(order, tail...)
	var out [domain.LineupSize]domain.LineupSlot
	for i, r := range order {
		out[i] = r.slot
	}
	return out
}

func (battingOrderRewrite) Eligible(c *offseason.Context, team domain.TeamID) bool {
	t := c.League.Team(team)
	return t != nil && rewrittenOrder(c, team) != t.Lineup
}

func (it battingOrderRewrite) ChooseTargets(c *offseason.Context, team domain.TeamID, _ *rand.Rand) (offseason.Targets, error) {
	if !it.Eligible(c, team) {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	var ids []domain.PlayerID
	for _, s := range rewrittenOrder(c, team) {
		ids = append(ids, s.PlayerID)
	}
	return offseason.Targets{Players: ids}, nil
}

func (it battingOrderRewrite) Apply(c *offseason.Context, team domain.TeamID, _ offseason.Targets) ([]offseason.Change, error) {
	if !it.Eligible(c, team) {
		return nil, offseason.ErrNoTarget
	}
	ch, err := c.SetLineup(team, rewrittenOrder(c, team))
	if err != nil {
		return nil, err
	}
	return []offseason.Change{ch}, nil
}
