package items_test

import (
	"os"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/items"
	"baseball-sim/internal/offseason/offseasontest"
)

func repoRegistry(t testing.TB) *offseason.Registry {
	t.Helper()
	cat, err := offseason.LoadItems(os.DirFS("../../../content/items"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := offseason.NewRegistry(cat)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The repo's items load (make items-check), and the code items are exactly
// the shipped ones.
func TestRepoItems(t *testing.T) {
	r := repoRegistry(t)
	if got := offseason.CodeItemIDs(); !slices.Equal(got, items.Shipped) {
		t.Errorf("code items %v, shipped %v", got, items.Shipped)
	}
	for _, id := range []string{"gene_polish", "remedial_batting_clinic"} {
		if _, ok := r.Get(id); !ok {
			t.Errorf("%s missing", id)
		}
	}
	if r.Impl("gene_polish") != offseason.ImplCode || r.Impl("remedial_batting_clinic") != offseason.ImplData {
		t.Error("impls")
	}
	if got := r.WithAnyTag(offseason.PoolCandidate, []string{"underdog"}); !slices.Equal(got, []string{"gene_polish", "ground_ball_bootcamp", "hostile_takeover", "hover_hog_tune_up", "lost_and_found_claim", "remedial_batting_clinic", "repossession", "talent_subpoena", "the_heist"}) {
		t.Errorf("underdog items %v", got)
	}
	if v := r.Version(); len(v) != 64 {
		t.Errorf("version %q", v)
	}
}

// Every registered item, data and code, on every team of a 6-team league
// over 50 seeds, through the harness's invariants: with the repo's
// abilities (E19.3's items give data abilities), a Hopper reset
// (Heirloom needs one) and random gear (E20.2's items need some).
func TestEveryItem(t *testing.T) {
	r := repoRegistry(t)
	abs := fullAbilities(t)
	n := 50
	if testing.Short() {
		n = 10
	}
	applied := map[string]int{}
	for seed := range uint64(n) {
		for _, id := range r.IDs() {
			it, _ := r.Get(id)
			c := offseasontest.Context(t, seed, 6)
			c.Abilities, c.Hopper = abs, fakeHopper{}
			withGear(t, c, seed)
			if it.Meta().Pool == offseason.PoolSettlement {
				withAbilities(t, c, seed) // Intellectual Property copies one
			}
			for i, team := range c.League.Teams {
				// A Settlement (E21.2) needs its defendant: the next team.
				if it.Meta().Pool == offseason.PoolSettlement {
					c.Defendant, c.Items = c.League.Teams[(i+1)%len(c.League.Teams)].ID, r
				}
				applied[id] += len(offseasontest.Apply(t, c, it, team.ID))
				c.Defendant, c.Items = "", nil
			}
		}
	}
	for _, id := range r.IDs() {
		if applied[id] == 0 {
			t.Errorf("%s never changed anything", id)
		}
	}
}

// withAbilities gives every team's leadoff batter one receivable ability.
func withAbilities(t testing.TB, c *offseason.Context, seed uint64) {
	t.Helper()
	for k, team := range c.League.Teams {
		id := c.LineupOrder(team.ID)[0]
		if rc := c.AllReceivable(id); len(rc) > 0 {
			if _, err := c.GiveAbility(id, rc[(int(seed)+k)%len(rc)], "test"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// slot is the lineup player at a position.
func slot(c *offseason.Context, team domain.TeamID, pos domain.Position) domain.PlayerID {
	for _, s := range c.League.Team(team).Lineup {
		if s.Position == pos {
			return s.PlayerID
		}
	}
	panic(pos)
}

// The Remedial Batting Clinic examples (E19.1, revised by E19.2's cap
// rule 1.4): the catcher (Plunk) has the worst OPS but Contact room 3
// (generated 38, now 50), so they don't get the full +5. Pass 1 picks the
// next by OPS who does (Dot). With everyone else capped on both
// attributes, pass 2 picks Plunk with the clamped Contact +3, Eye +3.
func TestRemedialBattingClinicWorkedExample(t *testing.T) {
	for _, othersCapped := range []bool{false, true} {
		t.Run(map[bool]string{false: "pass 1", true: "pass 2"}[othersCapped], func(t *testing.T) { remedialExample(t, othersCapped) })
	}
}

func remedialExample(t *testing.T, othersCapped bool) {
	r := repoRegistry(t)
	it, _ := r.Get("remedial_batting_clinic")
	c := offseasontest.Context(t, 3, 6)
	team := domain.TeamID("T06")
	plunk, dot, vex := slot(c, team, domain.PosC), slot(c, team, domain.PosP), slot(c, team, domain.Pos2B)
	// OPS: Plunk .455, Dot .498, Vex .561, the rest higher.
	ops := map[domain.PlayerID]int{plunk: 455, dot: 498, vex: 561}
	for i := range c.Stats.Players {
		p := &c.Stats.Players[i]
		if p.TeamID != team {
			continue
		}
		h, ok := ops[p.PlayerID]
		if !ok {
			h = 700 + i
		}
		*p = offseason.PlayerStats{PlayerID: p.PlayerID, TeamID: team, AB: 2000, H: h} // OPS = 2*H/2000
	}
	if got := c.ByStat(team, offseason.AmongAll, "ops", offseason.OrderLowest)[:3]; !slices.Equal(got, []domain.PlayerID{plunk, dot, vex}) {
		t.Fatalf("by OPS %v", got)
	}
	p := c.League.Player(plunk)
	p.Generated.Set(domain.Contact, 38)
	p.Generated.Set(domain.Eye, 41)
	p.Attrs.Set(domain.Contact, 50)
	p.Attrs.Set(domain.Eye, 41)
	for _, id := range c.Members(team, offseason.AmongAll) {
		if q := c.League.Player(id); id != plunk {
			q.Generated.Set(domain.Contact, 40)
			q.Generated.Set(domain.Eye, 40)
			v := 40 // room 15 on both
			if othersCapped {
				v = 55
			}
			q.Attrs.Set(domain.Contact, v)
			q.Attrs.Set(domain.Eye, v)
		}
	}
	want, contact, eye := dot, [2]int{40, 45}, [2]int{40, 43}
	if othersCapped {
		want, contact, eye = plunk, [2]int{50, 53}, [2]int{41, 44}
	}

	targets, err := it.ChooseTargets(c, team, offseasontest.Stream(c, team, "remedial_batting_clinic"))
	if err != nil || !slices.Equal(targets.Players, []domain.PlayerID{want}) {
		t.Fatalf("targets %+v %v, want %s", targets, err, want)
	}
	changes, err := it.Apply(c, team, targets)
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes %+v %v", changes, err)
	}
	ch := changes[0]
	if ch.Kind != offseason.ChangeAttributes || ch.PlayerID != want ||
		ch.Before.Attrs["Contact"] != contact[0] || ch.Before.Attrs["Eye"] != eye[0] ||
		ch.After.Attrs["Contact"] != contact[1] || ch.After.Attrs["Eye"] != eye[1] || len(ch.After.Attrs) != 2 {
		t.Errorf("change %+v", ch)
	}
	if ch.Before.Visible == nil || ch.After.Visible == nil || ch.After.Visible.Batting < ch.Before.Visible.Batting {
		t.Errorf("visible %+v -> %+v", ch.Before.Visible, ch.After.Visible)
	}
	if !c.League.Player(want).Dirty {
		t.Error("not dirty")
	}
}

// Gene Polish's example: the pitcher (Dot) is the only player with
// headroom; their lowest attributes are Speed 12, Stealing 14 and Bunting
// 19 (the platoon attributes skipped), each +3. With Speed capped, the
// next-lowest is picked instead.
func TestGenePolishWorkedExample(t *testing.T) {
	r := repoRegistry(t)
	it, _ := r.Get("gene_polish")
	for _, capped := range []bool{false, true} {
		c := offseasontest.Context(t, 4, 6)
		team := domain.TeamID("T06")
		dot := slot(c, team, domain.PosP)
		for _, id := range c.Members(team, offseason.AmongAll) {
			p := c.League.Player(id)
			for _, d := range domain.AllAttrs() {
				if d.Min >= 0 {
					p.Attrs.Set(d.ID, 50)
				}
			}
			p.Generated = p.Attrs
			if id != dot { // at the cap everywhere
				for _, d := range domain.AllAttrs() {
					p.Attrs.Set(d.ID, c.Ceiling(id, d.ID))
				}
			}
		}
		p := c.League.Player(dot)
		for attr, v := range map[domain.AttrID]int{domain.Speed: 12, domain.Stealing: 14, domain.Bunting: 19, domain.Gap: 25, domain.Leadership: 5, domain.VsLHP: -15} {
			p.Attrs.Set(attr, v)
			p.Generated.Set(attr, v)
		}
		want := []string{"Speed", "Stealing", "Bunting"}
		if capped {
			p.Generated.Set(domain.Speed, 12-15) // clamped to 1: ceiling 16
			p.Attrs.Set(domain.Speed, c.Ceiling(dot, domain.Speed))
			want = []string{"Stealing", "Bunting", "Gap"}
		}
		targets, err := it.ChooseTargets(c, team, offseasontest.Stream(c, team, "gene_polish"))
		if err != nil || !slices.Equal(targets.Players, []domain.PlayerID{dot}) || !slices.Equal(targets.Attrs, want) {
			t.Fatalf("capped %v: targets %+v %v, want %v", capped, targets, err, want)
		}
		changes, err := it.Apply(c, team, targets)
		if err != nil || len(changes) != 1 {
			t.Fatalf("changes %+v %v", changes, err)
		}
		for _, key := range want {
			if b, a := changes[0].Before.Attrs[key], changes[0].After.Attrs[key]; a != b+3 {
				t.Errorf("capped %v: %s %d -> %d", capped, key, b, a)
			}
		}
	}
}
