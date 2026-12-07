package offseason_test

import (
	"math/rand/v2"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

// settleItem is a fake Settlement: it raises the plaintiff's leadoff
// batter's attr by 1 and records the defendant it saw.
type settleItem struct {
	*fakeItem
	sawDefendant []domain.TeamID
}

func newSettle(id string, attr domain.AttrID) *settleItem {
	f := newFake(id, attr)
	f.M.Pool = offseason.PoolSettlement
	return &settleItem{fakeItem: f}
}

func (s *settleItem) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	s.sawDefendant = append(s.sawDefendant, c.Defendant)
	return s.fakeItem.Apply(c, team, t)
}

func TestSettlementStep(t *testing.T) {
	c := offseasontest.Context(t, 11, 6)
	a, b := newSettle("s_a", domain.Contact), newSettle("s_b", domain.Power)
	never := newSettle("s_never", domain.Speed)
	never.never = true
	reg := offseason.NewRegistryOf(newFake("a", domain.Eye), a, b, never)
	step := &offseason.SettlementStep{Items: reg, Upheld: map[domain.TeamID]offseason.Grievance{
		"T03": {Plaintiff: "T03", Defendant: "T04", Stakes: "the good stapler"},
		"T05": {Plaintiff: "T05", Defendant: "T06", Stakes: "naming rights to Tuesday"},
		"T01": {Plaintiff: "T01", Defendant: "T02", Stakes: "the parking space"},
	}}
	res, err := offseason.Reveal(c, reg, candidates(c, []string{"a"}, "T01"),
		offseason.Steps{Settlement: step, Hopper: fakeHopper{}})
	if err != nil {
		t.Fatal(err)
	}

	settled := map[domain.TeamID][]offseason.Change{}
	for _, ch := range res.Changes {
		if ch.Source == offseason.SourceSettlement {
			settled[ch.TeamID] = append(settled[ch.TeamID], ch)
		}
	}
	if got := slices.Sorted(func(yield func(domain.TeamID) bool) {
		for id := range settled {
			if !yield(id) {
				return
			}
		}
	}); !slices.Equal(got, []domain.TeamID{"T01", "T03", "T05"}) {
		t.Fatalf("settlement rows for %v, want the three upheld plaintiffs", got)
	}
	for _, team := range []domain.TeamID{"T03", "T05"} {
		chs := settled[team]
		g := step.Upheld[team]
		if len(chs) != 1 {
			t.Fatalf("%s: %d settlement changes, want 1", team, len(chs))
		}
		ch := chs[0]
		// The drawn item is uniform over the eligible ones (s_never isn't).
		r := rng.New(c.Seed).Stream("offseason.settlement:" + string(team))
		want := []string{"s_a", "s_b"}[r.IntN(2)]
		if ch.ItemID != want || ch.Kind == offseason.ChangeSettlementSkipped {
			t.Errorf("%s: settlement %s (%s), want %s", team, ch.ItemID, ch.Kind, want)
		}
		if ch.Targets.Params[offseason.ParamStakes] != g.Stakes || ch.Targets.Params[offseason.ParamDefendant] != string(g.Defendant) {
			t.Errorf("%s: params %v", team, ch.Targets.Params)
		}
	}
	for _, it := range []*settleItem{a, b} {
		for _, d := range it.sawDefendant {
			if d != "T04" && d != "T06" {
				t.Errorf("%s applied with defendant %q", it.M.ID, d)
			}
		}
	}
	if c.Defendant != "" || c.Items != nil {
		t.Errorf("context left with defendant %q, items %v", c.Defendant, c.Items)
	}

	// The Hoppered champion's verdict stands: a skipped row, no Settlement.
	sk := settled["T01"]
	if len(sk) != 1 || sk[0].Kind != offseason.ChangeSettlementSkipped || sk[0].ItemID != "" ||
		sk[0].Targets.Params[offseason.ParamReason] != "hopper" || sk[0].OtherTeamID != "T02" ||
		sk[0].Targets.Params[offseason.ParamStakes] != "the parking space" {
		t.Errorf("champion's settlement rows %+v, want one hopper skip", sk)
	}
}

func TestSettlementFallsBackInIDOrder(t *testing.T) {
	// Both drawable items are eligible but only s_b can apply: whichever is
	// drawn, the plaintiff gets s_b.
	a, b := newSettle("s_a", domain.Contact), newSettle("s_b", domain.Power)
	a.fail = offseason.ErrNoTarget
	reg := offseason.NewRegistryOf(a, b)
	step := &offseason.SettlementStep{Items: reg, Upheld: map[domain.TeamID]offseason.Grievance{
		"T02": {Plaintiff: "T02", Defendant: "T03", Stakes: "the corner office"},
	}}
	for seed := range uint64(20) {
		c := offseasontest.Context(t, 11, 4) // fresh: each apply raises the same batter
		r := rand.New(rand.NewPCG(seed, 1))
		chs, err := step.Apply(c, "T02", r)
		if err != nil {
			t.Fatal(err)
		}
		if len(chs) != 1 || chs[0].ItemID != "s_b" {
			t.Fatalf("seed %d: %+v, want s_b", seed, chs)
		}
	}
	if chs, _ := step.Apply(offseasontest.Context(t, 11, 4), "T01", rand.New(rand.NewPCG(1, 1))); chs != nil {
		t.Errorf("a team with no upheld Grievance got %+v", chs)
	}
}
