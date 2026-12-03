package offseason_test

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

const validItem = `
- id: x
  name: "X"
  description: "A test item."
  kind: upgrade
  tags: [contact]
  faction: Gulp
  origin: "A test."
  target:
    pick: stat
    stat: ops
    order: lowest
  effects:
    - { attr: Contact, add: 5 }
`

func loadItems(y string) (*offseason.ItemCatalog, error) {
	return offseason.LoadItems(fstest.MapFS{"a.yaml": &fstest.MapFile{Data: []byte(y)}})
}

// One failing case per validation rule, each naming file, line and id.
func TestLoadItemsValidation(t *testing.T) {
	if _, err := loadItems(validItem); err != nil {
		t.Fatalf("valid: %v", err)
	}
	for name, c := range map[string]struct{ old, new, want string }{
		"unknown key":         {"kind: upgrade", "kind: upgrade\n  colour: red", "unknown key colour"},
		"unknown target key":  {"order: lowest", "order: lowest\n    how: fast", "unknown key target.how"},
		"unknown effect key":  {"add: 5 }", "add: 5, mul: 2 }", "unknown key effects.mul"},
		"bad id":              {"id: x", "id: X-1", "id \"X-1\""},
		"no name":             {`name: "X"`, `name: ""`, "name and description"},
		"no origin":           {`origin: "A test."`, `origin: ""`, "origin is required"},
		"faction":             {"faction: Gulp", "faction: Pepsi", "faction \"Pepsi\""},
		"minor sponsor ok":    {"faction: Gulp", "faction: Gulp", ""},
		"version":             {"kind: upgrade", "kind: upgrade\n  version: -1", "version -1"},
		"kind needs code":     {"kind: upgrade", "kind: ability", "a data item is upgrade or team"},
		"pool":                {"kind: upgrade", "kind: upgrade\n  pool: lottery", "pool \"lottery\""},
		"no tags":             {"tags: [contact]", "tags: []", "tags: 0"},
		"unknown tag":         {"tags: [contact]", "tags: [moxie]", "tag \"moxie\""},
		"repeated tag":        {"tags: [contact]", "tags: [contact, contact]", "tag \"contact\": repeated"},
		"bad pick":            {"pick: stat", "pick: vibes", "target.pick \"vibes\""},
		"among for role":      {"pick: stat\n    stat: ops\n    order: lowest", "pick: role\n    among: all", "target.among \"all\": not with pick role"},
		"unknown stat":        {"stat: ops", "stat: vibes", "target.stat \"vibes\""},
		"stat without pick":   {"pick: stat", "pick: random", "target.stat: only with pick stat"},
		"unknown attr":        {"pick: stat\n    stat: ops", "pick: attr\n    attr: Moxie", "target.attr \"Moxie\""},
		"no order":            {"    order: lowest\n", "", "target.order \"\""},
		"count 10":            {"order: lowest", "order: lowest\n    count: 10", "target.count 10"},
		"count with everyone": {"pick: stat\n    stat: ops\n    order: lowest", "pick: everyone\n    count: 2", "target.count: not with pick everyone"},
		"fallback":            {"order: lowest", "order: lowest\n    fallback: best", "target.fallback \"best\""},
		"no effects":          {"  effects:\n    - { attr: Contact, add: 5 }\n", "  effects: []\n", "effects: 0"},
		"five effects":        {"- { attr: Contact, add: 5 }", "- { attr: Contact, add: 5 }\n    - { attr: Eye, add: 1 }\n    - { attr: Power, add: 1 }\n    - { attr: Gap, add: 1 }\n    - { attr: Speed, add: 1 }", "effects: 5"},
		"unknown effect attr": {"attr: Contact", "attr: Moxie", "attribute \"Moxie\""},
		"platoon":             {"attr: Contact", "attr: VsLHP", "VsLHP runs -15 to 15"},
		"add 0":               {"add: 5", "add: 0", "add 0"},
		"add 11":              {"add: 5", "add: 11", "add 11"},
		"attr twice":          {"- { attr: Contact, add: 5 }", "- { attr: Contact, add: 5 }\n    - { attr: Contact, add: 1 }", "Contact twice"},
	} {
		y := strings.Replace(validItem, c.old, c.new, 1)
		if c.want == "" {
			if _, err := loadItems(strings.Replace(validItem, "faction: Gulp", "faction: Safe-T Mutual", 1)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if y == validItem {
			t.Fatalf("%s: the replacement didn't apply", name)
		}
		_, err := loadItems(y)
		if err == nil || !strings.Contains(err.Error(), "a.yaml:2 ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want a.yaml:2 … %s)", name, err, c.want)
		}
	}
	if _, err := loadItems(validItem + strings.TrimPrefix(validItem, "\n")); err == nil || !strings.Contains(err.Error(), "duplicate id") {
		t.Errorf("duplicate: %v", err)
	}
}

// clashItem is a test code item.
type clashItem struct{ offseason.Base }

func (clashItem) Eligible(*offseason.Context, domain.TeamID) bool { return false }
func (clashItem) ChooseTargets(*offseason.Context, domain.TeamID, *rand.Rand) (offseason.Targets, error) {
	return offseason.Targets{}, offseason.ErrNoTarget
}
func (clashItem) Apply(*offseason.Context, domain.TeamID, offseason.Targets) ([]offseason.Change, error) {
	return nil, offseason.ErrNoTarget
}

func testMeta(id string) offseason.Meta {
	return offseason.Meta{ID: id, Name: "T", Description: "A test.", Kind: offseason.KindUpgrade, Tags: []string{"oddity"},
		Faction: "unaffiliated", Origin: "A test.", Version: 1}
}

func TestRegistryRules(t *testing.T) {
	offseason.Register(clashItem{offseason.Base{M: testMeta("x")}})
	cat, err := loadItems(validItem)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := offseason.NewRegistry(cat); err == nil || !strings.Contains(err.Error(), "both a data and a code item: x") {
		t.Errorf("clash: %v", err)
	}
	mustPanic := func(name string, f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s: no panic", name)
			}
		}()
		f()
	}
	mustPanic("duplicate", func() { offseason.Register(clashItem{offseason.Base{M: testMeta("x")}}) })
	bad := testMeta("bad_faction")
	bad.Faction = "Pepsi"
	mustPanic("bad meta", func() { offseason.Register(clashItem{offseason.Base{M: bad}}) })
	set := testMeta("bad_settlement")
	set.Kind, set.Pool = offseason.KindSettlement, offseason.PoolCandidate
	mustPanic("settlement as a candidate", func() { offseason.Register(clashItem{offseason.Base{M: set}}) })

	// A settlement defaults to the settlement pool, never a candidate.
	s := testMeta("test_settlement")
	s.Kind = offseason.KindSettlement
	offseason.Register(clashItem{offseason.Base{M: s}})
	r, err := offseason.NewRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(r.Pool(offseason.PoolCandidate), "test_settlement") || !slices.Contains(r.Pool(offseason.PoolSettlement), "test_settlement") {
		t.Errorf("pools: %v / %v", r.Pool(offseason.PoolCandidate), r.Pool(offseason.PoolSettlement))
	}
}

// fixture is a 6-team context and team T06's players by position.
func fixture(t *testing.T) (*offseason.Context, domain.TeamID, map[domain.Position]domain.PlayerID) {
	t.Helper()
	c := offseasontest.Context(t, 9, 6)
	team := domain.TeamID("T06")
	by := map[domain.Position]domain.PlayerID{}
	for _, s := range c.League.Team(team).Lineup {
		by[s.Position] = s.PlayerID
	}
	return c, team, by
}

func TestRaise(t *testing.T) {
	for _, c := range []struct {
		name          string
		gen, cur, add int
		want          int
		ok            bool
	}{
		{"room", 40, 40, 5, 45, true},
		{"clamped to +15", 40, 52, 5, 55, true},
		{"at the cap", 40, 55, 5, 55, false},
		{"above the cap (a swap)", 40, 70, 5, 70, false},
		{"attribute max", 95, 98, 5, 100, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, _, by := fixture(t)
			p := ctx.League.Player(by[domain.PosC])
			p.Generated.Set(domain.Contact, c.gen)
			p.Attrs.Set(domain.Contact, c.cur)
			ch, ok := ctx.Raise(p.ID, []offseason.AttrAdd{{Attr: domain.Contact, Amount: c.add}})
			if ok != c.ok || p.Attrs.Get(domain.Contact) != c.want || p.Dirty != c.ok {
				t.Errorf("ok %v, Contact %d, dirty %v", ok, p.Attrs.Get(domain.Contact), p.Dirty)
			}
			if ok && (ch.Before.Attrs["Contact"] != c.cur || ch.After.Attrs["Contact"] != c.want) {
				t.Errorf("change %+v", ch)
			}
		})
	}
}

func TestSetAttrs(t *testing.T) {
	c, team, by := fixture(t)
	p := c.League.Player(by[domain.PosC])
	p.Generated.Set(domain.Power, 40)
	p.Attrs.Set(domain.Power, 45)
	// The receiver: capped at 55, never lowered.
	if _, err := c.SetAttrs(p.ID, []offseason.AttrValue{{Attr: domain.Power, Value: 90}}, true, team); err != nil || p.Attrs.Get(domain.Power) != 55 {
		t.Errorf("capped copy: %d %v", p.Attrs.Get(domain.Power), err)
	}
	if _, err := c.SetAttrs(p.ID, []offseason.AttrValue{{Attr: domain.Power, Value: 30}}, true, team); !errors.Is(err, offseason.ErrNotABoon) || p.Attrs.Get(domain.Power) != 55 {
		t.Errorf("lowering the receiver: %d %v", p.Attrs.Get(domain.Power), err)
	}
	// Another team's player may go down (a swap), uncapped.
	other := c.League.Team("T01").Lineup[0].PlayerID
	if _, err := c.SetAttrs(other, []offseason.AttrValue{{Attr: domain.Power, Value: 3}}, false, team); err != nil || c.League.Player(other).Attrs.Get(domain.Power) != 3 {
		t.Errorf("the other side: %v", err)
	}
}

func TestGiveAbility(t *testing.T) {
	c, _, by := fixture(t)
	ids := c.Abilities.IDs() // the code abilities: cannon_arm, grudge_holder
	p := c.League.Player(by[domain.PosC])
	p.Abilities = []domain.AbilityRef{{ID: "a_old"}, {ID: "b_older"}, {ID: "c_new"}}
	p.AbilityMeta = []offseason.AbilityMeta{{AcquiredSeason: 2, Source: "x"}, {AcquiredSeason: 0, Source: offseason.SourceGenerated}, {AcquiredSeason: 0, Source: offseason.SourceGenerated}}
	ch, err := c.GiveAbility(p.ID, ids[0], "test_item")
	if err != nil {
		t.Fatal(err)
	}
	// At 3, the oldest goes: AcquiredSeason 0, the lower slot (b_older).
	if got := []string{p.Abilities[0].ID, p.Abilities[1].ID, p.Abilities[2].ID}; !slices.Equal(got, []string{"a_old", "c_new", ids[0]}) {
		t.Errorf("abilities %v", got)
	}
	if ch.Targets.Params["forgot"] != "b_older" || p.AbilityMeta[2] != (offseason.AbilityMeta{AcquiredSeason: 1, Source: "test_item"}) {
		t.Errorf("change %+v, meta %+v", ch, p.AbilityMeta)
	}
	if _, err := c.GiveAbility(p.ID, ids[0], "x"); !errors.Is(err, offseason.ErrAbilityHeld) {
		t.Errorf("held: %v", err)
	}
	if _, err := c.GiveAbility(p.ID, "no_such", "x"); !errors.Is(err, offseason.ErrNoTarget) {
		t.Errorf("unknown: %v", err)
	}
	if len(p.Abilities) != 3 || len(p.AbilityMeta) != 3 {
		t.Errorf("cap broken: %d", len(p.Abilities))
	}
}

func TestPitches(t *testing.T) {
	c, _, by := fixture(t)
	p := c.League.Player(by[domain.PosP])
	for _, k := range []domain.PitchKind{domain.PitchSlider, domain.PitchCurve, domain.PitchChangeup, domain.PitchSinker} {
		if _, err := c.AddPitch(p.ID, domain.PitchType{Kind: k, Grade: 40, Usage: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.AddPitch(p.ID, domain.PitchType{Kind: domain.PitchCutter, Grade: 40, Usage: 1}); !errors.Is(err, offseason.ErrPitchCap) {
		t.Errorf("a 6th pitch: %v", err)
	}
	if _, err := c.AddPitch(p.ID, domain.PitchType{Kind: domain.PitchSlider, Grade: 40, Usage: 1}); !errors.Is(err, offseason.ErrNoTarget) {
		t.Errorf("a pitch it throws: %v", err)
	}
	if _, err := c.SetPitchGrade(p.ID, domain.PitchSlider, 130); err != nil || p.Pitches[1].Grade != 100 {
		t.Errorf("grade %d %v", p.Pitches[1].Grade, err)
	}
	if _, err := c.SetPitchGrade(p.ID, domain.PitchSlider, 90); !errors.Is(err, offseason.ErrNoTarget) {
		t.Errorf("lowering a grade: %v", err)
	}
}

func TestLineupAndAbove(t *testing.T) {
	c, team, _ := fixture(t)
	tm := c.League.Team(team)
	lineup := tm.Lineup
	lineup[0], lineup[8] = lineup[8], lineup[0]
	ch, err := c.SetLineup(team, lineup)
	if err != nil || ch.Kind != offseason.ChangeLineup || !tm.Dirty || tm.Lineup != lineup {
		t.Errorf("lineup %+v %v", ch, err)
	}
	bad := lineup
	bad[0].PlayerID = c.League.Team("T01").Lineup[0].PlayerID
	if _, err := c.SetLineup(team, bad); err == nil {
		t.Error("a lineup with someone else's player")
	}
	if got := c.Above("T03"); !slices.Equal(got, []domain.TeamID{"T01", "T02"}) {
		t.Errorf("above T03: %v", got)
	}
	if got := c.Above("T01"); len(got) != 0 {
		t.Errorf("above the champion: %v", got)
	}
}

// Ties in ByStat are seeded: the same seed gives the same order, and the
// order isn't the input's.
func TestByStatTies(t *testing.T) {
	c, team, _ := fixture(t)
	for i := range c.Stats.Players {
		if c.Stats.Players[i].TeamID == team {
			c.Stats.Players[i].HR = 7
		}
	}
	a := c.ByStat(team, offseason.AmongAll, "hr", offseason.OrderHighest)
	b := c.ByStat(team, offseason.AmongAll, "hr", offseason.OrderHighest)
	if !slices.Equal(a, b) || slices.Equal(a, c.Members(team, offseason.AmongAll)) {
		t.Errorf("tied order %v", a)
	}
	if !c.StatAllZero(c.Members(team, offseason.AmongAll), "ability_triggers") || c.StatAllZero(a, "hr") {
		t.Error("StatAllZero")
	}
}

const multiItem = `
- id: m
  name: "M"
  description: "A test item."
  kind: team
  tags: [team]
  faction: Gulp
  origin: "A test."
  changes:
    - target: { pick: everyone }
      effects:
        - { attr: Clutch, add: 2 }
    - target: { pick: role, among: pitcher, requires_scaled: Stamina }
      effects:
        - { attr: Stamina, add: 5 }
`

// The E19.2 rules for multi-change items, requires_scaled and rest.
func TestLoadItemsChangesValidation(t *testing.T) {
	if _, err := loadItems(multiItem); err != nil {
		t.Fatalf("valid: %v", err)
	}
	for name, c := range map[string]struct{ old, new, want string }{
		"requires_scaled Contact": {"requires_scaled: Stamina", "requires_scaled: Contact", `target.requires_scaled "Contact": want Leadership, Stamina or Durability`},
		"bare Stamina":            {", requires_scaled: Stamina }", " }", "Stamina only matters to a player whose abilities scale with it"},
		"rest first":              {"pick: everyone }", "pick: rest }", "target.pick rest: not in an item's first change"},
		"requires_scaled first":   {"pick: everyone }", "pick: everyone, requires_scaled: Leadership }", "requires_scaled: not in an item's first change"},
		"rest with count":         {"pick: role, among: pitcher, requires_scaled: Stamina }", "pick: rest, count: 2, requires_scaled: Stamina }", "target.count: not with pick rest"},
		"unknown change key":      {"    - target: { pick: everyone }\n", "    - target: { pick: everyone }\n      when: later\n", "unknown key changes[1].when"},
		"unknown key in change":   {"requires_scaled: Stamina }", "requires_scaled: Stamina, nope: 1 }", "unknown key changes[2].target.nope"},
		"both forms":              {"  changes:", "  target: { pick: everyone }\n  effects:\n    - { attr: Clutch, add: 1 }\n  changes:", "both target/effects and changes"},
		"change numbered":         {"add: 5 }", "add: 11 }", "change 2: effect 1: add 11"},
	} {
		y := strings.Replace(multiItem, c.old, c.new, 1)
		if y == multiItem {
			t.Fatalf("%s: the replacement didn't apply", name)
		}
		_, err := loadItems(y)
		if err == nil || !strings.Contains(err.Error(), "a.yaml:2 m:") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want %q)", name, err, c.want)
		}
	}
}
