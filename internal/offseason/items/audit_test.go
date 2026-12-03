package items_test

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

func repoCategories(t testing.TB) *offseason.CategoryPool {
	t.Helper()
	p, err := offseason.LoadCategories(os.DirFS("../../../content/categories"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The Audit over 100 seeds on a 20-team fixture with the repo's items and
// categories: every team is known for 3 categories (its best ranks) and
// gets distinct, eligible candidates (as many as the pool allows, at most
// 3), each matching a tag of its category unless it was a fallback; and
// RunAudit never changes the league.
func TestRunAuditProperties(t *testing.T) {
	reg, pool := repoRegistry(t), repoCategories(t)
	n := 100
	if testing.Short() {
		n = 20
	}
	for seed := range uint64(n) {
		c := offseasontest.Context(t, seed, 20)
		before, _ := json.Marshal(c.League)
		a, err := offseason.RunAudit(c, pool, reg, nil, nil)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if after, _ := json.Marshal(c.League); !bytes.Equal(before, after) {
			t.Fatalf("seed %d: RunAudit changed the league", seed)
		}
		if len(a.Categories) != offseason.DrawSize || len(a.Teams) != 20 {
			t.Fatalf("seed %d: %d categories, %d teams", seed, len(a.Categories), len(a.Teams))
		}
		ranks := map[string]map[domain.TeamID]int{}
		for _, cat := range a.Categories {
			ranks[cat.ID] = map[domain.TeamID]int{}
			for _, r := range cat.Ranks {
				ranks[cat.ID][r.TeamID] = r.Rank
			}
		}
		for i, at := range a.Teams {
			if team := c.League.Team(at.TeamID); team.FinalRank != i+1 {
				t.Fatalf("seed %d: team %d is %s (rank %d)", seed, i+1, at.TeamID, team.FinalRank)
			}
			if len(at.KnownFor) != offseason.KnownForSize {
				t.Fatalf("seed %d: %s known for %v", seed, at.TeamID, at.KnownFor)
			}
			best := []int{}
			for _, cat := range a.Categories {
				best = append(best, ranks[cat.ID][at.TeamID])
			}
			slices.Sort(best)
			for k, kf := range at.KnownFor {
				if kf.Rank != best[k] || ranks[kf.CategoryID][at.TeamID] != kf.Rank {
					t.Fatalf("seed %d: %s known for %+v, best ranks %v", seed, at.TeamID, at.KnownFor, best)
				}
			}
			if len(at.Candidates) == 0 || len(at.Candidates) > offseason.CandidatesPerTeam {
				t.Fatalf("seed %d: %s has %d candidates", seed, at.TeamID, len(at.Candidates))
			}
			seen := map[string]bool{}
			for _, cand := range at.Candidates {
				it, _ := reg.Get(cand.ItemID)
				cat, _ := pool.Get(cand.CategoryID)
				if seen[cand.ItemID] || !it.Eligible(c, at.TeamID) {
					t.Fatalf("seed %d: %s candidate %+v repeated or ineligible", seed, at.TeamID, cand)
				}
				seen[cand.ItemID] = true
				matches := slices.ContainsFunc(it.Meta().Tags, func(tag string) bool { return slices.Contains(cat.Tags, tag) })
				if !matches && !cand.Fallback {
					t.Fatalf("seed %d: %s candidate %s doesn't match %s's tags and isn't a fallback", seed, at.TeamID, cand.ItemID, cat.ID)
				}
			}
		}
		// The same inputs: the same audit.
		again, _ := offseason.RunAudit(offseasontest.Context(t, seed, 20), pool, reg, nil, nil)
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(again)
		if !bytes.Equal(x, y) {
			t.Fatalf("seed %d: not deterministic", seed)
		}
	}
}

// A team the Hopper calls keeps its known-for categories and gets no
// candidates; no category from last week is drawn again.
func TestRunAuditHopperAndLastWeek(t *testing.T) {
	reg, pool := repoRegistry(t), repoCategories(t)
	c := offseasontest.Context(t, 11, 20)
	first, err := offseason.RunAudit(c, pool, reg, nil, func(team domain.TeamID) bool { return team == "T01" })
	if err != nil {
		t.Fatal(err)
	}
	if at := first.Teams[0]; at.TeamID != "T01" || !at.HopperCalls || len(at.Candidates) != 0 || len(at.KnownFor) != 3 {
		t.Errorf("hoppered champion %+v", at)
	}
	if first.Teams[1].HopperCalls || len(first.Teams[1].Candidates) == 0 {
		t.Errorf("runner-up %+v", first.Teams[1])
	}
	var last []string
	for _, cat := range first.Categories {
		last = append(last, cat.ID)
	}
	second, err := offseason.RunAudit(offseasontest.Context(t, 12, 20), pool, reg, last, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, cat := range second.Categories {
		if slices.Contains(last, cat.ID) {
			t.Errorf("%s drawn two weeks running", cat.ID)
		}
	}
}
