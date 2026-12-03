package offseason

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
)

// CandidatesPerTeam is how many candidates each team gets (M5 plan §6.2):
// one per known-for category. While the item pool is small (before
// E19.2), a team may get fewer; never none.
const CandidatesPerTeam = KnownForSize

// KnownFor is one category a team is known for, and its rank there.
type KnownFor struct {
	CategoryID string `json:"categoryId"`
	Rank       int    `json:"rank"`
}

// Candidate is one item a team may get on Sunday.
type Candidate struct {
	Slot         int     `json:"slot"`       // 1..3: the known-for slot that gave it
	CategoryID   string  `json:"categoryId"` // the reason
	CategoryRank int     `json:"categoryRank"`
	ItemID       string  `json:"itemId"`
	Targets      Targets `json:"targets"` // Saturday's preview
	Fallback     bool    `json:"fallback,omitempty"`
}

// AuditCategory is one drawn category with every team's rank.
type AuditCategory struct {
	Category
	DrawOrder int      // 1..8
	Ranks     []Ranked // every team, rank order
}

// AuditTeam is one team's known-for categories and candidates.
type AuditTeam struct {
	TeamID      domain.TeamID
	KnownFor    []KnownFor  // up to 3, best first
	Candidates  []Candidate // up to 3; none when HopperCalls
	HopperCalls bool
}

// Audit is Saturday's computation (M5 plan §6.2).
type Audit struct {
	Categories []AuditCategory // draw order
	Teams      []AuditTeam     // by FinalRank, champion first
}

// ItemStream is the stream an item draws its targets from for team: the
// Audit's preview and the Reveal (E19.6) both use it.
func ItemStream(seed uint64, team domain.TeamID, itemID string) *rand.Rand {
	return rng.New(seed).Stream("offseason.item:" + string(team) + ":" + itemID)
}

// PickKnownFor is the team's KnownForSize drawn categories with its best
// ranks; equal ranks ordered by rng.Hash64(seed, "offseason.knownfor",
// team, categoryID), lower first.
func PickKnownFor(team domain.TeamID, cats []AuditCategory, seed uint64) []KnownFor {
	var all []KnownFor
	for _, c := range cats {
		for _, r := range c.Ranks {
			if r.TeamID == team {
				all = append(all, KnownFor{CategoryID: c.ID, Rank: r.Rank})
			}
		}
	}
	h := func(id string) uint64 { return rng.Hash64(seed, "offseason.knownfor", string(team), id) }
	slices.SortFunc(all, func(a, b KnownFor) int {
		return cmp.Or(cmp.Compare(a.Rank, b.Rank), cmp.Compare(h(a.CategoryID), h(b.CategoryID)))
	})
	return all[:min(KnownForSize, len(all))]
}

// ErrNoCandidates: a team has no eligible item at all (a content bug).
var ErrNoCandidates = errors.New("offseason: no eligible candidates")

// PickCandidates draws one eligible candidate-pool item per known-for
// slot, no two the same, from the team's own stream
// (offseason.candidates:<team>, one IntN per slot that has a choice). A
// slot draws from the items matching any of its category's tags, else
// from every eligible candidate-pool item not yet picked (Fallback); a
// slot with nothing left gets no candidate (a small pool, before E19.2).
// Each candidate's targets are previewed with ItemStream, as Sunday's
// Reveal will choose them. No candidate at all is ErrNoCandidates.
func PickCandidates(c *Context, reg *Registry, pool *CategoryPool, team domain.TeamID, known []KnownFor) ([]Candidate, error) {
	r := rng.New(c.Seed).Stream("offseason.candidates:" + string(team))
	picked := map[string]bool{}
	eligible := func(ids []string) []string {
		var out []string
		for _, id := range ids {
			if it, ok := reg.Get(id); ok && !picked[id] && it.Eligible(c, team) {
				out = append(out, id)
			}
		}
		return out
	}
	var out []Candidate
	for i, k := range known {
		cat, ok := pool.Get(k.CategoryID)
		if !ok {
			return nil, fmt.Errorf("offseason: team %s: unknown category %q", team, k.CategoryID)
		}
		list, fallback := eligible(reg.WithAnyTag(PoolCandidate, cat.Tags)), false
		if len(list) == 0 {
			list, fallback = eligible(reg.Pool(PoolCandidate)), true
		}
		if len(list) == 0 {
			continue
		}
		id := list[r.IntN(len(list))]
		it, _ := reg.Get(id)
		targets, err := it.ChooseTargets(c, team, ItemStream(c.Seed, team, id))
		if err != nil {
			return nil, fmt.Errorf("offseason: team %s: item %s was eligible but chose no target: %w", team, id, err)
		}
		picked[id] = true
		out = append(out, Candidate{Slot: i + 1, CategoryID: k.CategoryID, CategoryRank: k.Rank, ItemID: id, Targets: targets, Fallback: fallback})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: team %s", ErrNoCandidates, team)
	}
	return out, nil
}

// RunAudit is the whole Saturday computation: draw the categories (none
// from last, last week's IDs), rank every team in each, then for each team
// in final-rank order its known-for categories and (unless hopperCalls
// says the Hopper takes it; nil: never) its candidates. It never changes
// c.League.
func RunAudit(c *Context, pool *CategoryPool, reg *Registry, last []string, hopperCalls func(domain.TeamID) bool) (Audit, error) {
	drawn, err := DrawCategories(pool, c.Stats, last, c.Seed)
	if err != nil {
		return Audit{}, err
	}
	var a Audit
	for i, cat := range drawn {
		a.Categories = append(a.Categories, AuditCategory{Category: cat, DrawOrder: i + 1, Ranks: Rank(cat, c.Stats, c.Seed)})
	}
	teams := slices.Clone(c.League.Teams)
	slices.SortStableFunc(teams, func(x, y *Team) int {
		rx, ry := x.FinalRank, y.FinalRank
		if rx == 0 {
			rx = len(teams) + 1 // unranked last, by ID
		}
		if ry == 0 {
			ry = len(teams) + 1
		}
		return cmp.Compare(rx, ry)
	})
	for _, t := range teams {
		at := AuditTeam{TeamID: t.ID, KnownFor: PickKnownFor(t.ID, a.Categories, c.Seed)}
		if hopperCalls != nil && hopperCalls(t.ID) {
			at.HopperCalls = true
		} else if at.Candidates, err = PickCandidates(c, reg, pool, t.ID, at.KnownFor); err != nil {
			return Audit{}, err
		}
		a.Teams = append(a.Teams, at)
	}
	return a, nil
}
