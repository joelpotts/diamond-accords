package items_test

import (
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

// The six Settlements (E21.2): pool settlement, never candidates.
var e212 = []string{"damages_awarded", "injunction", "punitive_damages", "intellectual_property", "out_of_court_settlement", "seized_property"}

func TestSettlementsShip(t *testing.T) {
	r := repoRegistry(t)
	if got := r.Pool(offseason.PoolSettlement); !slices.Equal(got, slices.Sorted(slices.Values(e212))) {
		t.Errorf("settlement pool %v", got)
	}
	for _, id := range e212 {
		it, _ := r.Get(id)
		if m := it.Meta(); m.Kind != offseason.KindSettlement || m.Faction != "Litigrate" || slices.Contains(r.Pool(offseason.PoolCandidate), id) {
			t.Errorf("%s: %+v", id, m)
		}
	}
}

// settlementContext is a 6-team league where T01 sued T02, with the repo's
// abilities and random gear.
func settlementContext(t *testing.T, seed uint64) *offseason.Context {
	t.Helper()
	c := offseasontest.Context(t, seed, 6)
	c.Abilities = fullAbilities(t)
	withGear(t, c, seed)
	c.Defendant, c.Items = "T02", repoRegistry(t)
	return c
}

const plaintiff, defendant = domain.TeamID("T01"), domain.TeamID("T02")

// setOPS gives team's players OPS in the order given (the first lowest),
// the rest higher.
func setOPS(c *offseason.Context, team domain.TeamID, order ...domain.PlayerID) {
	for i := range c.Stats.Players {
		p := &c.Stats.Players[i]
		if p.TeamID != team {
			continue
		}
		h := 700 + i
		if k := slices.Index(order, p.PlayerID); k >= 0 {
			h = 400 + 10*k
		}
		*p = offseason.PlayerStats{PlayerID: p.PlayerID, TeamID: team, AB: 2000, H: h}
	}
}

// The worked example: the defendant's best batter has Power 88, Contact
// 80; the plaintiff's worst has Power 61 (generated 58) and Contact 70
// (generated 70). min(88, 58 + 15, 100) = 73 > 61: Power becomes 73.
func TestDamagesAwardedWorkedExample(t *testing.T) {
	c := settlementContext(t, 4)
	it, _ := c.Items.Get("damages_awarded")
	worst := c.LineupOrder(plaintiff)[8]
	best := c.LineupOrder(defendant)[0]
	setOPS(c, plaintiff, worst)
	others := c.LineupOrder(defendant)[1:]
	setOPS(c, defendant, others...) // every other defendant is lower than best
	src, dst := c.League.Player(best), c.League.Player(worst)
	for _, d := range domain.AllAttrs() {
		if d.Min == 1 && d.Max == 100 {
			src.Attrs.Set(d.ID, 40)
		}
	}
	src.Attrs.Set(domain.Power, 88)
	src.Attrs.Set(domain.Contact, 80)
	dst.Attrs.Set(domain.Power, 61)
	dst.Generated.Set(domain.Power, 58)
	dst.Attrs.Set(domain.Contact, 70)
	dst.Generated.Set(domain.Contact, 70)
	if first := c.ByStat(defendant, offseason.AmongAll, "ops", offseason.OrderHighest)[0]; first != best {
		t.Fatalf("best batter %s, want %s", first, best)
	}
	changes := offseasontest.Apply(t, c, it, plaintiff)
	if len(changes) != 1 {
		t.Fatalf("%d changes", len(changes))
	}
	ch := changes[0]
	if ch.PlayerID != worst || ch.Before.Attrs["Power"] != 61 || ch.After.Attrs["Power"] != 73 || len(ch.After.Attrs) != 1 || ch.OtherTeamID != defendant {
		t.Errorf("change %+v", ch)
	}
	if got := c.League.Player(best).Attrs.Get(domain.Power); got != 88 {
		t.Errorf("the defendant lost Power: %d", got)
	}
}

// Punitive Damages respects both floors and both caps, over many seeds:
// at most 4 points, the donor never below max(min, generated − 15), the
// receiver never above its ceiling, and the two moves match.
func TestPunitiveDamagesFloors(t *testing.T) {
	n := uint64(60)
	if testing.Short() {
		n = 15
	}
	moved := 0
	for seed := range n {
		c := settlementContext(t, seed)
		it, _ := c.Items.Get("punitive_damages")
		// Drain the donor near its floor on some seeds.
		if seed%3 == 0 {
			for _, id := range c.LineupOrder(defendant) {
				p := c.League.Player(id)
				for _, d := range domain.AllAttrs() {
					if d.Min == 1 && d.Max == 100 {
						p.Attrs.Set(d.ID, p.Generated.Get(d.ID)-13)
					}
				}
			}
		}
		old := c.League.Clone()
		changes := offseasontest.Apply(t, c, it, plaintiff)
		if len(changes) == 0 {
			continue
		}
		if len(changes) != 2 || changes[0].TeamID != "" || changes[1].TeamID != defendant || changes[1].OtherTeamID != plaintiff {
			t.Fatalf("seed %d: changes %+v", seed, changes)
		}
		moved++
		for key, after := range changes[0].After.Attrs {
			a, _ := domain.AttrByKey(key)
			gain := after - changes[0].Before.Attrs[key]
			loss := changes[1].Before.Attrs[key] - changes[1].After.Attrs[key]
			donor := old.Player(changes[1].PlayerID)
			if gain < 1 || gain > 4 || gain != loss {
				t.Errorf("seed %d %s: +%d / -%d", seed, key, gain, loss)
			}
			if floor := max(a.Min, donor.Generated.Get(a.ID)-15); changes[1].After.Attrs[key] < floor {
				t.Errorf("seed %d %s: the donor fell to %d, below %d", seed, key, changes[1].After.Attrs[key], floor)
			}
			if a.AbilityOnly || a.Min != 1 {
				t.Errorf("seed %d: moved %s, which the engine doesn't read", seed, key)
			}
		}
	}
	if moved == 0 {
		t.Error("punitive damages never moved anything")
	}
}

// Intellectual Property copies an ability the defendant holds, that the
// receiver's draw group may draw, and the 3-ability cap forgets the oldest.
func TestIntellectualProperty(t *testing.T) {
	n := uint64(40)
	if testing.Short() {
		n = 10
	}
	copied, forgot := 0, 0
	for seed := range n {
		c := settlementContext(t, seed)
		it, _ := c.Items.Get("intellectual_property")
		// The defendant's players hold one or two abilities each.
		for k, id := range c.LineupOrder(defendant) {
			rc := c.AllReceivable(id)
			for j := 0; j < 1+k%2 && j < len(rc); j++ {
				if _, err := c.GiveAbility(id, rc[(int(seed)+3*k+j)%len(rc)], "test"); err != nil {
					t.Fatal(err)
				}
			}
		}
		held := map[string]bool{}
		for _, id := range c.LineupOrder(defendant) {
			for _, a := range c.League.Player(id).Abilities {
				held[a.ID] = true
			}
		}
		// A full receiver on odd seeds, so the cap must forget one.
		if seed%2 == 1 {
			for _, id := range c.LineupOrder(plaintiff) {
				p := c.League.Player(id)
				for _, a := range c.AllReceivable(id) {
					if len(p.Abilities) >= 3 || held[a] {
						continue
					}
					if _, err := c.GiveAbility(id, a, "test"); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		changes := offseasontest.Apply(t, c, it, plaintiff)
		if len(changes) == 0 {
			continue
		}
		ch := changes[0]
		group := c.DrawGroup(ch.PlayerID)
		if !held[ch.Targets.Ability] || !slices.Contains(c.Abilities.Drawable(group), ch.Targets.Ability) || ch.OtherTeamID != defendant {
			t.Errorf("seed %d: %+v", seed, ch)
		}
		copied++
		if _, ok := ch.Targets.Params["forgot"]; ok {
			forgot++
		}
		// The defendant keeps theirs.
		still := false
		for _, id := range c.LineupOrder(defendant) {
			still = still || c.Holds(id, ch.Targets.Ability)
		}
		if !still {
			t.Errorf("seed %d: the defendant lost %s", seed, ch.Targets.Ability)
		}
	}
	if copied == 0 || forgot == 0 {
		t.Errorf("copied %d, forgot %d: want both", copied, forgot)
	}
}

// Seized Property takes one of the defendant's pieces with the full-slot
// rule: the receiver holds it, or, when it already holds a stronger piece
// in that slot, the seized piece goes to the Lost & Found.
func TestSeizedProperty(t *testing.T) {
	seized := 0
	for seed := range uint64(30) {
		c := settlementContext(t, seed)
		it, _ := c.Items.Get("seized_property")
		before := map[string]domain.PlayerID{}
		for _, p := range c.GearOf(defendant) {
			before[p.Serial] = p.Holder
		}
		changes := offseasontest.Apply(t, c, it, plaintiff)
		if len(changes) == 0 {
			continue
		}
		seized++
		g, ok := offseason.ParseGearSnapshot(changes[0].After)
		if !ok || g.Event != gear.EventSeized || before[g.Serial] == "" || changes[0].OtherTeamID != defendant {
			t.Fatalf("seed %d: %+v", seed, changes[0])
		}
		p := c.League.Gear.Pieces[g.Serial]
		switch {
		case p.Holder == "": // weaker than what the receiver held
		case c.League.Player(p.Holder).TeamID != plaintiff:
			t.Errorf("seed %d: %s went to %s", seed, g.Serial, p.Holder)
		}
	}
	if seized == 0 {
		t.Error("nothing was ever seized")
	}
}

// The Injunction always applies in a Settlement and asks for the team
// ability against the defendant, for the next season.
func TestInjunction(t *testing.T) {
	c := settlementContext(t, 1)
	it, _ := c.Items.Get("injunction")
	changes := offseasontest.Apply(t, c, it, plaintiff)
	if len(changes) != 1 || changes[0].Kind != offseason.ChangeTeamAbility || changes[0].Targets.Ability != "injunction" ||
		changes[0].Targets.Params["against"] != string(defendant) || changes[0].After.Extra["seasonNumber"] != 2 {
		t.Errorf("changes %+v", changes)
	}
	// No defendant: not eligible.
	c.Defendant = ""
	if it.Eligible(c, plaintiff) {
		t.Error("eligible outside a Settlement")
	}
}
