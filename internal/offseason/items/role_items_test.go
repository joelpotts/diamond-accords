package items_test

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

// e194 are the story's six role, lineup and pitch items (E19.4).
var e194 = []string{"mound_audition", "batting_order_rewrite", "position_swap", "switch_hitting_course", "new_pitch_patent", "pitch_polish"}

func TestE194ItemsShip(t *testing.T) {
	want := map[string]struct{ name, tags, faction string }{
		"mound_audition":        {"Mound Audition", "pitching", "NovaCast"},
		"batting_order_rewrite": {"Batting Order Rewrite", "team,contact", "Byte Knights"},
		"position_swap":         {"Position Swap", "defense", "Sanitron"},
		"switch_hitting_course": {"Switch-Hitting Course", "contact,oddity", "Aurelian"},
		"new_pitch_patent":      {"New Pitch Patent", "pitching", "Litigrate"},
		"pitch_polish":          {"Pitch Polish", "pitching,control", "OmniDyne"},
	}
	r := repoRegistry(t)
	for _, id := range e194 {
		it, ok := r.Get(id)
		if !ok {
			t.Errorf("%s missing", id)
			continue
		}
		m, w := it.Meta(), want[id]
		if m.Name != w.name || strings.Join(m.Tags, ",") != w.tags || m.Faction != w.faction || m.Kind != offseason.KindRole ||
			m.Origin == "" || m.Description == "" || r.Impl(id) != offseason.ImplCode {
			t.Errorf("%s: %+v", id, m)
		}
	}
}

// applyOn runs id on team through the harness (league invariants included).
func applyOn(t *testing.T, c *offseason.Context, id string) []offseason.Change {
	t.Helper()
	return offseasontest.Apply(t, c, item(t, id), team)
}

// setAttrs sets attributes on a player.
func setAttrs(c *offseason.Context, id domain.PlayerID, vals map[domain.AttrID]int) {
	p := c.League.Player(id)
	for a, v := range vals {
		p.Attrs.Set(a, v)
	}
}

func vis(c *offseason.Context, id domain.PlayerID) ratings.Visible {
	return ratings.Derive(c.Weights, c.League.Player(id).Player)
}

// The story's example: the pitcher rates 49; the shortstop and the centre
// fielder both 61; the shortstop has more Control and takes the mound.
func TestMoundAuditionWorkedExample(t *testing.T) {
	c := abilityContext(t, 21)
	p, ss, cf := slot(c, team, domain.PosP), slot(c, team, domain.PosSS), slot(c, team, domain.PosCF)
	for _, id := range c.Members(team, offseason.AmongPosition) {
		setAttrs(c, id, map[domain.AttrID]int{domain.Velocity: 1, domain.Movement: 1, domain.Control: 1})
	}
	setAttrs(c, p, map[domain.AttrID]int{domain.Velocity: 52, domain.Movement: 48, domain.Control: 45})
	c.League.Player(p).Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 55, Usage: 0.6}, {Kind: domain.PitchCurve, Grade: 40, Usage: 0.4, VeloOff: -12}}
	setAttrs(c, ss, map[domain.AttrID]int{domain.Velocity: 66, domain.Movement: 58, domain.Control: 61})
	ssRep := []domain.PitchType{{Kind: domain.PitchSinker, Grade: 55, Usage: 0.5}, {Kind: domain.PitchSlider, Grade: 48, Usage: 0.2, VeloOff: -7},
		{Kind: domain.PitchCurve, Grade: 57, Usage: 0.3, VeloOff: -12}}
	c.League.Player(ss).Pitches = ssRep // their own: an audition uses it
	setAttrs(c, cf, map[domain.AttrID]int{domain.Velocity: 60, domain.Movement: 62, domain.Control: 55})
	c.League.Player(cf).Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 70, Usage: 1}}
	if a, b, d := vis(c, p).Pitching, vis(c, ss).Pitching, vis(c, cf).Pitching; a != 49 || b != 61 || d != 61 {
		t.Fatalf("pitching %d, %d, %d; want 49, 61, 61", a, b, d)
	}
	ssSlot, pSlot := slotOf(c, ss), slotOf(c, p)

	changes := applyOn(t, c, "mound_audition")
	if len(changes) != 3 || changes[0].PlayerID != ss || changes[1].PlayerID != p || changes[2].Kind != offseason.ChangeLineup {
		t.Fatalf("changes %+v", changes)
	}
	nss, np := c.League.Player(ss), c.League.Player(p)
	if nss.Positions[0].Position != domain.PosP || np.Positions[0].Position != domain.PosSS || !reflect.DeepEqual(nss.Pitches, ssRep) ||
		len(np.Pitches) != 2 {
		t.Errorf("after: ss %+v %+v, p %+v %+v", nss.Positions, nss.Pitches, np.Positions, np.Pitches)
	}
	l := c.League.Team(team).Lineup
	if l[ssSlot] != (domain.LineupSlot{PlayerID: ss, Position: domain.PosP}) || l[pSlot] != (domain.LineupSlot{PlayerID: p, Position: domain.PosSS}) {
		t.Errorf("lineup %+v", l)
	}
	if changes[0].After.Visible.Pitching != 61 || len(changes[0].After.Pitches) != 3 {
		t.Errorf("new pitcher's change %+v", changes[0].After)
	}
}

func slotOf(c *offseason.Context, id domain.PlayerID) int {
	for i, s := range c.League.Team(team).Lineup {
		if s.PlayerID == id {
			return i
		}
	}
	return -1
}

// Not offered when nobody out-rates the pitcher, a tie included.
func TestMoundAuditionNeedsABetterArm(t *testing.T) {
	c := abilityContext(t, 21)
	p := slot(c, team, domain.PosP)
	for _, id := range c.Members(team, offseason.AmongPosition) {
		setAttrs(c, id, map[domain.AttrID]int{domain.Velocity: 1, domain.Movement: 1, domain.Control: 1})
		c.League.Player(id).Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 1, Usage: 1}}
	}
	setAttrs(c, p, map[domain.AttrID]int{domain.Velocity: 1, domain.Movement: 1, domain.Control: 1})
	c.League.Player(p).Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 1, Usage: 1}}
	if item(t, "mound_audition").Eligible(c, team) || len(applyOn(t, c, "mound_audition")) != 0 {
		t.Error("offered on a tie")
	}
}

// The audition is the same whatever the stream and on a fresh copy (the
// Audit's preview and the Reveal agree).
func TestMoundAuditionIsStable(t *testing.T) {
	var got []string
	for i := range 3 {
		c := abilityContext(t, 33)
		it := item(t, "mound_audition")
		if !it.Eligible(c, team) {
			t.Skip("not eligible on this fixture")
		}
		tg, err := it.ChooseTargets(c, team, rand.New(rand.NewPCG(uint64(i), 9)))
		if err != nil {
			t.Fatal(err)
		}
		changes, err := it.Apply(c, team, tg)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(changes)
		got = append(got, string(b))
	}
	if got[0] != got[1] || got[1] != got[2] {
		t.Error("the audition depends on the stream")
	}
}

// The story's order: E, B, G, C, D, A, H, F, I.
func TestBattingOrderRewriteWorkedExample(t *testing.T) {
	c := abilityContext(t, 23)
	before := c.League.Team(team).Lineup
	// OBP = H/1000 and SLG = (H + D2B)/1000 with AB 1000 and no walks.
	lines := [][2]int{{300, 380}, {340, 420}, {310, 500}, {290, 450}, {360, 390}, {280, 330}, {320, 470}, {270, 360}, {250, 300}}
	for i, s := range before {
		st := statOf(c, s.PlayerID)
		*st = offseason.PlayerStats{PlayerID: s.PlayerID, TeamID: team, AB: 1000, PA: 1000, H: lines[i][0], D2B: lines[i][1] - lines[i][0]}
	}
	changes := applyOn(t, c, "batting_order_rewrite")
	if len(changes) != 1 || changes[0].Kind != offseason.ChangeLineup {
		t.Fatalf("changes %+v", changes)
	}
	var got []int
	for _, s := range c.League.Team(team).Lineup {
		got = append(got, slices.IndexFunc(before[:], func(x domain.LineupSlot) bool { return x == s }))
	}
	if want := []int{4, 1, 6, 2, 3, 0, 7, 5, 8}; !slices.Equal(got, want) { // E B G C D A H F I
		t.Errorf("order %v, want %v", got, want)
	}
	// Already in that order: not offered.
	if item(t, "batting_order_rewrite").Eligible(c, team) || len(applyOn(t, c, "batting_order_rewrite")) != 0 {
		t.Error("offered with the order already right")
	}
}

// statOf is the fixture's stats row for a player.
func statOf(c *offseason.Context, id domain.PlayerID) *offseason.PlayerStats {
	for i := range c.Stats.Players {
		if c.Stats.Players[i].PlayerID == id {
			return &c.Stats.Players[i]
		}
	}
	panic(id)
}

// The story's 1B/SS swap: +6 and +6, and no other pair does better.
func TestPositionSwapWorkedExample(t *testing.T) {
	c := abilityContext(t, 25)
	a, b := slot(c, team, domain.Pos1B), slot(c, team, domain.PosSS)
	fielding := []domain.AttrID{domain.Range, domain.Reaction, domain.Hands, domain.ArmStrength, domain.ArmAccuracy}
	for _, id := range c.Members(team, offseason.AmongPosition) {
		for _, f := range fielding {
			c.League.Player(id).Attrs.Set(f, 1)
		}
	}
	setAttrs(c, a, map[domain.AttrID]int{domain.Range: 70, domain.Reaction: 50, domain.Hands: 40, domain.ArmStrength: 50, domain.ArmAccuracy: 50})
	setAttrs(c, b, map[domain.AttrID]int{domain.Range: 40, domain.Reaction: 50, domain.Hands: 70, domain.ArmStrength: 50, domain.ArmAccuracy: 50})
	c.League.Player(a).Positions[0].Proficiency = 60
	c.League.Player(b).Positions[0].Proficiency = 50
	if fa, fb := vis(c, a).Fielding, vis(c, b).Fielding; fa != 38 || fb != 38 {
		t.Fatalf("fielding before %d, %d; want 38, 38", fa, fb)
	}
	changes := applyOn(t, c, "position_swap")
	if len(changes) != 3 {
		t.Fatalf("changes %+v", changes)
	}
	pa, pb := c.League.Player(a), c.League.Player(b)
	if pa.Positions[0] != (domain.PositionRating{Position: domain.PosSS, Proficiency: 60}) ||
		pb.Positions[0] != (domain.PositionRating{Position: domain.Pos1B, Proficiency: 50}) {
		t.Errorf("positions %+v %+v", pa.Positions, pb.Positions)
	}
	if changes[0].Before.Visible.Fielding != 38 || changes[0].After.Visible.Fielding != 44 ||
		changes[1].Before.Visible.Fielding != 38 || changes[1].After.Visible.Fielding != 44 {
		t.Errorf("fielding %d→%d, %d→%d", changes[0].Before.Visible.Fielding, changes[0].After.Visible.Fielding,
			changes[1].Before.Visible.Fielding, changes[1].After.Visible.Fielding)
	}
	l := c.League.Team(team).Lineup
	if l[slotOf(c, a)].Position != domain.PosSS || l[slotOf(c, b)].Position != domain.Pos1B {
		t.Errorf("lineup %+v", l)
	}
	// Identical fielders: any swap has a loser or no gain, so not offered.
	c = abilityContext(t, 25)
	for _, id := range c.Members(team, offseason.AmongPosition) {
		setAttrs(c, id, map[domain.AttrID]int{domain.Range: 60, domain.Reaction: 50, domain.Hands: 40, domain.ArmStrength: 70, domain.ArmAccuracy: 30})
		c.League.Player(id).Positions[0].Proficiency = 50
	}
	if item(t, "position_swap").Eligible(c, team) || len(applyOn(t, c, "position_swap")) != 0 {
		t.Error("offered with no valid pair")
	}
}

// The catcher and the left fielder tie at -9; the catcher has less
// Contact.
func TestSwitchHittingWorkedExample(t *testing.T) {
	c := abilityContext(t, 27)
	ctch, lf, p := slot(c, team, domain.PosC), slot(c, team, domain.PosLF), slot(c, team, domain.PosP)
	for _, id := range c.Members(team, offseason.AmongAll) {
		c.League.Player(id).Bats = domain.HandS
	}
	c.League.Player(ctch).Bats, c.League.Player(lf).Bats, c.League.Player(p).Bats = domain.HandR, domain.HandL, domain.HandR
	setAttrs(c, ctch, map[domain.AttrID]int{domain.VsRHP: -9, domain.Contact: 48})
	setAttrs(c, lf, map[domain.AttrID]int{domain.VsLHP: -9, domain.Contact: 55})
	setAttrs(c, p, map[domain.AttrID]int{domain.VsRHP: 3})
	changes := applyOn(t, c, "switch_hitting_course")
	if len(changes) != 1 || changes[0].PlayerID != ctch || c.League.Player(ctch).Bats != domain.HandS ||
		changes[0].Before.Bats != "R" || changes[0].After.Bats != "S" {
		t.Fatalf("changes %+v", changes)
	}
	// An all-S team: not offered.
	c.League.Player(lf).Bats, c.League.Player(p).Bats = domain.HandS, domain.HandS
	if item(t, "switch_hitting_course").Eligible(c, team) || len(applyOn(t, c, "switch_hitting_course")) != 0 {
		t.Error("offered to an all-switch team")
	}
}

// One missing secondary pitch, grade 45..60, usages renormalised.
func TestNewPitchPatent(t *testing.T) {
	c := abilityContext(t, 29)
	p := slot(c, team, domain.PosP)
	c.League.Player(p).Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 60, Usage: 0.5},
		{Kind: domain.PitchSlider, Grade: 50, Usage: 0.3, VeloOff: -7}, {Kind: domain.PitchCurve, Grade: 50, Usage: 0.2, VeloOff: -12}}
	changes := applyOn(t, c, "new_pitch_patent")
	ps := c.League.Player(p).Pitches
	if len(changes) != 1 || len(ps) != 4 {
		t.Fatalf("changes %+v, pitches %+v", changes, ps)
	}
	nw := ps[3]
	if !slices.Contains([]domain.PitchKind{domain.PitchCutter, domain.PitchChangeup, domain.PitchSplitter, domain.PitchKnuckle}, nw.Kind) ||
		nw.Grade < 45 || nw.Grade > 60 || nw.VeloOff >= 0 {
		t.Errorf("new pitch %+v", nw)
	}
	want := []float64{0.375, 0.225, 0.15, 0.25}
	for i, w := range want {
		if d := ps[i].Usage - w; d > 1e-9 || d < -1e-9 {
			t.Errorf("usages %v, want %v", []float64{ps[0].Usage, ps[1].Usage, ps[2].Usage, ps[3].Usage}, want)
			break
		}
	}
	// At the cap of 5: not offered.
	c = abilityContext(t, 29)
	c.League.Player(p).Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 60, Usage: 0.2}, {Kind: domain.PitchSlider, Grade: 50, Usage: 0.2},
		{Kind: domain.PitchCurve, Grade: 50, Usage: 0.2}, {Kind: domain.PitchCutter, Grade: 50, Usage: 0.2}, {Kind: domain.PitchKnuckle, Grade: 50, Usage: 0.2}}
	if item(t, "new_pitch_patent").Eligible(c, team) || len(applyOn(t, c, "new_pitch_patent")) != 0 {
		t.Error("offered at the cap")
	}
	// Every secondary kind (cap lifted): not offered, never a second fastball.
	c.Caps.Pitches = 10
	c.League.Player(p).Pitches = append(c.League.Player(p).Pitches, domain.PitchType{Kind: domain.PitchChangeup, Grade: 50, Usage: 0.1},
		domain.PitchType{Kind: domain.PitchSplitter, Grade: 50, Usage: 0.1})
	if item(t, "new_pitch_patent").Eligible(c, team) {
		t.Error("offered with every secondary kind")
	}
}

// The Curve at 97 has room 3; the Slider at 64 gets +6. With the Slider
// polished by 12 already, the Curve gets its last 3.
func TestPitchPolish(t *testing.T) {
	setup := func() (*offseason.Context, domain.PlayerID) {
		c := abilityContext(t, 31)
		p := slot(c, team, domain.PosP)
		c.League.Player(p).Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: 50, Usage: 0.4},
			{Kind: domain.PitchCurve, Grade: 97, Usage: 0.3, VeloOff: -12}, {Kind: domain.PitchSlider, Grade: 64, Usage: 0.3, VeloOff: -7}}
		return c, p
	}
	c, p := setup()
	changes := applyOn(t, c, "pitch_polish")
	if len(changes) != 1 || changes[0].Targets.Pitch != "Slider" || c.League.Player(p).Pitches[2].Grade != 70 {
		t.Fatalf("changes %+v", changes)
	}
	c, p = setup()
	c.Polished = map[domain.PlayerID]map[domain.PitchKind]int{p: {domain.PitchSlider: 12, domain.PitchFourSeam: 15}}
	if changes := applyOn(t, c, "pitch_polish"); len(changes) != 1 || changes[0].Targets.Pitch != "Curve" || c.League.Player(p).Pitches[1].Grade != 100 {
		t.Fatalf("pass 2: %+v", changes)
	}
	// Everything at 100 or fully polished: not offered.
	c, p = setup()
	c.League.Player(p).Pitches[1].Grade = 100
	c.Polished = map[domain.PlayerID]map[domain.PitchKind]int{p: {domain.PitchSlider: 15, domain.PitchFourSeam: 15}}
	if item(t, "pitch_polish").Eligible(c, team) || len(applyOn(t, c, "pitch_polish")) != 0 {
		t.Error("offered with no room")
	}
}

// Over many leagues: valid teams, nobody loses an attribute, a pitch, a
// grade or an ability, a position swap never lowers fielding, and only
// the receiving team changes. No lore in any change.
func TestRoleItemsBoonsOnly(t *testing.T) {
	n := 200
	if testing.Short() {
		n = 20
	}
	abs := fullAbilities(t)
	r := repoRegistry(t)
	applied := map[string]int{}
	for seed := range uint64(n) {
		for _, id := range e194 {
			c := offseasontest.Context(t, seed, 6)
			c.Abilities = abs
			tm := c.League.Teams[int(seed)%6].ID
			before := c.League.Clone()
			changes := offseasontest.Apply(t, c, item(t, id), tm)
			applied[id] += len(changes)
			if err := c.League.Validate(c.Caps); err != nil {
				t.Fatalf("seed %d %s: %v", seed, id, err)
			}
			for pid, p := range c.League.Players {
				b := before.Players[pid]
				if err := p.Validate(); err != nil {
					t.Fatalf("seed %d %s: %v", seed, id, err)
				}
				if p.TeamID != tm && !reflect.DeepEqual(p, b) {
					t.Fatalf("seed %d %s: %s of another team changed", seed, id, pid)
				}
				if p.Attrs != b.Attrs || !reflect.DeepEqual(p.Abilities, b.Abilities) {
					t.Fatalf("seed %d %s: %s's attributes or abilities changed", seed, id, pid)
				}
				for _, bp := range b.Pitches {
					i := slices.IndexFunc(p.Pitches, func(x domain.PitchType) bool { return x.Kind == bp.Kind })
					if i < 0 || p.Pitches[i].Grade < bp.Grade {
						t.Fatalf("seed %d %s: %s lost or lowered a %s", seed, id, pid, bp.Kind)
					}
				}
				if id == "position_swap" && ratings.Derive(c.Weights, p.Player).Fielding < ratings.Derive(c.Weights, b.Player).Fielding {
					t.Fatalf("seed %d: %s fields worse after the swap", seed, pid)
				}
			}
			for _, bt := range before.Teams {
				if bt.ID != tm && c.League.Team(bt.ID).Lineup != bt.Lineup {
					t.Fatalf("seed %d %s: team %s's lineup changed", seed, id, bt.ID)
				}
			}
			m, _ := r.Get(id)
			js, _ := json.Marshal(changes)
			if strings.Contains(string(js), m.Meta().Faction) || strings.Contains(string(js), m.Meta().Origin) {
				t.Fatalf("%s: lore in the changes", id)
			}
		}
	}
	for _, id := range e194 {
		if applied[id] == 0 {
			t.Errorf("%s never applied over %d leagues", id, n)
		}
	}
}
