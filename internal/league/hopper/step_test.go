package hopper_test

import (
	"math/rand/v2"
	"slices"
	"testing"

	"baseball-sim/internal/abilities"
	_ "baseball-sim/internal/abilities/code"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/league/hopper"
	"baseball-sim/internal/offseason"
	_ "baseball-sim/internal/offseason/items" // code items for the Reveal test
	"baseball-sim/internal/offseason/offseasontest"
)

// withGear gives c the minimal test gear catalog and one bat to each of
// the team's first two batters.
func withGear(t *testing.T, c *offseason.Context, team domain.TeamID) []*gear.Piece {
	t.Helper()
	sc, err := simcfg.Load("../../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	acat, err := abilities.LoadDir("../../../content/abilities", abilities.Options{Params: abilities.ParamKeys(sc.Params)})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := abilities.NewRegistry(acat)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := gear.LoadDir("../../gear/testdata/minimal", gear.Options{Abilities: reg})
	if err != nil {
		t.Fatal(err)
	}
	c.League.Gear = &offseason.GearState{Catalog: cat, Pieces: map[string]*gear.Piece{}, Next: map[string]int{}}
	var out []*gear.Piece
	for i, sl := range c.League.Team(team).Lineup[:2] {
		p, err := gear.Make(cat, "plain_bat", gear.Standard, c.League.Player(sl.PlayerID).Player, i+1, rand.New(rand.NewPCG(1, 2)))
		if err != nil {
			t.Fatal(err)
		}
		p.Holder, p.Source = sl.PlayerID, gear.SourceStarting
		c.League.Gear.Pieces[p.Serial] = &p
		out = append(out, &p)
	}
	return out
}

func TestStep(t *testing.T) {
	c := offseasontest.Context(t, 5, 6)
	c.SeasonNumber = 9
	pieces := withGear(t, c, "T02")
	before := c.League.Team("T02").Lineup
	pool := []hopper.PoolEntry{entry("p_old_p", domain.PosP, 3), entry("p_old_lf", domain.PosLF, 3)}
	step := &hopper.Step{Crowns: map[domain.TeamID]int{"T01": 2, "T02": 3}, Pool: pool, ReturnChance: 1, Gen: fakeGen}
	teams := step.Hoppered(c)
	if !slices.Equal(teams, []domain.TeamID{"T02"}) {
		t.Fatalf("hoppered %v", teams)
	}
	changes, err := step.Apply(c, teams, nil)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []offseason.ChangeKind
	for _, ch := range changes {
		kinds = append(kinds, ch.Kind)
		if ch.TeamID != "T02" {
			t.Errorf("%s row with team %q", ch.Kind, ch.TeamID)
		}
	}
	want := []offseason.ChangeKind{offseason.ChangeHopperReset}
	for range 9 {
		want = append(want, offseason.ChangeHopperOut)
	}
	want = append(want, offseason.ChangeGear, offseason.ChangeGear)
	for range 9 {
		want = append(want, offseason.ChangeHopperIn)
	}
	if !slices.Equal(kinds, want) {
		t.Fatalf("kinds %v", kinds)
	}

	tm := c.League.Team("T02")
	returns := 0
	for i, sl := range tm.Lineup {
		if sl.Position != before[i].Position || sl.PlayerID == before[i].PlayerID {
			t.Errorf("slot %d: %+v, was %+v", i+1, sl, before[i])
		}
		p := c.League.Player(sl.PlayerID)
		if p == nil || p.TeamID != "T02" || !p.Dirty || !slices.Contains(tm.Roster, sl.PlayerID) {
			t.Errorf("arrival %s: %+v", sl.PlayerID, p)
		}
		if sl.PlayerID == "p_old_p" || sl.PlayerID == "p_old_lf" {
			returns++
		}
		in := changes[len(changes)-9+i]
		src := in.After.Extra["source"]
		if (src == "pool") != (sl.PlayerID == "p_old_p" || sl.PlayerID == "p_old_lf") || in.After.Extra["order"] != i+1 {
			t.Errorf("hopper_in %d: %+v", i+1, in.After.Extra)
		}
		if src == "pool" && (in.After.Extra["lastTeamId"] != "omnidyne-ironclads" || in.After.Extra["lastSeasonNumber"] != 3) {
			t.Errorf("returning row %+v", in.After.Extra)
		}
	}
	if returns != 2 || !tm.Dirty || !tm.RosterChanged {
		t.Errorf("%d returns, dirty %v, roster changed %v", returns, tm.Dirty, tm.RosterChanged)
	}
	for _, sl := range before {
		if p := c.League.Player(sl.PlayerID); p.TeamID != "" {
			t.Errorf("departed %s still on %s", sl.PlayerID, p.TeamID)
		}
	}
	for _, p := range pieces {
		if p.Holder != "" || p.Source != hopper.SourceHopper {
			t.Errorf("piece %+v still held", p)
		}
	}
	if len(c.League.Gear.Log) != 2 || c.League.Gear.Log[0].Event.Kind != gear.EventLost {
		t.Errorf("gear log %+v", c.League.Gear.Log)
	}
	reset := changes[0]
	if reset.Before.Extra["crowns"] != 3 || reset.After.Extra["crowns"] != 0 || len(reset.After.Extra["players"].([]any)) != 9 {
		t.Errorf("reset row %+v", reset)
	}
	if err := c.League.Validate(c.Caps); err != nil {
		t.Fatal(err)
	}
}

// The step through E19.6's Reveal: the Hoppered team gets no item, its rows
// come last with Source hopper and reveal order n + 1, and a Talent
// Subpoena that copied from it earlier in the Reveal still applies.
func TestStepInTheReveal(t *testing.T) {
	c := offseasontest.Context(t, 6, 6)
	c.SeasonNumber = 4
	reg, err := offseason.NewRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get("talent_subpoena"); !ok {
		t.Fatal("talent_subpoena isn't registered")
	}
	step := &hopper.Step{Crowns: map[domain.TeamID]int{"T01": 3}, ReturnChance: 0.05, Gen: fakeGen}
	var cands []offseason.TeamCandidates
	for _, tm := range c.League.Teams {
		tc := offseason.TeamCandidates{TeamID: tm.ID}
		if tm.ID != "T01" {
			tc.Candidates = []offseason.Candidate{{Slot: 1, ItemID: "talent_subpoena"}}
		}
		cands = append(cands, tc)
	}
	res, err := offseason.Reveal(c, reg, cands, offseason.Steps{Hopper: step})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range res.Draws {
		if (d.TeamID == "T01") != d.Hoppered || d.Hoppered && d.ItemID != "" {
			t.Errorf("draw %+v", d)
		}
	}
	copied := 0
	for _, ch := range res.Changes {
		if ch.ItemID == "talent_subpoena" && ch.OtherTeamID == "T01" {
			copied++
		}
	}
	if copied == 0 {
		t.Error("no Talent Subpoena copied from the champion before its reset")
	}
	last := res.Changes[len(res.Changes)-1]
	if last.Kind != offseason.ChangeHopperIn || last.Source != offseason.SourceHopper || last.RevealOrder != len(c.League.Teams)+1 {
		t.Errorf("last change %+v", last)
	}
}
