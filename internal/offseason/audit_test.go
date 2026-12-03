package offseason_test

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// tagItem is a test code item: always eligible (unless ineligible), its
// preview names itself.
type tagItem struct {
	offseason.Base
	ineligible bool
}

// Eligible: never for a broken one; for team "lonely" only two items; for
// team "nobody" none.
func (t tagItem) Eligible(_ *offseason.Context, team domain.TeamID) bool {
	switch team {
	case "lonely":
		return t.M.ID == "glove_blessing" || t.M.ID == "hover_hog_tune_up"
	case "nobody":
		return false
	}
	return !t.ineligible
}
func (t tagItem) ChooseTargets(*offseason.Context, domain.TeamID, *rand.Rand) (offseason.Targets, error) {
	return offseason.Targets{Params: map[string]any{"item": t.M.ID}}, nil
}
func (tagItem) Apply(*offseason.Context, domain.TeamID, offseason.Targets) ([]offseason.Change, error) {
	return nil, offseason.ErrNoTarget
}

func registerTagItem(id string, ineligible bool, tags ...string) {
	m := testMeta(id)
	m.Tags = tags
	offseason.Register(tagItem{offseason.Base{M: m}, ineligible})
}

// The worked example's pool (E19.2-E19.5 names, test stand-ins).
func init() {
	for id, tags := range map[string][]string{
		"framing_seminar": {"defense"}, "glove_blessing": {"defense"}, "glove_relic": {"defense"}, "position_swap": {"defense", "team"},
		"commuter_rail_pass": {"speed"}, "hover_hog_tune_up": {"speed"}, "signature_move": {"speed", "contact"}, "sugar_water_sponsorship": {"speed"},
		"batting_cage_arcade_pass": {"contact"}, "batting_order_rewrite": {"eye"}, "night_shift_bulbs": {"contact", "eye"},
		"remedial_batting_clinic": {"contact", "underdog"}, "switch_hitting_course": {"contact"},
		"a_broken_one": {"speed"},
	} {
		registerTagItem(id, id == "a_broken_one", tags...)
	}
}

// workedExampleSeed gives the story's draws: the knownfor hashes order the
// rank-4 tie triples, foul balls, sacrifice flies, and the candidate
// stream draws 1 of 4, 1 of 4, 2 of 6.
const workedExampleSeed = 1613

func TestAuditWorkedExample(t *testing.T) {
	pool := repoPool(t)
	reg, err := offseason.NewRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	const scrubbers = domain.TeamID("sanitron-scrubbers")
	var cats []offseason.AuditCategory
	for i, x := range []struct {
		id   string
		rank int
	}{{"most_home_runs", 17}, {"most_errors", 2}, {"fewest_walks_allowed", 11}, {"most_foul_balls", 4},
		{"most_triples", 4}, {"most_left_on_base", 9}, {"longest_win_streak", 15}, {"most_sacrifice_flies", 4}} {
		c, ok := pool.Get(x.id)
		if !ok {
			t.Fatal(x.id)
		}
		cats = append(cats, offseason.AuditCategory{Category: c, DrawOrder: i + 1, Ranks: []offseason.Ranked{{TeamID: scrubbers, Rank: x.rank}}})
	}
	known := offseason.PickKnownFor(scrubbers, cats, workedExampleSeed)
	want := []offseason.KnownFor{{"most_errors", 2}, {"most_triples", 4}, {"most_foul_balls", 4}}
	if !slices.Equal(known, want) {
		t.Fatalf("known for %v, want %v", known, want)
	}
	c := &offseason.Context{Seed: workedExampleSeed}
	got, err := offseason.PickCandidates(c, reg, pool, scrubbers, known)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for i, cand := range got {
		ids = append(ids, cand.ItemID)
		if cand.Slot != i+1 || cand.CategoryID != want[i].CategoryID || cand.Fallback || cand.Targets.Params["item"] != cand.ItemID {
			t.Errorf("candidate %+v", cand)
		}
	}
	if !slices.Equal(ids, []string{"glove_blessing", "hover_hog_tune_up", "night_shift_bulbs"}) {
		t.Errorf("candidates %v", ids)
	}
	// Same seed, same draw.
	again, _ := offseason.PickCandidates(c, reg, pool, scrubbers, known)
	if !slices.EqualFunc(got, again, func(a, b offseason.Candidate) bool { return a.ItemID == b.ItemID }) {
		t.Error("not deterministic")
	}
}

// A slot whose tags match nothing eligible falls back to the whole pool;
// with too few items a team gets fewer candidates, and with none it's an
// error naming the team.
func TestCandidateFallbackAndShortPool(t *testing.T) {
	pool := repoPool(t)
	reg, _ := offseason.NewRegistry(nil)
	c := &offseason.Context{Seed: 5}
	// most_ability_triggers has tags oddity and gear: no test item has
	// either (but "x", which is ineligible), so it falls back.
	got, err := offseason.PickCandidates(c, reg, pool, "t1", []offseason.KnownFor{{"most_ability_triggers", 1}, {"most_triples", 2}, {"most_errors", 3}})
	if err != nil || len(got) != 3 || !got[0].Fallback || got[1].Fallback {
		t.Fatalf("%+v %v", got, err)
	}
	for _, cand := range got {
		if cand.ItemID == "a_broken_one" || cand.ItemID == "x" {
			t.Errorf("drew an ineligible item: %s", cand.ItemID)
		}
	}
	if got[0].ItemID == got[1].ItemID || got[1].ItemID == got[2].ItemID || got[0].ItemID == got[2].ItemID {
		t.Errorf("repeated: %+v", got)
	}

	// Two eligible items: two candidates (slots 1 and 2; slot 3 has
	// nothing left). None: an error naming the team.
	three := []offseason.KnownFor{{"most_triples", 1}, {"most_errors", 2}, {"most_walks", 3}}
	got, err = offseason.PickCandidates(c, reg, pool, "lonely", three)
	if err != nil || len(got) != 2 || got[0].ItemID != "hover_hog_tune_up" || got[1].ItemID != "glove_blessing" {
		t.Fatalf("short pool: %+v %v", got, err)
	}
	if _, err := offseason.PickCandidates(c, reg, pool, "nobody", three); !errors.Is(err, offseason.ErrNoCandidates) || !strings.Contains(err.Error(), "team nobody") {
		t.Errorf("empty pool: %v", err)
	}
}
