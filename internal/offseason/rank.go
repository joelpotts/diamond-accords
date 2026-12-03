package offseason

import (
	"cmp"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
)

// Ranked is one team's place in a category.
type Ranked struct {
	TeamID   domain.TeamID   `json:"teamId"`
	PlayerID domain.PlayerID `json:"playerId,omitempty"` // player scope: the team's best player
	Value    float64         `json:"value"`
	Rank     int             `json:"rank"`           // 1..len(Teams), no shared ranks
	Tied     bool            `json:"tied,omitempty"` // equal value to a neighbour: order set by the seeded tiebreak
}

// tiebreak orders equal values: lower first. Seeded per category, so the
// same tie can fall differently in another category or season.
func tiebreak(seed uint64, c Category, id string) uint64 {
	return rng.Hash64(seed, "offseason.tiebreak", c.ID, id)
}

// better orders a and b best first for c: by value, then by tiebreak hash.
func better(c Category, a, b float64, ha, hb uint64) int {
	byValue := cmp.Compare(b, a) // most: higher first
	if c.Order == OrderFewest {
		byValue = cmp.Compare(a, b)
	}
	return cmp.Or(byValue, cmp.Compare(ha, hb))
}

// values is each team's value for c, in s.Teams order, with the player
// behind it for player scope.
func values(c Category, s *SeasonStats, seed uint64) []Ranked {
	m := c.Metric()
	out := make([]Ranked, len(s.Teams))
	for i := range s.Teams {
		t := &s.Teams[i]
		out[i].TeamID = t.TeamID
		if c.Scope != ScopePlayer {
			out[i].Value = m.Team(t)
		}
	}
	if c.Scope != ScopePlayer {
		return out
	}
	found := make([]bool, len(s.Teams))
	hashes := make([]uint64, len(s.Teams))
	for j := range s.Players {
		p := &s.Players[j]
		i, ok := slices.BinarySearchFunc(s.Teams, p.TeamID, func(t TeamStats, id domain.TeamID) int { return cmp.Compare(t.TeamID, id) })
		if !ok {
			continue // Check reports it
		}
		v, h := m.Player(p), tiebreak(seed, c, string(p.PlayerID))
		if !found[i] || better(c, v, out[i].Value, h, hashes[i]) < 0 {
			out[i].Value, out[i].PlayerID, hashes[i], found[i] = v, p.PlayerID, h, true
		}
	}
	return out
}

// Rank ranks every team in s for c, best first: by value (descending for
// most, ascending for fewest), equal values by a seeded hash. Ranks are
// 1..n with no shares; rows that needed the tiebreak are flagged Tied.
// Player scope ranks each team by its best player (equal players are
// ordered by the same kind of hash).
func Rank(c Category, s *SeasonStats, seed uint64) []Ranked {
	out := values(c, s, seed)
	hash := map[domain.TeamID]uint64{}
	for _, r := range out {
		hash[r.TeamID] = tiebreak(seed, c, string(r.TeamID))
	}
	slices.SortFunc(out, func(a, b Ranked) int { return better(c, a.Value, b.Value, hash[a.TeamID], hash[b.TeamID]) })
	for i := range out {
		out[i].Rank = i + 1
		out[i].Tied = i > 0 && out[i-1].Value == out[i].Value || i+1 < len(out) && out[i+1].Value == out[i].Value
	}
	return out
}

// Degenerate reports whether every team has the same value for c: then
// the category can't be anyone's strength.
func Degenerate(c Category, s *SeasonStats) bool {
	vs := values(c, s, 0)
	for _, v := range vs[min(1, len(vs)):] {
		if v.Value != vs[0].Value {
			return false
		}
	}
	return true
}
