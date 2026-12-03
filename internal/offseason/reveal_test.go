package offseason_test

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

// fakeItem raises its attribute by 1 for the team's leadoff batter; it is
// ineligible when never is set, and Apply returns fail when set.
type fakeItem struct {
	offseason.Base
	attr  domain.AttrID
	never bool
	fail  error
}

func newFake(id string, attr domain.AttrID) *fakeItem {
	return &fakeItem{Base: offseason.Base{M: offseason.Meta{ID: id, Name: id, Description: "test", Kind: offseason.KindUpgrade,
		Pool: offseason.PoolCandidate, Tags: []string{"power"}, Faction: "Glamwave", Origin: "test", Version: 1}}, attr: attr}
}

func (f *fakeItem) Eligible(c *offseason.Context, team domain.TeamID) bool { return !f.never }

func (f *fakeItem) ChooseTargets(c *offseason.Context, team domain.TeamID, _ *rand.Rand) (offseason.Targets, error) {
	if f.never {
		return offseason.Targets{}, offseason.ErrNoTarget
	}
	return offseason.Targets{Players: c.Members(team, offseason.AmongAll)[:1]}, nil
}

func (f *fakeItem) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	ch, ok := c.Raise(t.Players[0], []offseason.AttrAdd{{Attr: f.attr, Amount: 1}})
	if !ok {
		return nil, offseason.ErrNoTarget
	}
	return []offseason.Change{ch}, nil
}

// fakeStep gives every team (or only those in only) one lineup-free
// attribute change, from its own stream.
type fakeStep struct {
	name string
	src  offseason.Source
	seen []domain.TeamID
}

func (s *fakeStep) Name() string { return s.name }

func (s *fakeStep) Apply(c *offseason.Context, team domain.TeamID, r *rand.Rand) ([]offseason.Change, error) {
	s.seen = append(s.seen, team)
	id := c.Members(team, offseason.AmongAll)[1+r.IntN(8)]
	ch, ok := c.Raise(id, []offseason.AttrAdd{{Attr: domain.Eye, Amount: 1}})
	if !ok {
		return nil, nil
	}
	ch.Source, ch.ItemID = s.src, s.name
	return []offseason.Change{ch}, nil
}

// fakeHopper hoppers the champion and writes one change for it.
type fakeHopper struct{}

func (fakeHopper) Hoppered(c *offseason.Context) []domain.TeamID {
	for _, t := range c.League.Teams {
		if t.FinalRank == 1 {
			return []domain.TeamID{t.ID}
		}
	}
	return nil
}

func (fakeHopper) Apply(c *offseason.Context, teams []domain.TeamID, r *rand.Rand) ([]offseason.Change, error) {
	var out []offseason.Change
	for _, team := range teams {
		out = append(out, offseason.Change{TeamID: team, Kind: offseason.ChangeNone})
	}
	return out, nil
}

// candidates gives every team the same items in slots 1.., none for skip.
func candidates(c *offseason.Context, ids []string, skip ...domain.TeamID) []offseason.TeamCandidates {
	var out []offseason.TeamCandidates
	for _, t := range c.League.Teams {
		tc := offseason.TeamCandidates{TeamID: t.ID}
		if !slices.Contains(skip, t.ID) {
			for i, id := range ids {
				tc.Candidates = append(tc.Candidates, offseason.Candidate{Slot: i + 1, ItemID: id})
			}
		}
		out = append(out, tc)
	}
	return out
}

func TestRevealOrderAndBlocks(t *testing.T) {
	c := offseasontest.Context(t, 11, 6)
	reg := offseason.NewRegistryOf(newFake("a", domain.Contact), newFake("b", domain.Power), newFake("c", domain.Speed))
	settle := &fakeStep{name: "settle", src: offseason.SourceSettlement}
	ability := &fakeStep{name: "ability", src: offseason.SourceTeamAbility}
	res, err := offseason.Reveal(c, reg, candidates(c, []string{"a", "b", "c"}), offseason.Steps{Settlement: settle, TeamAbility: ability})
	if err != nil {
		t.Fatal(err)
	}
	var order []domain.TeamID
	for i, d := range res.Draws {
		order = append(order, d.TeamID)
		if d.RevealOrder != i+1 || d.FinalRank != 6-i {
			t.Errorf("draw %d: %+v", i, d)
		}
		want := []string{"a", "b", "c"}[offseason.DrawStream(c.Seed, d.TeamID).IntN(3)]
		if d.ItemID != want || d.AppliedID != want || d.Slot != slices.Index([]string{"a", "b", "c"}, want)+1 {
			t.Errorf("%s: drew %s (slot %d), applied %s; want %s", d.TeamID, d.ItemID, d.Slot, d.AppliedID, want)
		}
	}
	if want := []domain.TeamID{"T06", "T05", "T04", "T03", "T02", "T01"}; !slices.Equal(order, want) {
		t.Errorf("reveal order %v, want %v", order, want)
	}
	// Each block: the item, then the Settlement, then the team ability.
	var sources []offseason.Source
	for i, ch := range res.Changes {
		if ch.Seq != i+1 {
			t.Errorf("change %d: seq %d", i, ch.Seq)
		}
		if ch.RevealOrder < 1 || ch.RevealOrder > 6 || ch.TeamID != order[ch.RevealOrder-1] {
			t.Errorf("change %d: reveal order %d, team %s", ch.Seq, ch.RevealOrder, ch.TeamID)
		}
		if i == 0 || res.Changes[i-1].RevealOrder != ch.RevealOrder {
			sources = nil
		}
		sources = append(sources, ch.Source)
		if len(sources) == 3 && !slices.Equal(sources, []offseason.Source{offseason.SourceItem, offseason.SourceSettlement, offseason.SourceTeamAbility}) {
			t.Errorf("block %d: sources %v", ch.RevealOrder, sources)
		}
	}
	if len(res.Changes) != 18 {
		t.Errorf("%d changes, want 18 (3 per team)", len(res.Changes))
	}
	if !slices.Equal(settle.seen, order) || !slices.Equal(ability.seen, order) {
		t.Errorf("steps saw %v and %v, want %v", settle.seen, ability.seen, order)
	}
}

func TestRevealHopperSkipsItemAndSettlement(t *testing.T) {
	c := offseasontest.Context(t, 11, 6)
	reg := offseason.NewRegistryOf(newFake("a", domain.Contact))
	settle := &fakeStep{name: "settle", src: offseason.SourceSettlement}
	ability := &fakeStep{name: "ability", src: offseason.SourceTeamAbility}
	res, err := offseason.Reveal(c, reg, candidates(c, []string{"a"}, "T01"),
		offseason.Steps{Settlement: settle, TeamAbility: ability, Hopper: fakeHopper{}})
	if err != nil {
		t.Fatal(err)
	}
	champ := res.Draws[5]
	if champ.TeamID != "T01" || !champ.Hoppered || champ.Slot != 0 || champ.ItemID != "" || champ.AppliedID != "" {
		t.Errorf("champion's draw %+v", champ)
	}
	if slices.Contains(settle.seen, "T01") {
		t.Error("the Hoppered champion got a Settlement")
	}
	if !slices.Contains(ability.seen, "T01") {
		t.Error("the Hoppered champion's team ability step didn't run")
	}
	for _, ch := range res.Changes {
		if ch.TeamID == "T01" && (ch.Source == offseason.SourceItem || ch.Source == offseason.SourceSettlement) {
			t.Errorf("champion has a %s change", ch.Source)
		}
	}
	last := res.Changes[len(res.Changes)-1]
	if last.Source != offseason.SourceHopper || last.RevealOrder != 7 || last.TeamID != "T01" || last.Seq != len(res.Changes) {
		t.Errorf("last change %+v, want the Hopper's at reveal order 7", last)
	}
}

func TestRevealFallbackAndNone(t *testing.T) {
	c := offseasontest.Context(t, 11, 4)
	never := newFake("never", domain.Contact)
	never.never = true
	reg := offseason.NewRegistryOf(never, newFake("b", domain.Power))
	// Every team draws from [never, b]: whoever draws never falls back to b.
	res, err := offseason.Reveal(c, reg, candidates(c, []string{"never", "b"}), offseason.Steps{})
	if err != nil {
		t.Fatal(err)
	}
	fallbacks := 0
	for _, d := range res.Draws {
		if d.AppliedID != "b" {
			t.Errorf("%s applied %q, want b", d.TeamID, d.AppliedID)
		}
		if d.ItemID == "never" {
			fallbacks++
			if !d.Fallback() {
				t.Errorf("%s: Fallback() false", d.TeamID)
			}
		}
	}
	if fallbacks == 0 {
		t.Error("no team drew the ineligible item: pick another seed")
	}
	for _, ch := range res.Changes {
		if ch.ItemID != "b" || ch.Kind != offseason.ChangeAttributes {
			t.Errorf("change %+v, want b's", ch)
		}
	}

	// Nothing applies: one none row for the drawn item.
	c = offseasontest.Context(t, 11, 4)
	res, err = offseason.Reveal(c, offseason.NewRegistryOf(never), candidates(c, []string{"never"}), offseason.Steps{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Changes) != 4 {
		t.Fatalf("%d changes, want one none row per team", len(res.Changes))
	}
	for i, ch := range res.Changes {
		if ch.Kind != offseason.ChangeNone || ch.ItemID != "never" || ch.Source != offseason.SourceItem || ch.TeamID != res.Draws[i].TeamID {
			t.Errorf("change %+v", ch)
		}
		if res.Draws[i].AppliedID != "" || res.Draws[i].ItemID != "never" {
			t.Errorf("draw %+v", res.Draws[i])
		}
	}
}

// An item returning ErrNoTarget after changing the league is rolled back.
type halfItem struct{ *fakeItem }

func (h halfItem) Apply(c *offseason.Context, team domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	c.Raise(t.Players[0], []offseason.AttrAdd{{Attr: domain.Contact, Amount: 3}})
	return nil, offseason.ErrNoTarget
}

func TestRevealRollsBackAHalfApply(t *testing.T) {
	c := offseasontest.Context(t, 11, 2)
	before := c.League.Clone()
	_, err := offseason.Reveal(c, offseason.NewRegistryOf(halfItem{newFake("half", domain.Contact)}), candidates(c, []string{"half"}), offseason.Steps{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, c.League) {
		t.Error("the league changed after ErrNoTarget")
	}
}

func TestRevealErrors(t *testing.T) {
	boom := errors.New("boom")
	failing := newFake("fail", domain.Contact)
	failing.fail = boom
	cases := []struct {
		name  string
		setup func(c *offseason.Context) ([]offseason.TeamCandidates, *offseason.Registry)
		is    error
	}{
		{"unexpected item error", func(c *offseason.Context) ([]offseason.TeamCandidates, *offseason.Registry) {
			return candidates(c, []string{"fail"}), offseason.NewRegistryOf(failing)
		}, boom},
		{"duplicate rank", func(c *offseason.Context) ([]offseason.TeamCandidates, *offseason.Registry) {
			c.League.Teams[1].FinalRank = 1
			return candidates(c, []string{"a"}), offseason.NewRegistryOf(newFake("a", domain.Contact))
		}, nil},
		{"rank out of range", func(c *offseason.Context) ([]offseason.TeamCandidates, *offseason.Registry) {
			c.League.Teams[0].FinalRank = 0
			return candidates(c, []string{"a"}), offseason.NewRegistryOf(newFake("a", domain.Contact))
		}, nil},
		{"missing team", func(c *offseason.Context) ([]offseason.TeamCandidates, *offseason.Registry) {
			return candidates(c, []string{"a"})[1:], offseason.NewRegistryOf(newFake("a", domain.Contact))
		}, nil},
		{"no candidates, not Hoppered", func(c *offseason.Context) ([]offseason.TeamCandidates, *offseason.Registry) {
			return candidates(c, []string{"a"}, "T02"), offseason.NewRegistryOf(newFake("a", domain.Contact))
		}, nil},
		{"unknown item", func(c *offseason.Context) ([]offseason.TeamCandidates, *offseason.Registry) {
			return candidates(c, []string{"zz"}), offseason.NewRegistryOf(newFake("a", domain.Contact))
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := offseasontest.Context(t, 11, 3)
			cands, reg := tc.setup(c)
			_, err := offseason.Reveal(c, reg, cands, offseason.Steps{})
			if err == nil || (tc.is != nil && !errors.Is(err, tc.is)) {
				t.Errorf("err %v", err)
			}
		})
	}
}

func TestRevealIsDeterministic(t *testing.T) {
	run := func() (offseason.RevealResult, *offseason.League) {
		c := offseasontest.Context(t, 23, 8)
		reg := offseason.NewRegistryOf(newFake("a", domain.Contact), newFake("b", domain.Power), newFake("c", domain.Speed))
		res, err := offseason.Reveal(c, reg, candidates(c, []string{"a", "b", "c"}),
			offseason.Steps{TeamAbility: &fakeStep{name: "ability", src: offseason.SourceTeamAbility}})
		if err != nil {
			t.Fatal(err)
		}
		return res, c.League
	}
	r1, l1 := run()
	r2, l2 := run()
	if !reflect.DeepEqual(r1, r2) || !reflect.DeepEqual(l1, l2) {
		t.Error("two Reveals of the same league differ")
	}
	if len(r1.Draws) != 8 {
		t.Fatalf("%d draws, want 8", len(r1.Draws))
	}
}
