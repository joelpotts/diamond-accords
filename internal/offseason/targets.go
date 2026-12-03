package offseason

import (
	"cmp"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
)

// Among is which of a team's players a helper considers.
type Among string

// Amongs.
const (
	AmongAll      Among = "all"      // the nine, in batting order (everyone bats)
	AmongPosition Among = "position" // the eight position players
	AmongPitcher  Among = "pitcher"
	AmongCatcher  Among = "catcher"
)

// Orders for ByStat and ByAttr.
const (
	OrderHighest = "highest"
	OrderLowest  = "lowest"
)

// Members lists a team's players of a kind, in batting order.
func (c *Context) Members(team domain.TeamID, among Among) []domain.PlayerID {
	t := c.League.Team(team)
	if t == nil {
		return nil
	}
	var out []domain.PlayerID
	for _, s := range t.Lineup {
		switch {
		case among == AmongAll,
			among == AmongPosition && s.Position != domain.PosP,
			among == AmongPitcher && s.Position == domain.PosP,
			among == AmongCatcher && s.Position == domain.PosC:
			out = append(out, s.PlayerID)
		}
	}
	return out
}

// tiebreak is the seeded order of equal values: lower first.
func (c *Context) tiebreak(key string, id domain.PlayerID) uint64 {
	return rng.Hash64(c.Seed, "offseason.tiebreak", key, string(id))
}

// rankBy orders ids by value (highest or lowest first), ties by the
// seeded hash for key.
func (c *Context) rankBy(ids []domain.PlayerID, key, order string, value func(domain.PlayerID) float64) []domain.PlayerID {
	out := slices.Clone(ids)
	vals := make(map[domain.PlayerID]float64, len(out))
	for _, id := range out {
		vals[id] = value(id)
	}
	slices.SortFunc(out, func(a, b domain.PlayerID) int {
		byValue := cmp.Compare(vals[a], vals[b])
		if order == OrderHighest {
			byValue = -byValue
		}
		return cmp.Or(byValue, cmp.Compare(c.tiebreak(key, a), c.tiebreak(key, b)))
	})
	return out
}

// statOf is a player's value for a player metric in the audited season; 0
// without stats.
func (c *Context) statOf(id domain.PlayerID, stat string) float64 {
	m, ok := PlayerMetric(stat)
	if !ok || c.Stats == nil {
		return 0
	}
	p := c.Stats.Player(id)
	if p == nil {
		return 0
	}
	return m.Player(p)
}

// ByStat orders a team's players by a player metric (PlayerMetricKeys)
// over the audited season: "worst batter by OPS" is
// ByStat(team, AmongAll, "ops", OrderLowest).
func (c *Context) ByStat(team domain.TeamID, among Among, stat, order string) []domain.PlayerID {
	return c.rankBy(c.Members(team, among), stat, order, func(id domain.PlayerID) float64 { return c.statOf(id, stat) })
}

// ByAttr orders a team's players by an attribute: "the slowest player" is
// ByAttr(team, AmongAll, domain.Speed, OrderLowest).
func (c *Context) ByAttr(team domain.TeamID, among Among, attr domain.AttrID, order string) []domain.PlayerID {
	return c.rankBy(c.Members(team, among), attr.String(), order, func(id domain.PlayerID) float64 {
		return float64(c.League.Player(id).Attrs.Get(attr))
	})
}

// StatAllZero reports whether every one of ids has 0 for stat.
func (c *Context) StatAllZero(ids []domain.PlayerID, stat string) bool {
	for _, id := range ids {
		if c.statOf(id, stat) != 0 {
			return false
		}
	}
	return true
}

// Shuffled is a shuffled copy of ids, drawn from r.
func Shuffled(r *rand.Rand, ids []domain.PlayerID) []domain.PlayerID {
	out := slices.Clone(ids)
	r.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// Ceiling is the most attr may reach for p: min(Generated + growth cap,
// the attribute's max).
func (c *Context) Ceiling(p domain.PlayerID, attr domain.AttrID) int {
	pl := c.League.Player(p)
	return min(pl.Generated.Get(attr)+c.Caps.AttrGrowth, attr.Def().Max)
}

// Headroom is how far attr can still rise for p: Ceiling minus the
// current value, at least 0 (a swap may have brought it above).
func (c *Context) Headroom(p domain.PlayerID, attr domain.AttrID) int {
	return max(c.Ceiling(p, attr)-c.League.Player(p).Attrs.Get(attr), 0)
}

// WithHeadroom keeps, in order, the players with headroom in at least one
// of attrs.
func (c *Context) WithHeadroom(ids []domain.PlayerID, attrs []domain.AttrID) []domain.PlayerID {
	var out []domain.PlayerID
	for _, id := range ids {
		if slices.ContainsFunc(attrs, func(a domain.AttrID) bool { return c.Headroom(id, a) > 0 }) {
			out = append(out, id)
		}
	}
	return out
}
