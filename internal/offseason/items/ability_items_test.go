package items_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/items"
	"baseball-sim/internal/offseason/offseasontest"
)

// e193 are the story's six ability items (E19.3).
var e193 = []string{"capsule_gift", "signature_move", "pitchers_secret", "glove_relic", "heirloom", "clutch_inheritance"}

// fakeHopper is a latest reset of two players: hp1 and hp2 both hold
// Moonshot (hp1, the lowest ID, is its holder), hp2 also Strikeout Artist.
type fakeHopper struct{}

func (fakeHopper) LastReset() ([]offseason.HopperPlayer, bool) {
	return []offseason.HopperPlayer{
		{ID: "hp2", Abilities: []domain.AbilityRef{{ID: "moonshot", Params: map[string]any{"x": 1.0}}, {ID: "strikeout_artist"}}},
		{ID: "hp1", Abilities: []domain.AbilityRef{{ID: "moonshot", Params: map[string]any{"x": 2.0}}}},
	}, true
}

// abilityContext is a 6-team fixture with the repo's abilities.
func abilityContext(t *testing.T, seed uint64) *offseason.Context {
	t.Helper()
	c := offseasontest.Context(t, seed, 6)
	c.Abilities = fullAbilities(t)
	return c
}

// item is a registered E19.3 item.
func item(t *testing.T, id string) offseason.Item {
	t.Helper()
	it, ok := repoRegistry(t).Get(id)
	if !ok {
		t.Fatalf("%s isn't registered", id)
	}
	return it
}

// giveAll makes p hold ids (cap lifted), generated in season 0.
func giveAll(c *offseason.Context, p domain.PlayerID, ids ...string) {
	pl := c.League.Player(p)
	for _, id := range ids {
		if !c.Holds(p, id) {
			pl.Abilities = append(pl.Abilities, domain.AbilityRef{ID: id})
			pl.AbilityMeta = append(pl.AbilityMeta, offseason.AbilityMeta{Source: offseason.SourceGenerated})
		}
	}
}

// setStats replaces the team's players' stats with set(p) for each.
func setStats(c *offseason.Context, team domain.TeamID, set func(p *offseason.PlayerStats)) {
	for i := range c.Stats.Players {
		if c.Stats.Players[i].TeamID == team {
			set(&c.Stats.Players[i])
		}
	}
}

// learned applies it to team and returns the one ability change.
func learned(t *testing.T, c *offseason.Context, it offseason.Item, team domain.TeamID) offseason.Change {
	t.Helper()
	changes := offseasontest.Apply(t, c, it, team)
	if len(changes) != 1 || changes[0].Kind != offseason.ChangeAbility {
		t.Fatalf("%s: changes %+v, want one ability change", it.Meta().ID, changes)
	}
	ch := changes[0]
	p := c.League.Player(ch.PlayerID)
	last := p.Abilities[len(p.Abilities)-1]
	meta := p.AbilityMeta[len(p.AbilityMeta)-1]
	if last.ID != ch.Targets.Ability || meta.Source != it.Meta().ID || meta.AcquiredSeason != c.SeasonNumber {
		t.Errorf("%s: player now has %+v (%+v), change says %s", it.Meta().ID, last, meta, ch.Targets.Ability)
	}
	if !slices.Equal(ch.After.Abilities, abilityIDs(p)) || slices.Contains(ch.Before.Abilities, ch.Targets.Ability) {
		t.Errorf("%s: before %v after %v", it.Meta().ID, ch.Before.Abilities, ch.After.Abilities)
	}
	return ch
}

func abilityIDs(p *offseason.Player) []string {
	var out []string
	for _, a := range p.Abilities {
		out = append(out, a.ID)
	}
	return out
}

const team = domain.TeamID("T06")

func TestE193ItemsShip(t *testing.T) {
	want := map[string]struct{ name, tags, faction string }{
		"capsule_gift":       {"Capsule Gift", "oddity", "Accord League"},
		"signature_move":     {"Signature Move", "power,contact,speed", "NovaCast"},
		"pitchers_secret":    {"Pitcher's Secret", "pitching,control", "Phreak Show"},
		"glove_relic":        {"Glove Relic", "defense", "Church of the Infinite Inning"},
		"heirloom":           {"Heirloom", "oddity", "Order of the Horsehide"},
		"clutch_inheritance": {"Clutch Inheritance", "clutch", "Synthexa"},
	}
	r := repoRegistry(t)
	for _, id := range e193 {
		it, ok := r.Get(id)
		if !ok {
			t.Errorf("%s missing", id)
			continue
		}
		m, w := it.Meta(), want[id]
		if m.Name != w.name || strings.Join(m.Tags, ",") != w.tags || m.Faction != w.faction || m.Kind != offseason.KindAbility ||
			m.Pool != offseason.PoolCandidate || m.Origin == "" || m.Description == "" || r.Impl(id) != offseason.ImplCode {
			t.Errorf("%s: %+v", id, m)
		}
	}
}

// The constant tables name real abilities, and every fielder ability has
// a Glove Relic decision.
func TestAbilityItemTables(t *testing.T) {
	abs := fullAbilities(t)
	exists := func(id string) {
		if _, ok := abs.Info(id); !ok {
			t.Errorf("%s isn't an ability", id)
		}
	}
	for _, s := range items.SignatureSkills {
		if len(s.Abilities) == 0 {
			t.Errorf("%s maps to nothing", s.Attr)
		}
		for _, id := range s.Abilities {
			exists(id)
		}
	}
	for _, id := range append(slices.Clone(items.ClutchSet), "clutch_gene") {
		exists(id)
	}
	for _, id := range abs.IDs() {
		info, _ := abs.Info(id)
		if info.Owner != abilities.OwnerFielder {
			continue
		}
		if _, ok := items.GloveFits[id]; !ok && !slices.Contains(items.GloveEveryPosition, id) {
			t.Errorf("fielder ability %s has no Glove Relic decision (GloveFits or GloveEveryPosition)", id)
		}
	}
	for id := range items.GloveFits {
		exists(id)
	}
}

func TestCapsuleGift(t *testing.T) {
	c := abilityContext(t, 3)
	ch := learned(t, c, item(t, "capsule_gift"), team)
	if c.League.Player(ch.PlayerID).TeamID != team {
		t.Errorf("gave to %s, not on %s", ch.PlayerID, team)
	}
	// Over 50 seeds it reaches more than one player and ability.
	players, abs := map[domain.PlayerID]bool{}, map[string]bool{}
	for seed := range uint64(50) {
		c := abilityContext(t, seed)
		ch := learned(t, c, item(t, "capsule_gift"), team)
		players[ch.PlayerID], abs[ch.Targets.Ability] = true, true
	}
	if len(players) < 2 || len(abs) < 2 {
		t.Errorf("%d players, %d abilities over 50 seeds", len(players), len(abs))
	}
	// Everything held (cap lifted): ineligible, and nothing changes.
	c = abilityContext(t, 3)
	c.Caps.Abilities = 100
	for _, p := range c.Members(team, offseason.AmongAll) {
		giveAll(c, p, c.AllReceivable(p)...)
	}
	if item(t, "capsule_gift").Eligible(c, team) || len(offseasontest.Apply(t, c, item(t, "capsule_gift"), team)) != 0 {
		t.Error("eligible with nothing left to learn")
	}
}

// The story's worked example: the best OPS is the shortstop's; Power and
// Gap tie at 71 and Power comes first; they hold Moonshot.
func TestSignatureMoveWorkedExample(t *testing.T) {
	c := abilityContext(t, 3)
	ss, p := slot(c, team, domain.PosSS), slot(c, team, domain.PosP)
	setStats(c, team, func(s *offseason.PlayerStats) {
		*s = offseason.PlayerStats{PlayerID: s.PlayerID, TeamID: team, AB: 1000, H: 200}
		if s.PlayerID == ss {
			s.H = 456 // OPS .912
		}
	})
	pl := c.League.Player(ss)
	for attr, v := range map[domain.AttrID]int{domain.Contact: 58, domain.Power: 71, domain.Eye: 49, domain.AvoidK: 52,
		domain.Gap: 71, domain.Speed: 44, domain.Clutch: 60} {
		pl.Attrs.Set(attr, v)
	}
	giveAll(c, ss, "moonshot")
	ch := learned(t, c, item(t, "signature_move"), team)
	if ch.PlayerID != ss || !slices.Contains([]string{"hydraulic_swing", "showboat"}, ch.Targets.Ability) {
		t.Errorf("%s learned %s", ch.PlayerID, ch.Targets.Ability)
	}

	// The pitcher has the best OPS and Speed is their best skill: Speed
	// Demon isn't drawable for pitchers, so Power (next) decides.
	c = abilityContext(t, 3)
	setStats(c, team, func(s *offseason.PlayerStats) {
		*s = offseason.PlayerStats{PlayerID: s.PlayerID, TeamID: team, AB: 1000, H: 200}
		if s.PlayerID == p {
			s.H = 456
		}
	})
	pl = c.League.Player(p)
	for _, a := range domain.AllAttrs() {
		if a.Min >= 0 {
			pl.Attrs.Set(a.ID, 30)
		}
	}
	pl.Attrs.Set(domain.Speed, 90)
	pl.Attrs.Set(domain.Power, 80)
	ch = learned(t, c, item(t, "signature_move"), team)
	if ch.PlayerID != p || !slices.Contains([]string{"hydraulic_swing", "moonshot", "showboat"}, ch.Targets.Ability) {
		t.Errorf("pitcher case: %s learned %s", ch.PlayerID, ch.Targets.Ability)
	}

	// The best hitter holds every mapped ability: the next by OPS learns.
	c = abilityContext(t, 3)
	c.Caps.Abilities = 100
	order := c.ByStat(team, offseason.AmongAll, "ops", offseason.OrderHighest)
	for _, s := range items.SignatureSkills {
		giveAll(c, order[0], c.Receivable(order[0], s.Abilities)...)
	}
	if ch := learned(t, c, item(t, "signature_move"), team); ch.PlayerID != order[1] {
		t.Errorf("skip case: %s learned, want %s", ch.PlayerID, order[1])
	}
}

func TestPitchersSecret(t *testing.T) {
	c := abilityContext(t, 5)
	p := slot(c, team, domain.PosP)
	ch := learned(t, c, item(t, "pitchers_secret"), team)
	info, _ := c.Abilities.Info(ch.Targets.Ability)
	if ch.PlayerID != p || info.Owner != abilities.OwnerPitcher {
		t.Errorf("%s learned %s (%s)", ch.PlayerID, ch.Targets.Ability, info.Owner)
	}
	// The pitcher holds every pitching ability: not eligible, no fallthrough.
	c = abilityContext(t, 5)
	c.Caps.Abilities = 100
	for _, id := range c.AllReceivable(p) {
		if info, _ := c.Abilities.Info(id); info.Owner == abilities.OwnerPitcher {
			giveAll(c, p, id)
		}
	}
	if item(t, "pitchers_secret").Eligible(c, team) || len(offseasontest.Apply(t, c, item(t, "pitchers_secret"), team)) != 0 {
		t.Error("eligible with every pitching ability held")
	}
}

// everywhere gives the whole team the every-position fielder abilities
// (E24.5), so only the position-bound ones are left to learn.
func everywhere(c *offseason.Context) {
	for _, s := range c.League.Team(team).Lineup {
		giveAll(c, s.PlayerID, items.GloveEveryPosition...)
	}
}

// Fewest errors first, ties by most chances; with the every-position
// abilities held, the catcher fits nothing and is skipped; the ability
// fits the position. Without them held, the catcher learns one.
func TestGloveRelic(t *testing.T) {
	c := abilityContext(t, 7)
	catcher, ss, lf := slot(c, team, domain.PosC), slot(c, team, domain.PosSS), slot(c, team, domain.PosLF)
	everywhere(c)
	setStats(c, team, func(s *offseason.PlayerStats) {
		*s = offseason.PlayerStats{PlayerID: s.PlayerID, TeamID: team, Errors: 9, Chances: 100}
		switch s.PlayerID {
		case catcher:
			s.Errors = 0
		case ss:
			s.Errors, s.Chances = 1, 200
		case lf:
			s.Errors, s.Chances = 1, 300 // same errors, more chances: first
		}
	})
	ch := learned(t, c, item(t, "glove_relic"), team)
	if ch.PlayerID != lf || ch.Targets.Ability != "cannon_arm" {
		t.Errorf("%s learned %s, want the left fielder and cannon_arm", ch.PlayerID, ch.Targets.Ability)
	}
	// The left fielder holds Cannon Arm already: the shortstop, Human Vacuum.
	c = abilityContext(t, 7)
	setStats(c, team, func(s *offseason.PlayerStats) {
		*s = offseason.PlayerStats{PlayerID: s.PlayerID, TeamID: team, Errors: 9, Chances: 100}
		switch s.PlayerID {
		case catcher:
			s.Errors = 0
		case ss:
			s.Errors, s.Chances = 1, 200
		case lf:
			s.Errors, s.Chances = 1, 300
		}
	})
	everywhere(c)
	giveAll(c, lf, "cannon_arm")
	if ch := learned(t, c, item(t, "glove_relic"), team); ch.PlayerID != ss || ch.Targets.Ability != "human_vacuum" {
		t.Errorf("%s learned %s, want the shortstop and human_vacuum", ch.PlayerID, ch.Targets.Ability)
	}
	// Nobody holds them: the catcher, with the fewest errors, learns one.
	c = abilityContext(t, 7)
	setStats(c, team, func(s *offseason.PlayerStats) {
		*s = offseason.PlayerStats{PlayerID: s.PlayerID, TeamID: team, Errors: 9, Chances: 100}
		if s.PlayerID == catcher {
			s.Errors = 0
		}
	})
	if ch := learned(t, c, item(t, "glove_relic"), team); ch.PlayerID != catcher || !slices.Contains(items.GloveEveryPosition, ch.Targets.Ability) {
		t.Errorf("%s learned %s, want the catcher and an every-position ability", ch.PlayerID, ch.Targets.Ability)
	}
}

func TestClutchInheritance(t *testing.T) {
	c := abilityContext(t, 9)
	cf, p := slot(c, team, domain.PosCF), slot(c, team, domain.PosP)
	setStats(c, team, func(s *offseason.PlayerStats) {
		s.RBIOneRun = 1
		if s.PlayerID == cf {
			s.RBIOneRun = 12
		}
	})
	if ch := learned(t, c, item(t, "clutch_inheritance"), team); ch.PlayerID != cf || ch.Targets.Ability != "clutch_gene" {
		t.Errorf("%s learned %s", ch.PlayerID, ch.Targets.Ability)
	}
	// They hold Clutch Gene: one of the clutch set (no pitcher-only one).
	c = abilityContext(t, 9)
	setStats(c, team, func(s *offseason.PlayerStats) {
		s.RBIOneRun = 1
		if s.PlayerID == cf {
			s.RBIOneRun = 12
		}
	})
	giveAll(c, cf, "clutch_gene")
	ch := learned(t, c, item(t, "clutch_inheritance"), team)
	if ch.PlayerID != cf || !slices.Contains(items.ClutchSet, ch.Targets.Ability) || ch.Targets.Ability == "bases_loaded_calm" {
		t.Errorf("%s learned %s", ch.PlayerID, ch.Targets.Ability)
	}
	// They hold everything: the next by one-run RBI (the pitcher, here).
	c = abilityContext(t, 9)
	c.Caps.Abilities = 100
	setStats(c, team, func(s *offseason.PlayerStats) {
		s.RBIOneRun = 1
		switch s.PlayerID {
		case cf:
			s.RBIOneRun = 12
		case p:
			s.RBIOneRun = 8
		}
	})
	giveAll(c, cf, append([]string{"clutch_gene"}, items.ClutchSet...)...)
	if ch := learned(t, c, item(t, "clutch_inheritance"), team); ch.PlayerID != p || ch.Targets.Ability != "clutch_gene" {
		t.Errorf("skip case: %s learned %s", ch.PlayerID, ch.Targets.Ability)
	}
}

func TestHeirloom(t *testing.T) {
	it := item(t, "heirloom")
	c := abilityContext(t, 11)
	before := c.League.Clone()
	if it.Eligible(c, team) {
		t.Error("eligible before any Hopper reset")
	}
	if _, err := it.ChooseTargets(c, team, offseasontest.Stream(c, team, "heirloom")); err == nil {
		t.Error("chose targets before any Hopper reset")
	}
	if !reflect.DeepEqual(before, c.League) {
		t.Error("the league changed")
	}

	c.Hopper = fakeHopper{}
	ch := learned(t, c, it, team)
	if !slices.Contains([]string{"moonshot", "strikeout_artist"}, ch.Targets.Ability) {
		t.Fatalf("learned %s, not from the reset", ch.Targets.Ability)
	}
	got := c.League.Player(ch.PlayerID).Abilities
	ref := got[len(got)-1]
	from := ch.After.Extra["fromPlayerId"]
	switch ch.Targets.Ability {
	case "moonshot": // hp1 is the lowest ID holding it: their params
		if from != "hp1" || ref.Params["x"] != 2.0 {
			t.Errorf("moonshot from %v with %v", from, ref.Params)
		}
	case "strikeout_artist":
		if from != "hp2" || ref.Params != nil {
			t.Errorf("strikeout_artist from %v with %v", from, ref.Params)
		}
	}
	// The holders keep theirs: the history is read-only.
	if players, _ := (fakeHopper{}).LastReset(); len(players[1].Abilities) != 1 {
		t.Error("the holder lost the ability")
	}
}

// A fourth ability forgets the oldest (lowest acquired season, then slot)
// and the change says which.
func TestAbilityItemCap(t *testing.T) {
	c := abilityContext(t, 13)
	c.SeasonNumber = 4
	ss := slot(c, team, domain.PosSS)
	setStats(c, team, func(s *offseason.PlayerStats) {
		*s = offseason.PlayerStats{PlayerID: s.PlayerID, TeamID: team, AB: 1000, H: 200}
		if s.PlayerID == ss {
			s.H = 456
		}
	})
	pl := c.League.Player(ss)
	pl.Abilities = []domain.AbilityRef{{ID: "speed_demon"}, {ID: "night_owl"}, {ID: "third_eye"}}
	pl.AbilityMeta = []offseason.AbilityMeta{{AcquiredSeason: 2, Source: "x"}, {AcquiredSeason: 1, Source: "y"}, {AcquiredSeason: 1, Source: "z"}}
	ch := learned(t, c, item(t, "signature_move"), team)
	if ch.Targets.Params["forgot"] != "night_owl" || len(pl.Abilities) != 3 || c.Holds(ss, "night_owl") {
		t.Errorf("forgot %v, now %v", ch.Targets.Params["forgot"], abilityIDs(pl))
	}
}

// Over many leagues, every ability item only teaches its own team's
// players abilities from their draw group that they lack, never past the
// cap, and changes nothing else.
func TestAbilityItemsBoonsOnly(t *testing.T) {
	n := 200
	if testing.Short() {
		n = 20
	}
	abs := negativeAbilities(t)
	for seed := range uint64(n) {
		for _, id := range e193 {
			c := offseasontest.Context(t, seed, 6)
			c.Abilities, c.Hopper = abs, negativeHopper{}
			before := c.League.Clone()
			tm := c.League.Teams[int(seed)%6].ID
			for _, ch := range offseasontest.Apply(t, c, item(t, id), tm) {
				if ch.Targets.Ability == "test_negative" {
					t.Fatalf("seed %d %s: gave a negative ability", seed, id)
				}
			}
			for pid, p := range c.League.Players {
				b := before.Players[pid]
				if p.TeamID != tm && !reflect.DeepEqual(p, b) {
					t.Fatalf("seed %d %s: player %s of another team changed", seed, id, pid)
				}
				if len(p.Abilities) > offseason.DefaultCaps.Abilities {
					t.Fatalf("seed %d %s: %s has %d abilities", seed, id, pid, len(p.Abilities))
				}
				seen := map[string]bool{}
				drawable := abs.Drawable(c.DrawGroup(pid))
				for _, a := range p.Abilities {
					if seen[a.ID] {
						t.Fatalf("seed %d %s: %s holds %s twice", seed, id, pid, a.ID)
					}
					seen[a.ID] = true
					if !slices.ContainsFunc(b.Abilities, func(x domain.AbilityRef) bool { return x.ID == a.ID }) && !slices.Contains(drawable, a.ID) {
						t.Fatalf("seed %d %s: %s got %s outside their draw group", seed, id, pid, a.ID)
					}
				}
				// Nothing but abilities changes.
				x, y := *p, *b
				x.Abilities, y.Abilities, x.AbilityMeta, y.AbilityMeta, x.Dirty, y.Dirty = nil, nil, nil, nil, false, false
				if !reflect.DeepEqual(x, y) {
					t.Fatalf("seed %d %s: %s changed more than abilities", seed, id, pid)
				}
			}
			if !reflect.DeepEqual(teams(before), teams(c.League)) {
				t.Fatalf("seed %d %s: a team changed", seed, id)
			}
		}
	}
}

func teams(l *offseason.League) []domain.Team {
	var out []domain.Team
	for _, t := range l.Teams {
		out = append(out, t.Team)
	}
	return out
}

// negativeHopper's reset holds the negative test ability: Heirloom must
// still never give it.
type negativeHopper struct{}

func (negativeHopper) LastReset() ([]offseason.HopperPlayer, bool) {
	return []offseason.HopperPlayer{{ID: "hp1", Abilities: []domain.AbilityRef{{ID: "test_negative"}, {ID: "moonshot"}, {ID: "strikeout_artist"}}}}, true
}

// negativeAbilities is the repo's abilities plus a negative one drawable
// by everyone, if the catalog allowed it.
func negativeAbilities(t *testing.T) *abilities.Registry {
	t.Helper()
	dir := "../../../content/abilities"
	files := fstest.MapFS{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = &fstest.MapFile{Data: b}
	}
	files["zz_negative.yaml"] = &fstest.MapFile{Data: []byte(`- id: test_negative
  name: "Test Negative"
  description: "-5 Contact."
  faction: Synthexa
  origin: "A test."
  version: 1
  polarity: negative
  owner: batter
  trigger: PlateAppearanceStart
  condition: "actor.IsBatter"
  effects:
    - modifier: { attr: Contact, op: add, amount: -5, duration: ThisPA }
  proc_chance: 1.0
  narration_key: ability.clutch_gene.trigger
  announce: none
  importance: 1
`)}
	c, err := simcfg.Load("../../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := abilities.Load(files, abilities.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := abilities.NewRegistry(cat)
	if err != nil {
		t.Fatal(err)
	}
	if info, ok := reg.Info("test_negative"); !ok || info.Polarity != "negative" {
		t.Fatal("the negative test ability didn't load")
	}
	return reg
}

// Applying each item twice on fresh copies gives identical changes, and
// no faction or origin reaches a change.
func TestAbilityItemsDeterministicAndNoLore(t *testing.T) {
	r := repoRegistry(t)
	for _, id := range e193 {
		run := func() []byte {
			c := abilityContext(t, 17)
			c.Hopper = fakeHopper{}
			changes := offseasontest.Apply(t, c, item(t, id), team)
			b, err := json.Marshal(changes)
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		a, b := run(), run()
		if string(a) != string(b) {
			t.Errorf("%s: two runs differ", id)
		}
		it, _ := r.Get(id)
		m := it.Meta()
		if strings.Contains(string(a), m.Faction) || strings.Contains(string(a), m.Origin) {
			t.Errorf("%s: the change carries lore: %s", id, a)
		}
	}
}
