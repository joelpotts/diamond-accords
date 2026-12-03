package items

import (
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// The cross-team items (M5 plan §8.5, E19.5): a player of the receiving
// team copies (Talent Subpoena) or swaps (Hostile Takeover ⚖) one
// attribute group with the best hitter of a team that finished above. The
// receiver never loses anything; the champion has no team above.
func init() {
	offseason.Register(crossTeam{Base: offseason.Base{M: offseason.Meta{
		ID: "talent_subpoena", Name: "Talent Subpoena",
		Description: "A random player copies one group of skills from the best hitter of a team that finished above them.",
		Kind:        offseason.KindCrossTeam, Tags: []string{"underdog"},
		Faction: "Litigrate", Origin: "Litigrate serves the subpoena at the other clubhouse. Compliance is mandatory and remarkably fast.",
		Version: 1,
	}}})
	offseason.Register(crossTeam{swap: true, Base: offseason.Base{M: offseason.Meta{
		ID: "hostile_takeover", Name: "Hostile Takeover (of Stats)",
		Description: "A random player swaps one group of skills with the best hitter of a team that finished above them. Only the better skills change hands.",
		Kind:        offseason.KindCrossTeam, Tags: []string{"underdog"},
		Faction: "OmniDyne", Origin: "A small, legal, extremely hostile takeover. Accounting never stopped fighting the Takeover Wars.",
		Version: 1,
	}}})
}

type crossTeam struct {
	offseason.Base
	swap bool // Hostile Takeover: the source loses what the receiver gains
}

// source is a team's best batter by OPS in the audited season (seeded
// ties), or "".
func source(c *offseason.Context, team domain.TeamID) domain.PlayerID {
	if ids := c.ByStat(team, offseason.AmongAll, "ops", offseason.OrderHighest); len(ids) > 0 {
		return ids[0]
	}
	return ""
}

// gains are, in registry order, the group's attributes where the source
// is better, each by min(source − receiver, the receiver's room).
func gains(c *offseason.Context, r, s domain.PlayerID, g domain.Group) []offseason.AttrAdd {
	var out []offseason.AttrAdd
	rp, sp := c.League.Player(r), c.League.Player(s)
	for _, d := range domain.AttrsInGroup(g) {
		if n := min(sp.Attrs.Get(d.ID)-rp.Attrs.Get(d.ID), c.Headroom(r, d.ID)); n > 0 {
			out = append(out, offseason.AttrAdd{Attr: d.ID, Amount: n})
		}
	}
	return out
}

// helping are the groups (Hitting, Running, Fielding, Pitching) where the
// receiver would gain at least one point.
func helping(c *offseason.Context, r, s domain.PlayerID) []domain.Group {
	var out []domain.Group
	for _, g := range patchGroups {
		if len(gains(c, r, s, g)) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func (crossTeam) Eligible(c *offseason.Context, team domain.TeamID) bool {
	for _, above := range c.Above(team) {
		s := source(c, above)
		if s == "" {
			continue
		}
		if slices.ContainsFunc(c.Members(team, offseason.AmongAll), func(r domain.PlayerID) bool { return len(helping(c, r, s)) > 0 }) {
			return true
		}
	}
	return false
}

// ChooseTargets draws, in this order: a shuffle of the receiving team's
// nine, a shuffle of the teams above, then (for the first receiver and
// team with a helping group) the group, uniform among the helping ones.
func (crossTeam) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	receivers := offseason.Shuffled(r, c.Members(team, offseason.AmongAll))
	above := c.Above(team) // best first: a defined order to shuffle
	r.Shuffle(len(above), func(i, j int) { above[i], above[j] = above[j], above[i] })
	for _, rc := range receivers {
		for _, at := range above {
			s := source(c, at)
			if s == "" {
				continue
			}
			if gs := helping(c, rc, s); len(gs) > 0 {
				g := gs[r.IntN(len(gs))]
				return offseason.Targets{Players: []domain.PlayerID{rc}, Team: at, Others: []domain.PlayerID{s}, Group: g.String()}, nil
			}
		}
	}
	return offseason.Targets{}, offseason.ErrNoTarget
}

// Apply reads both players' attributes now (an earlier change in the
// Reveal may have moved them) and raises the receiver; a takeover lowers
// the source by exactly as much, attribute by attribute. ErrNoTarget
// when the group no longer helps.
func (it crossTeam) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	g, ok := parseGroup(t.Group)
	if !ok || len(t.Players) != 1 || len(t.Others) != 1 || !slices.Contains(c.Above(team), t.Team) {
		return nil, offseason.ErrNoTarget
	}
	rc, s := t.Players[0], t.Others[0]
	if p := c.League.Player(s); p == nil || p.TeamID != t.Team {
		return nil, offseason.ErrNoTarget
	}
	adds := gains(c, rc, s, g)
	if len(adds) == 0 {
		return nil, offseason.ErrNoTarget
	}
	extra := map[string]any{"group": t.Group, "otherPlayerId": string(s), "otherTeamId": string(t.Team)}
	got, ok := c.Raise(rc, adds)
	if !ok {
		return nil, offseason.ErrNoTarget
	}
	got.OtherTeamID = t.Team
	got.Targets.Team, got.Targets.Others, got.Targets.Group = t.Team, []domain.PlayerID{s}, t.Group
	got.After.Extra = extra
	if !it.swap {
		return []offseason.Change{got}, nil
	}
	var vals []offseason.AttrValue
	sp := c.League.Player(s)
	for _, a := range adds {
		key := a.Attr.String()
		gained := got.After.Attrs[key] - got.Before.Attrs[key]
		vals = append(vals, offseason.AttrValue{Attr: a.Attr, Value: sp.Attrs.Get(a.Attr) - gained})
	}
	lost, err := c.SetAttrs(s, vals, false, team)
	if err != nil {
		return nil, err
	}
	// The source's row is on the source's team, in the receiver's block.
	lost.TeamID, lost.OtherTeamID = t.Team, team
	lost.Targets.Team, lost.Targets.Others, lost.Targets.Group = team, []domain.PlayerID{rc}, t.Group
	lost.After.Extra = map[string]any{"group": t.Group, "otherPlayerId": string(rc), "otherTeamId": string(team)}
	return []offseason.Change{got, lost}, nil
}
