package items_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/items"
	"baseball-sim/internal/offseason/offseasontest"
)

// gearContext is a 6-team fixture league with the repo's abilities and an
// empty gear state.
func gearContext(t *testing.T, seed uint64) (*offseason.Context, *offseason.GearState) {
	t.Helper()
	c := offseasontest.Context(t, seed, 6)
	c.Abilities = fullAbilities(t)
	return c, emptyGear(t, c)
}

func gearItem(t *testing.T, id string) offseason.Item {
	t.Helper()
	it, ok := repoRegistry(t).Get(id)
	if !ok {
		t.Fatalf("%s missing", id)
	}
	return it
}

// lineup is the team's players in batting order.
func lineup(c *offseason.Context, team domain.TeamID) []domain.PlayerID { return c.LineupOrder(team) }

// snap reads a gear change's after state.
func snap(t *testing.T, ch offseason.Change) offseason.GearSnapshot {
	t.Helper()
	s, ok := offseason.ParseGearSnapshot(ch.After)
	if !ok || ch.Kind != offseason.ChangeGear {
		t.Fatalf("not a gear change: %+v", ch)
	}
	return s
}

// logKinds are the gear log's event kinds, in order.
func logKinds(g *offseason.GearState) []string {
	var out []string
	for _, l := range g.Log {
		out = append(out, l.Event.Kind)
	}
	return out
}

func TestGearItemsShip(t *testing.T) {
	r := repoRegistry(t)
	for _, id := range e202 {
		it, ok := r.Get(id)
		if !ok {
			t.Errorf("%s missing", id)
			continue
		}
		m := it.Meta()
		if m.Kind != offseason.KindGear || !slices.Contains(m.Tags, "gear") || m.Origin == "" || m.Faction == "" {
			t.Errorf("%s: %+v", id, m)
		}
	}
	// Without gear loaded, no gear item is ever eligible.
	c := offseasontest.Context(t, 1, 6)
	for _, id := range e202 {
		if gearItem(t, id).Eligible(c, "T06") {
			t.Errorf("%s eligible without gear", id)
		}
	}
}

// The full-slot rule: whichever piece arrives, the stronger is held and
// the weaker goes to the Lost & Found.
func TestGiveGearFullSlot(t *testing.T) {
	c, g := gearContext(t, 1)
	p := lineup(c, "T03")[1]
	std := put(t, c, "gavel_bat", gear.Standard, p)
	custom := put(t, c, "piston_bat", gear.Custom, "")
	changes, err := c.GiveGear(custom, p, gear.EventClaimed, "lost_and_found_claim")
	if err != nil {
		t.Fatal(err)
	}
	if custom.Holder != p || std.Holder != "" || len(changes) != 2 || snap(t, changes[1]).Event != gear.EventLost || changes[1].PlayerID != p {
		t.Fatalf("stronger arrives: %+v %+v %+v", custom, std, changes)
	}
	// The weaker arrives: straight to the Lost & Found.
	changes, err = c.GiveGear(std, p, gear.EventClaimed, "lost_and_found_claim")
	if err != nil {
		t.Fatal(err)
	}
	if custom.Holder != p || std.Holder != "" || len(changes) != 1 {
		t.Fatalf("weaker arrives: %+v %+v %+v", custom, std, changes)
	}
	if got := logKinds(g); !slices.Equal(got, []string{"claimed", "lost", "claimed"}) {
		t.Errorf("log %v", got)
	}
	ev := g.Log[1].Event
	if ev.FromPlayer != p || ev.ToPlayer != "" || ev.FromTeam != "T03" || ev.Source != "lost_and_found_claim" || ev.SeasonNumber != 1 {
		t.Errorf("lost event %+v", ev)
	}
}

func TestEquipmentGrantAndSponsorPrototype(t *testing.T) {
	for _, id := range []string{"equipment_grant", "sponsor_prototype"} {
		t.Run(id, func(t *testing.T) {
			c, g := gearContext(t, 2)
			changes := offseasontest.Apply(t, c, gearItem(t, id), "T04")
			if len(changes) != 1 {
				t.Fatalf("changes %+v", changes)
			}
			s := snap(t, changes[0])
			p := g.Pieces[s.Serial]
			if s.Event != gear.EventMade || !slices.Equal(g.Fresh, []string{s.Serial}) || p.Holder != changes[0].PlayerID ||
				c.League.Player(p.Holder).TeamID != "T04" || p.Source != id || p.AcquiredSeason != 1 || p.CreatedSeason != 1 ||
				len(changes[0].Before.Extra) != 0 || s.HolderTeam != "T04" {
				t.Fatalf("%+v %+v", s, p)
			}
			if id == "sponsor_prototype" && (p.Rarity != gear.Prototype || !c.AbilityUsable(p.Holder, p.Ability)) {
				t.Errorf("prototype %+v", p)
			}
			if got := logKinds(g); !slices.Equal(got, []string{"made"}) {
				t.Errorf("log %v", got)
			}
		})
	}
}

// The Workshop's worked example (E20.2): Gavel Bat #0117 and Memory-Foam
// Mitt #0009 become a Custom Gavel Bat, Contact +3 and Hands +3, named
// "Hot Sauce's Encore Bat"; the mitt melts into gavel-bat-0117. Seed 194
// is the first whose T02 name stream draws word 52 (Encore).
func TestWorkshopWorkedExample(t *testing.T) {
	c, g := gearContext(t, 194)
	ps := lineup(c, "T02")
	hot := c.League.Player(ps[0])
	hot.Nickname = "Hot Sauce"
	g.Next["gavel_bat"], g.Next["memory_foam_mitt"] = 117, 9
	a := put(t, c, "gavel_bat", gear.Standard, ps[0])
	b := put(t, c, "memory_foam_mitt", gear.Standard, ps[3])
	changes := offseasontest.Apply(t, c, gearItem(t, "the_workshop"), "T02")
	if len(changes) != 2 {
		t.Fatalf("changes %+v", changes)
	}
	if a.Serial != "gavel-bat-0117" || a.Rarity != gear.Custom || a.Name != "Hot Sauce's Encore Bat" || a.Holder != ps[0] ||
		!maps.Equal(a.Bonuses, map[string]int{"Contact": 3, "Hands": 3}) || a.MadeFor != ps[0] || a.TypeID != "gavel_bat" || a.Slot != gear.SlotBat {
		t.Errorf("crafted %+v", a)
	}
	if b.RetiredInto != "gavel-bat-0117" || b.Holder != "" {
		t.Errorf("melted %+v", b)
	}
	if s := snap(t, changes[0]); s.Event != gear.EventCrafted || s.Serial != a.Serial {
		t.Errorf("first change %+v", s)
	}
	if s := snap(t, changes[1]); s.Event != gear.EventMelted || s.RetiredInto != a.Serial || changes[1].PlayerID != ps[3] {
		t.Errorf("second change %+v", s)
	}
	if got := logKinds(g); !slices.Equal(got, []string{"crafted", "melted"}) {
		t.Errorf("log %v", got)
	}
	checkGear(t, c)
}

func TestCraftBonuses(t *testing.T) {
	cases := []struct {
		name  string
		a, b  map[string]int
		r     gear.Rarity
		extra string
		want  map[string]int
	}{
		{"worked example", map[string]int{"Contact": 3}, map[string]int{"Hands": 3}, gear.Custom, "Eye", map[string]int{"Contact": 3, "Hands": 3}},
		{"same attribute gets the upgrade attr", map[string]int{"Power": 3}, map[string]int{"Power": 4}, gear.Custom, "Gap", map[string]int{"Power": 4, "Gap": 2}},
		{"over 7 lowers the smaller", map[string]int{"Power": 4, "Gap": 2}, map[string]int{"Hands": 4, "Reaction": 2}, gear.Prototype, "", map[string]int{"Hands": 4, "Power": 3}},
		{"under 5 raises the larger", map[string]int{"Speed": 3}, map[string]int{"Speed": 2}, gear.Prototype, "", map[string]int{"Speed": 5}},
		{"max per attribute", map[string]int{"Contact": 4, "Eye": 2}, map[string]int{"Contact": 3, "Eye": 3}, gear.Prototype, "", map[string]int{"Contact": 4, "Eye": 3}},
	}
	for _, c := range cases {
		if got := items.CraftBonuses(c.a, c.b, c.r, c.extra); !maps.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestWorkshopFallsBackToAGrant(t *testing.T) {
	c, g := gearContext(t, 3)
	put(t, c, "gavel_bat", gear.Standard, lineup(c, "T05")[0])
	it := gearItem(t, "the_workshop")
	if !it.Eligible(c, "T05") {
		t.Fatal("ineligible with one piece")
	}
	changes := offseasontest.Apply(t, c, it, "T05")
	if len(changes) == 0 || snap(t, changes[0]).Event != gear.EventMade || changes[0].After.Extra["fallback"] != "equipment_grant" || len(g.Fresh) != 1 {
		t.Fatalf("changes %+v", changes)
	}
}

func TestCustomFitting(t *testing.T) {
	c, g := gearContext(t, 4)
	it := gearItem(t, "custom_fitting")
	ps := lineup(c, "T03")
	put(t, c, "chain_wrapped_bat", gear.Prototype, ps[0])
	if it.Eligible(c, "T03") {
		t.Error("eligible with only Prototypes")
	}
	glove := put(t, c, "magnet_mitt", gear.Standard, ps[2])
	changes := offseasontest.Apply(t, c, it, "T03")
	if len(changes) != 1 || glove.Rarity != gear.Custom || !maps.Equal(glove.Bonuses, map[string]int{"Hands": 4, "ArmStrength": 2}) ||
		snap(t, changes[0]).Event != gear.EventUpgraded || glove.Source != "custom_fitting" || glove.Holder != ps[2] {
		t.Fatalf("%+v %+v", glove, changes)
	}
	if got := logKinds(g); !slices.Equal(got, []string{"upgraded"}) {
		t.Errorf("log %v", got)
	}
}

func TestLostAndFoundClaim(t *testing.T) {
	c, _ := gearContext(t, 5)
	it := gearItem(t, "lost_and_found_claim")
	if it.Eligible(c, "T04") {
		t.Error("eligible with an empty Lost & Found")
	}
	piece := put(t, c, "living_glove", gear.Custom, "")
	changes := offseasontest.Apply(t, c, it, "T04")
	if len(changes) != 1 || piece.Holder == "" || c.League.Player(piece.Holder).TeamID != "T04" || snap(t, changes[0]).Event != gear.EventClaimed {
		t.Fatalf("%+v %+v", piece, changes)
	}
	// The weakest holder in the slot: everyone else on the team has a glove.
	c, _ = gearContext(t, 5)
	ps := lineup(c, "T04")
	for _, p := range ps[1:] {
		put(t, c, "memory_foam_mitt", gear.Standard, p)
	}
	piece = put(t, c, "living_glove", gear.Custom, "")
	offseasontest.Apply(t, c, it, "T04")
	if piece.Holder != ps[0] {
		t.Errorf("claimed by %s, want the empty-handed %s", piece.Holder, ps[0])
	}
}

func TestHeistAndRepossession(t *testing.T) {
	c, _ := gearContext(t, 6)
	heist, repo := gearItem(t, "the_heist"), gearItem(t, "repossession")
	victim := put(t, c, "hover_cleats", gear.Custom, lineup(c, "T02")[4])
	name := victim.Name
	if heist.Eligible(c, "T01") {
		t.Error("the Heist eligible for the champion")
	}
	if repo.Eligible(c, "T01") {
		t.Error("Repossession eligible for the division leader")
	}
	changes := offseasontest.Apply(t, c, heist, "T05")
	if len(changes) != 1 || c.League.Player(victim.Holder).TeamID != "T05" || changes[0].OtherTeamID != "T02" ||
		snap(t, changes[0]).Event != gear.EventStolen || victim.Name != name {
		t.Fatalf("heist %+v %+v", victim, changes)
	}
	if ev := c.League.Gear.Log[0].Event; ev.FromTeam != "T02" || ev.ToTeam != "T05" {
		t.Errorf("heist event %+v", ev)
	}

	// Repossession takes the best piece of the team directly above.
	c, _ = gearContext(t, 6)
	put(t, c, "gavel_bat", gear.Standard, lineup(c, "T03")[0])
	best := put(t, c, "night_shift_bat", gear.Prototype, lineup(c, "T03")[1])
	put(t, c, "night_shift_bat", gear.Prototype, lineup(c, "T02")[1]) // two places up: never taken
	changes = offseasontest.Apply(t, c, repo, "T04")
	if len(changes) == 0 || c.League.Player(best.Holder).TeamID != "T04" || changes[0].OtherTeamID != "T03" || snap(t, changes[0]).Event != gear.EventRepossessed {
		t.Fatalf("repossession %+v %+v", best, changes)
	}
}

func TestHandMeDown(t *testing.T) {
	c, _ := gearContext(t, 7)
	it := gearItem(t, "hand_me_down")
	ps := lineup(c, "T03")
	if it.Eligible(c, "T03") {
		t.Error("eligible without gear")
	}
	bat := put(t, c, "piston_bat", gear.Custom, ps[2])
	put(t, c, "magnet_mitt", gear.Standard, ps[2])
	put(t, c, "glow_cleats", gear.Standard, ps[0]) // ps[0] has gear: ps[1] is the least geared
	changes := offseasontest.Apply(t, c, it, "T03")
	// The bat gains most (Custom 26 over nothing; the mitt 14).
	if len(changes) != 1 || bat.Holder != ps[1] || snap(t, changes[0]).Event != gear.EventHandedDown || changes[0].OtherTeamID != "" {
		t.Fatalf("%+v %+v", bat, changes)
	}
}

// Over many random leagues and standings, every gear item on every team in
// reveal order keeps one piece per slot, never holds a melted piece, keeps
// the stronger piece on a full slot, and steals only from a team above
// (the Heist) or the team directly above in the division (Repossession).
func TestGearItemsProperty(t *testing.T) {
	n := 40
	if testing.Short() {
		n = 8
	}
	for seed := range uint64(n) {
		c, _ := gearContext(t, seed)
		withGear(t, c, seed)
		shuffleRanks(c, seed)
		runGearOffseason(t, c)
	}
}

func shuffleRanks(c *offseason.Context, seed uint64) {
	r := rng.New(seed).Stream("test.ranks")
	ranks := r.Perm(len(c.League.Teams))
	for i, t := range c.League.Teams {
		t.FinalRank = ranks[i] + 1
	}
}

// runGearOffseason applies every gear item to every team, last place
// first, checking the invariants after each, and returns the changes.
func runGearOffseason(t *testing.T, c *offseason.Context) []offseason.Change {
	t.Helper()
	order := slices.Clone(c.League.Teams)
	slices.SortFunc(order, func(a, b *offseason.Team) int { return b.FinalRank - a.FinalRank })
	var all []offseason.Change
	for _, team := range order {
		for _, id := range e202 {
			above, direct := c.Above(team.ID), items.DirectlyAbove(c, team.ID)
			changes := offseasontest.Apply(t, c, gearItem(t, id), team.ID)
			checkGear(t, c)
			for _, ch := range changes {
				s := snap(t, ch)
				switch s.Event {
				case gear.EventStolen:
					if !slices.Contains(above, ch.OtherTeamID) {
						t.Fatalf("%s stole from %s, not above (%v)", team.ID, ch.OtherTeamID, above)
					}
				case gear.EventRepossessed:
					if ch.OtherTeamID != direct || direct == "" {
						t.Fatalf("%s repossessed from %s, directly above is %s", team.ID, ch.OtherTeamID, direct)
					}
				case gear.EventLost:
					// The piece that pushed it out is held and stronger.
					p := c.League.Gear.Pieces[s.Serial]
					if held := c.League.Gear.InSlot(ch.PlayerID, p.Slot); held != nil && gear.Stronger(*p, *held) {
						t.Fatalf("%s lost %s but kept the weaker %s", ch.PlayerID, p.Serial, held.Serial)
					}
				}
			}
			all = append(all, changes...)
		}
	}
	if gearChanges := len(all); gearChanges != len(c.League.Gear.Log) {
		t.Fatalf("%d gear changes, %d logged events", gearChanges, len(c.League.Gear.Log))
	}
	return all
}

// The same league, results and seed give the same gear changes.
func TestGearItemsDeterministic(t *testing.T) {
	run := func() []byte {
		c, _ := gearContext(t, 11)
		withGear(t, c, 11)
		shuffleRanks(c, 11)
		changes := runGearOffseason(t, c)
		b, err := json.Marshal(struct {
			C []offseason.Change
			G *offseason.GearState
		}{changes, c.League.Gear})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if first, second := run(), run(); string(first) != string(second) {
		t.Error("two runs differ")
	}
}
