package items_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/offseasontest"
)

// e192 are the story's 20 items: 18 data and 2 code (E19.2).
var e192 = []string{
	"remedial_batting_clinic", "limb_lease_program", "sugar_water_sponsorship", "night_shift_bulbs", "laugh_track_confidence",
	"altitude_training", "monastery_retreat", "glove_blessing", "hover_hog_tune_up", "sleep_study", "premium_coverage",
	"batting_cage_arcade_pass", "deep_core_sample", "framing_seminar",
	"team_building_retreat", "matching_jackets", "commuter_rail_pass", "pep_talk_hologram",
	"gene_polish", "patch_notes_v2",
}

// e223 are E22.3's run-prevention items: offense tags, pitching or
// fielding raises.
var e223 = []string{"moonshot_insurance", "strike_zone_firmware", "ground_ball_bootcamp"}

func TestE192ItemsShip(t *testing.T) {
	r := repoRegistry(t)
	for _, id := range append(slices.Clone(e192), e223...) {
		it, ok := r.Get(id)
		if !ok {
			t.Errorf("%s missing", id)
			continue
		}
		m := it.Meta()
		if m.Name == "" || m.Description == "" || m.Faction == "" || m.Origin == "" || len(m.Tags) == 0 || m.Pool != offseason.PoolCandidate {
			t.Errorf("%s: %+v", id, m)
		}
	}
	if got, want := len(r.IDs()), len(e192)+len(e193)+len(e194)+len(e195)+len(e202)+len(e212)+len(e223); got != want {
		t.Errorf("%d items in the registry, want %d", got, want)
	}
}

// E22.3's items sit behind the common offense tags and raise only the
// pitching or the fielding: on 20 seeds of a 6-team league, every raise
// they make is to a Pitching or Fielding attribute, the pitching ones to
// the lineup's pitcher.
func TestE223ItemsRaiseRunPrevention(t *testing.T) {
	r := repoRegistry(t)
	offense := []string{"power", "contact", "eye", "clutch"}
	for _, id := range e223 {
		it, ok := r.Get(id)
		if !ok {
			t.Fatalf("%s missing", id)
		}
		if !slices.ContainsFunc(it.Meta().Tags, func(tag string) bool { return slices.Contains(offense, tag) }) {
			t.Errorf("%s: tags %v, want an offense tag", id, it.Meta().Tags)
		}
		raised := 0
		for seed := range uint64(20) {
			c := offseasontest.Context(t, seed, 6)
			for _, team := range c.League.Teams {
				pitcher := team.Pitcher()
				for _, ch := range offseasontest.Apply(t, c, it, team.ID) {
					for key, v := range ch.After.Attrs {
						def, _ := domain.AttrByKey(key)
						if v <= ch.Before.Attrs[key] {
							continue
						}
						raised++
						switch {
						case def.Group == domain.GroupPitching && ch.PlayerID == pitcher:
						case def.Group == domain.GroupFielding && ch.PlayerID != pitcher:
						default:
							t.Errorf("%s seed %d: %s raised on %s (pitcher %s)", id, seed, key, ch.PlayerID, pitcher)
						}
					}
				}
			}
		}
		if raised == 0 {
			t.Errorf("%s never raised anything", id)
		}
	}
}

// fullAbilities is the registry with the repo's data abilities (Workhorse,
// Second Wind, Captain... scale with an attribute), for requires_scaled.
func fullAbilities(t *testing.T) *abilities.Registry {
	t.Helper()
	c, err := simcfg.Load("../../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := abilities.LoadDir("../../../content/abilities", abilities.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := abilities.NewRegistry(cat)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// flat is a fixture whose team T06 has every 1-100 attribute at 50 with
// room 15, platoon 0, no abilities, and all-zero stats: each case sets
// only what decides it.
func flat(t *testing.T, seed uint64) (*offseason.Context, domain.TeamID, map[domain.Position]domain.PlayerID) {
	t.Helper()
	c := offseasontest.Context(t, seed, 6)
	c.Abilities = fullAbilities(t)
	team := domain.TeamID("T06")
	by := map[domain.Position]domain.PlayerID{}
	for _, s := range c.League.Team(team).Lineup {
		by[s.Position] = s.PlayerID
		p := c.League.Player(s.PlayerID)
		for _, d := range domain.AllAttrs() {
			if d.Min < 0 {
				p.Attrs.Set(d.ID, 0)
			} else {
				p.Attrs.Set(d.ID, 50)
			}
		}
		p.Generated = p.Attrs
		p.Abilities, p.AbilityMeta = nil, nil
	}
	for i := range c.Stats.Players {
		if st := &c.Stats.Players[i]; st.TeamID == team {
			*st = offseason.PlayerStats{PlayerID: st.PlayerID, TeamID: team, AB: 100}
		}
	}
	return c, team, by
}

func stat(c *offseason.Context, id domain.PlayerID) *offseason.PlayerStats {
	for i := range c.Stats.Players {
		if c.Stats.Players[i].PlayerID == id {
			return &c.Stats.Players[i]
		}
	}
	panic(id)
}

func give(c *offseason.Context, id domain.PlayerID, ability string) {
	p := c.League.Player(id)
	p.Abilities = append(p.Abilities, domain.AbilityRef{ID: ability})
	p.AbilityMeta = append(p.AbilityMeta, offseason.AbilityMeta{Source: offseason.SourceGenerated})
}

// deltas is each changed player's attribute deltas.
type deltas map[domain.PlayerID]map[string]int

func deltasOf(changes []offseason.Change) deltas {
	out := deltas{}
	for _, ch := range changes {
		d := map[string]int{}
		for k, a := range ch.After.Attrs {
			d[k] = a - ch.Before.Attrs[k]
		}
		out[ch.PlayerID] = d
	}
	return out
}

func apply(t *testing.T, c *offseason.Context, team domain.TeamID, id string) []offseason.Change {
	t.Helper()
	it, ok := repoRegistry(t).Get(id)
	if !ok {
		t.Fatalf("%s missing", id)
	}
	return offseasontest.Apply(t, c, it, team)
}

func nine(c *offseason.Context, team domain.TeamID, d map[string]int) deltas {
	out := deltas{}
	for _, p := range c.Members(team, offseason.AmongAll) {
		out[p] = maps.Clone(d)
	}
	return out
}

// Each item picks its target as specified and raises exactly its amounts,
// one ledger row per changed player (E19.2 §5.3).
func TestE192ItemTargets(t *testing.T) {
	for _, tc := range []struct {
		id    string
		setup func(c *offseason.Context, team domain.TeamID, by map[domain.Position]domain.PlayerID) deltas
	}{
		{"remedial_batting_clinic", func(c *offseason.Context, team domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			for _, p := range c.Members(team, offseason.AmongAll) {
				stat(c, p).H = 40
			}
			stat(c, by[domain.PosC]).H = 10
			return deltas{by[domain.PosC]: {"Contact": 5, "Eye": 3}}
		}},
		{"night_shift_bulbs", func(c *offseason.Context, team domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			stat(c, by[domain.Pos1B]).SO, stat(c, by[domain.PosSS]).SO, stat(c, by[domain.PosLF]).SO = 100, 90, 80
			return deltas{by[domain.Pos1B]: {"Eye": 4, "AvoidK": 3}, by[domain.PosSS]: {"Eye": 4, "AvoidK": 3}}
		}},
		{"laugh_track_confidence", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			stat(c, by[domain.PosLF]).LOB = 120
			return deltas{by[domain.PosLF]: {"Clutch": 8}}
		}},
		{"altitude_training", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			return deltas{by[domain.PosP]: {"Velocity": 4, "Composure": 2}}
		}},
		{"altitude_training", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			give(c, by[domain.PosP], "workhorse") // scales with Stamina: one row, three attributes
			return deltas{by[domain.PosP]: {"Velocity": 4, "Composure": 2, "Stamina": 5}}
		}},
		{"monastery_retreat", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			return deltas{by[domain.PosP]: {"Control": 5, "Composure": 3}}
		}},
		{"glove_blessing", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			stat(c, by[domain.Pos3B]).Errors = 14
			return deltas{by[domain.Pos3B]: {"Hands": 6, "Reaction": 2}}
		}},
		{"hover_hog_tune_up", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			c.League.Player(by[domain.PosRF]).Attrs.Set(domain.Speed, 20)
			return deltas{by[domain.PosRF]: {"Speed": 6, "Stealing": 4}}
		}},
		{"sleep_study", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			stat(c, by[domain.PosCF]).PA = 500
			return deltas{by[domain.PosCF]: {"Consistency": 10}} // nobody holds a Durability ability: skipped
		}},
		{"sleep_study", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			stat(c, by[domain.PosCF]).PA = 500
			give(c, by[domain.Pos2B], "second_wind")
			give(c, by[domain.PosLF], "second_wind")
			c.League.Player(by[domain.Pos2B]).Attrs.Set(domain.Durability, 60) // the holder with the most
			return deltas{by[domain.PosCF]: {"Consistency": 10}, by[domain.Pos2B]: {"Durability": 5}}
		}},
		{"premium_coverage", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			stat(c, by[domain.Pos2B]).HBP = 12
			give(c, by[domain.Pos2B], "second_wind")
			return deltas{by[domain.Pos2B]: {"Consistency": 8, "Clutch": 4, "Durability": 5}}
		}},
		{"deep_core_sample", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			stat(c, by[domain.PosLF]).WTFlyouts = 1
			return deltas{by[domain.PosLF]: {"Power": 6}}
		}},
		{"framing_seminar", func(c *offseason.Context, _ domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			return deltas{by[domain.PosC]: {"Framing": 5, "Blocking": 3}}
		}},
		{"team_building_retreat", func(c *offseason.Context, team domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			d := nine(c, team, map[string]int{"Clutch": 2})
			d[by[domain.PosP]]["Composure"] = 3
			return d
		}},
		{"matching_jackets", func(c *offseason.Context, team domain.TeamID, _ map[domain.Position]domain.PlayerID) deltas {
			return nine(c, team, map[string]int{"Consistency": 6})
		}},
		{"commuter_rail_pass", func(c *offseason.Context, team domain.TeamID, _ map[domain.Position]domain.PlayerID) deltas {
			return nine(c, team, map[string]int{"BaseRunning": 2})
		}},
		{"pep_talk_hologram", func(c *offseason.Context, team domain.TeamID, by map[domain.Position]domain.PlayerID) deltas {
			give(c, by[domain.PosSS], "captain")
			give(c, by[domain.PosCF], "captain")
			cf := c.League.Player(by[domain.PosCF]) // the captain: the most Leadership (generated so, under the cap)
			cf.Attrs.Set(domain.Leadership, 70)
			cf.Generated.Set(domain.Leadership, 70)
			d := nine(c, team, map[string]int{"Clutch": 2})
			d[by[domain.PosCF]]["Leadership"] = 6
			return d
		}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			c, team, by := flat(t, 21)
			want := tc.setup(c, team, by)
			changes := apply(t, c, team, tc.id)
			if got := deltasOf(changes); !equalDeltas(got, want) {
				t.Errorf("changes %v, want %v", got, want)
			}
			if len(changes) != len(want) {
				t.Errorf("%d ledger rows for %d players", len(changes), len(want))
			}
		})
	}
}

func equalDeltas(a, b deltas) bool {
	return maps.EqualFunc(a, b, func(x, y map[string]int) bool { return maps.Equal(x, y) })
}

// Random picks and ties: the same seed picks the same players; some other
// seed picks others (E19.2 §5.3). Ranked ties are seeded by the
// offseason.tiebreak hash, so the same holds.
func TestE192RandomAndTies(t *testing.T) {
	for _, tc := range []struct {
		id    string
		among offseason.Among
		n     int
		want  map[string]int
	}{
		{"limb_lease_program", offseason.AmongPosition, 1, map[string]int{"Power": 5, "ArmStrength": 3}},
		{"sugar_water_sponsorship", offseason.AmongAll, 1, map[string]int{"Speed": 5, "BaseRunning": 2}},
		{"batting_cage_arcade_pass", offseason.AmongAll, 2, map[string]int{"Contact": 3, "Gap": 3}},
		{"deep_core_sample", offseason.AmongAll, 1, map[string]int{"Power": 6}},              // every count 0: random
		{"glove_blessing", offseason.AmongAll, 1, map[string]int{"Hands": 6, "Reaction": 2}}, // every error count 0: a seeded tie
		{"hover_hog_tune_up", offseason.AmongAll, 1, map[string]int{"Speed": 6, "Stealing": 4}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			pick := func(seed uint64) []domain.PlayerID {
				c, team, _ := flat(t, seed)
				d := deltasOf(apply(t, c, team, tc.id))
				var ps []domain.PlayerID
				for p, got := range d {
					if !maps.Equal(got, tc.want) {
						t.Errorf("seed %d: %s got %v, want %v", seed, p, got, tc.want)
					}
					if !slices.Contains(c.Members(team, tc.among), p) {
						t.Errorf("seed %d: %s isn't among %s", seed, p, tc.among)
					}
					ps = append(ps, p)
				}
				if len(ps) != tc.n {
					t.Fatalf("seed %d: %d players", seed, len(ps))
				}
				slices.Sort(ps)
				return ps
			}
			first := pick(30)
			if again := pick(30); !slices.Equal(first, again) {
				t.Errorf("seed 30 picked %v, then %v", first, again)
			}
			differs := false
			for seed := uint64(31); seed < 60 && !differs; seed++ {
				differs = !slices.Equal(pick(seed), first)
			}
			if !differs {
				t.Error("every seed picks the same players")
			}
		})
	}
}

// Gene Polish raises an ability-only attribute only for a holder of an
// ability that scales with it (E19.2 §4.1).
func TestGenePolishScaledAttributes(t *testing.T) {
	for _, holds := range []bool{false, true} {
		c, team, by := flat(t, 5)
		for _, p := range c.Members(team, offseason.AmongAll) {
			if p != by[domain.PosP] {
				pl := c.League.Player(p)
				for _, d := range domain.AllAttrs() {
					pl.Attrs.Set(d.ID, c.Ceiling(p, d.ID)) // capped: only the pitcher can move
				}
			}
		}
		p := c.League.Player(by[domain.PosP])
		p.Attrs.Set(domain.Stamina, 5)
		p.Attrs.Set(domain.Bunting, 20)
		p.Attrs.Set(domain.Holding, 22)
		p.Attrs.Set(domain.Gap, 24)
		want := map[string]int{"Bunting": 3, "Holding": 3, "Gap": 3}
		if holds {
			give(c, by[domain.PosP], "workhorse")
			want = map[string]int{"Stamina": 3, "Bunting": 3, "Holding": 3}
		}
		got := deltasOf(apply(t, c, team, "gene_polish"))
		if !equalDeltas(got, deltas{by[domain.PosP]: want}) {
			t.Errorf("holds workhorse %v: %v, want %v", holds, got, want)
		}
	}
}

// Patch Notes v2.0: one player, every attribute of one group +2 (platoon
// ones on their own scale), the group recorded.
func TestPatchNotes(t *testing.T) {
	groups := map[string]bool{}
	for seed := uint64(1); seed < 40; seed++ {
		c, team, _ := flat(t, seed)
		changes := apply(t, c, team, "patch_notes_v2")
		if len(changes) != 1 {
			t.Fatalf("seed %d: %d changes", seed, len(changes))
		}
		ch := changes[0]
		var g domain.Group
		if err := g.UnmarshalText([]byte(ch.Targets.Group)); err != nil || g == domain.GroupGeneral {
			t.Fatalf("seed %d: group %q", seed, ch.Targets.Group)
		}
		groups[ch.Targets.Group] = true
		want := map[string]int{}
		for _, d := range domain.AttrsInGroup(g) {
			want[d.Key] = 2
		}
		if got := deltasOf(changes)[ch.PlayerID]; !maps.Equal(got, want) {
			t.Fatalf("seed %d: %v, want %v", seed, got, want)
		}
	}
	if len(groups) != 4 {
		t.Errorf("groups drawn: %v", groups)
	}
}

// The cap rule 1.4 beyond the clinic's example: a fully capped team makes
// an item ineligible and applying it changes nothing; everyone skips a
// capped player; an attribute near its max gets only what fits; count 2
// with a capped top-ranked player takes the 2nd and 3rd.
func TestE192Caps(t *testing.T) {
	r := repoRegistry(t)
	t.Run("blocked team", func(t *testing.T) {
		c, team, _ := flat(t, 3)
		for _, p := range c.Members(team, offseason.AmongAll) {
			c.League.Player(p).Attrs.Set(domain.BaseRunning, 65)
		}
		it, _ := r.Get("commuter_rail_pass")
		before, _ := json.Marshal(c.League)
		if it.Eligible(c, team) {
			t.Error("eligible")
		}
		if _, err := it.ChooseTargets(c, team, offseasontest.Stream(c, team, "commuter_rail_pass")); err == nil {
			t.Error("targets for a blocked team")
		}
		if after, _ := json.Marshal(c.League); string(before) != string(after) {
			t.Error("the league changed")
		}
	})
	t.Run("everyone skips a capped player", func(t *testing.T) {
		c, team, by := flat(t, 3)
		c.League.Player(by[domain.PosSS]).Attrs.Set(domain.BaseRunning, 65)
		want := nine(c, team, map[string]int{"BaseRunning": 2})
		delete(want, by[domain.PosSS])
		if got := deltasOf(apply(t, c, team, "commuter_rail_pass")); !equalDeltas(got, want) {
			t.Errorf("%v", got)
		}
	})
	t.Run("attribute max", func(t *testing.T) {
		c, team, by := flat(t, 3)
		p := c.League.Player(by[domain.PosC])
		p.Generated.Set(domain.Framing, 95)
		p.Attrs.Set(domain.Framing, 98)
		got := deltasOf(apply(t, c, team, "framing_seminar"))
		if !equalDeltas(got, deltas{by[domain.PosC]: {"Framing": 2, "Blocking": 3}}) {
			t.Errorf("%v", got)
		}
	})
	t.Run("count 2 past a capped top", func(t *testing.T) {
		c, team, by := flat(t, 3)
		stat(c, by[domain.Pos1B]).SO, stat(c, by[domain.PosSS]).SO, stat(c, by[domain.PosLF]).SO = 100, 90, 80
		p := c.League.Player(by[domain.Pos1B])
		p.Attrs.Set(domain.Eye, 65)
		p.Attrs.Set(domain.AvoidK, 65)
		got := deltasOf(apply(t, c, team, "night_shift_bulbs"))
		want := deltas{by[domain.PosSS]: {"Eye": 4, "AvoidK": 3}, by[domain.PosLF]: {"Eye": 4, "AvoidK": 3}}
		if !equalDeltas(got, want) {
			t.Errorf("%v, want %v", got, want)
		}
	})
	t.Run("rest after a blocked first change", func(t *testing.T) {
		cat, err := offseason.LoadItems(mapFS("t.yaml", restItem))
		if err != nil {
			t.Fatal(err)
		}
		reg, err := offseason.NewRegistry(cat)
		if err != nil {
			t.Fatal(err)
		}
		c, team, by := flat(t, 3)
		c.League.Player(by[domain.PosP]).Attrs.Set(domain.Velocity, 65) // the first change's target is capped: nobody picked
		it, _ := reg.Get("rest_test")
		if it.Eligible(c, team) {
			t.Fatal("eligible with its first change blocked")
		}
		c.League.Player(by[domain.PosP]).Attrs.Set(domain.Velocity, 60) // room 5: picked with a clamped +5
		got := deltasOf(offseasontest.Apply(t, c, it, team))
		want := nine(c, team, map[string]int{"Speed": 1})
		want[by[domain.PosP]] = map[string]int{"Velocity": 5}
		if !equalDeltas(got, want) {
			t.Errorf("%v, want %v", got, want)
		}
	})
}

const restItem = `
- id: rest_test
  name: "Rest"
  description: "The pitcher: Velocity +8. Everyone else: Speed +1."
  kind: team
  tags: [team]
  faction: Gulp
  origin: "A test."
  changes:
    - target: { pick: role, among: pitcher }
      effects:
        - { attr: Velocity, add: 8 }
    - target: { pick: rest }
      effects:
        - { attr: Speed, add: 1 }
`

// Boons only (E19.2 §5.6): over many fixture leagues, each of the 20 items
// on a random team never lowers anything, keeps the caps, changes only
// the receiving team, and writes one row per changed player; no row holds
// a faction or an origin (§5.7).
func TestE192BoonsOnly(t *testing.T) {
	r := repoRegistry(t)
	var lore []string
	for _, id := range r.IDs() {
		it, _ := r.Get(id)
		lore = append(lore, it.Meta().Origin)
	}
	lore = append(lore, offseason.ItemFactions...)
	n := 200
	if testing.Short() {
		n = 20
	}
	for seed := range uint64(n) {
		c := offseasontest.Context(t, seed, 6)
		c.Abilities = fullAbilities(t)
		team := c.League.Teams[int(seed)%len(c.League.Teams)].ID
		for _, id := range e192 {
			it, _ := r.Get(id)
			before := c.League.Clone()
			changes := offseasontest.Apply(t, c, it, team)
			moved := 0
			for _, bt := range before.Teams {
				for _, pid := range bt.Roster {
					if was, now := before.Player(pid), c.League.Player(pid); was.Attrs != now.Attrs {
						if bt.ID != team {
							t.Fatalf("seed %d %s: %s on %s changed", seed, id, pid, bt.ID)
						}
						moved++
					}
				}
			}
			if moved != len(changes) {
				t.Fatalf("seed %d %s: %d players moved, %d rows", seed, id, moved, len(changes))
			}
			js, _ := json.Marshal(changes)
			for _, s := range lore {
				if s != "" && strings.Contains(string(js), s) {
					t.Fatalf("seed %d %s: %q in a ledger row", seed, id, s)
				}
			}
		}
	}
}

func mapFS(name, data string) fstest.MapFS {
	return fstest.MapFS{name: &fstest.MapFile{Data: []byte(data)}}
}
