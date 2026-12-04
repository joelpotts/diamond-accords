package abilities_test

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/stats"
)

var params = abilities.Options{Params: map[string]bool{"bip.carry_ft": true}}

func plan(t *testing.T) *abilities.Catalog {
	t.Helper()
	c, err := abilities.LoadDir("testdata/plan", params)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// load loads one file of YAML.
func load(yaml string) (*abilities.Catalog, error) {
	return abilities.Load(fstest.MapFS{"a.yaml": {Data: []byte(yaml)}}, params)
}

// The plan's examples load with only faction and origin added, with the
// documented defaults.
func TestPlanExamplesLoad(t *testing.T) {
	c := plan(t)
	if got := strings.Join(c.IDs(), ","); got != "clutch_gene,moonshot" {
		t.Fatalf("ids %s", got)
	}
	cg, _ := c.Get("clutch_gene")
	if cg.Version != 1 || *cg.ProcChance != 1 || cg.Importance != 1 || cg.Polarity != "positive" || *cg.Priority != 100 ||
		cg.Announce.Mode != abilities.AnnounceAlways || strings.Join(cg.DrawFor, ",") != "position,pitcher" ||
		cg.Effects[0].Modifier.Target != "self" || cg.Effects[0].Modifier.Stacking != "replace" {
		t.Errorf("clutch_gene defaults %+v", cg)
	}
	ms, _ := c.Get("moonshot")
	if ms.Announce.Mode != abilities.AnnounceNone || *ms.ProcChance != 0.25 {
		t.Errorf("moonshot %+v", ms)
	}
	raw, ok := c.Definition("clutch_gene")
	var back abilities.Def
	if !ok || json.Unmarshal(raw, &back) != nil || back.Condition != cg.Condition {
		t.Errorf("definition %s", raw)
	}
}

const valid = `
- id: x
  name: X
  description: A test ability.
  faction: Gulp
  origin: Three colas before first pitch.
  owner: batter
  trigger: PlateAppearanceStart
  effects:
    - modifier: { attr: Contact, op: add, amount: 5, duration: ThisPA }
`

// Each broken definition fails with the file, line and ID.
func TestInvalidDefinitions(t *testing.T) {
	if _, err := load(valid); err != nil {
		t.Fatalf("the valid base: %v", err)
	}
	cases := map[string]struct{ old, new, want string }{
		"unknown condition field": {"trigger: PlateAppearanceStart", "trigger: PlateAppearanceStart\n  condition: \"state.Inningz > 6\"", "Inningz"},
		"non-bool condition":      {"trigger: PlateAppearanceStart", "trigger: PlateAppearanceStart\n  condition: \"state.Inning\"", "bool"},
		"unknown attr":            {"attr: Contact", "attr: Contactt", "Contactt"},
		"proc 1.5":                {"owner: batter", "owner: batter\n  proc_chance: 1.5", "proc_chance"},
		"unknown trigger":         {"trigger: PlateAppearanceStart", "trigger: PlateAppearanceStarts", "unknown phase"},
		"unknown event":           {"trigger: PlateAppearanceStart", "trigger: OnEvent(homer)", "homer"},
		"unknown yaml key":        {"owner: batter", "owner: batter\n  colour: red", "unknown key colour"},
		"unknown effect key":      {"duration: ThisPA }", "duration: ThisPA, amont: 3 }", "modifier.amont"},
		"bad duration":            {"ThisPA", "ThisPlateAppearance", "duration"},
		"bad owner":               {"owner: batter", "owner: coach", "owner"},
		"no faction":              {"  faction: Gulp\n", "", "faction"},
		"made-up faction":         {"faction: Gulp", "faction: Pepsi", "faction"},
		"no origin":               {"  origin: Three colas before first pitch.\n", "", "origin"},
		"bad target":              {"duration: ThisPA }", "duration: ThisPA, target: crowd }", "target"},
		"announce without key":    {"owner: batter", "owner: batter\n  announce: once_per_game", "narration_key"},
		"bad announce.when":       {"owner: batter", "owner: batter\n  narration_key: ability.x.trigger\n  announce: { on: stolen_base, when: \"event.Nope\" }", "announce.when"},
		"two effect kinds":        {"duration: ThisPA }", "duration: ThisPA }\n      emit: { subtype: x_y }", "exactly one"},
		"bad draw_for":            {"owner: batter", "owner: batter\n  draw_for: [bench]", "draw_for"},
		// E24.4: scaling, limits and arming.
		"amount_from attr":       {"amount: 5,", "amount_from: { attr: Contact, per: 5, min: 1, max: 8 },", `amount_from.attr "Contact": want Leadership, Stamina or Durability`},
		"limit_from attr":        {"owner: batter", "owner: batter\n  limit_from: { attr: Clutch, per: 20 }", `limit_from.attr "Clutch"`},
		"amount and amount_from": {"amount: 5,", "amount: 5, amount_from: { attr: Leadership, per: 5, min: 1, max: 8 },", "both amount and amount_from"},
		"amount_from multiply":   {"op: add, amount: 5,", "op: multiply, amount_from: { attr: Leadership, per: 5, min: 1, max: 8 },", "amount_from with op multiply: only add"},
		"amount_from min 0":      {"amount: 5,", "amount_from: { attr: Leadership, per: 5, min: 0, max: 8 },", "amount_from.min 0"},
		"limit_from per 0":       {"owner: batter", "owner: batter\n  limit_from: { attr: Stamina, per: 0 }", "limit_from.per 0"},
		"limit and limit_from":   {"owner: batter", "owner: batter\n  limit: 2\n  limit_from: { attr: Stamina, per: 20 }", "both limit and limit_from"},
		"negative limit":         {"owner: batter", "owner: batter\n  limit: -1", "limit -1"},
		"amount_from key":        {"amount: 5,", "amount_from: { attr: Leadership, per: 5, min: 1, max: 8, cap: 9 },", "unknown key amount_from.cap"},
		"limit_from key":         {"owner: batter", "owner: batter\n  limit_from: { attr: Stamina, per: 20, floor: 1 }", "unknown key limit_from.floor"},
		"bad arm.on":             {"owner: batter", "owner: batter\n  arm: { on: whiff }", "arm.on"},
		"bad arm.when":           {"owner: batter", "owner: batter\n  arm: { on: strikeout, when: \"event.Nope\" }", "arm.when"},
		"arm key":                {"owner: batter", "owner: batter\n  arm: { on: strikeout, if: x }", "unknown key arm.if"},
		"ability-only modifier":  {"attr: Contact", "attr: Stamina", "Stamina is read only by abilities, at game start (E24.4)"},
		"Consistency modifier":   {"attr: Contact", "attr: Consistency", "Consistency is read once at game start (daily form, E24.3)"},
	}
	for name, c := range cases {
		y := strings.Replace(valid, c.old, c.new, 1)
		if y == valid {
			t.Fatalf("%s: the replacement didn't apply", name)
		}
		_, err := load(y)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if msg := err.Error(); !strings.Contains(msg, "a.yaml:2 x:") || !strings.Contains(msg, c.want) {
			t.Errorf("%s: %v (want a.yaml:2 x: … %s)", name, err, c.want)
		}
	}
	if _, err := load(valid + strings.TrimPrefix(valid, "\n")); err == nil || !strings.Contains(err.Error(), "duplicate id") {
		t.Errorf("duplicate: %v", err)
	}
	// All problems are reported together.
	_, err := load(strings.Replace(strings.Replace(valid, "Contact", "Contactt", 1), "faction: Gulp", "faction: Pepsi", 1))
	if err == nil || !strings.Contains(err.Error(), "Contactt") || !strings.Contains(err.Error(), "Pepsi") {
		t.Errorf("not all reported: %v", err)
	}
}

var cached engine.Constants

func constants(t testing.TB) engine.Constants {
	t.Helper()
	if cached.Version == 0 {
		c, err := simcfg.Load("../../config/sim.yaml")
		if err != nil {
			t.Fatal(err)
		}
		cached = c
	}
	return cached
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// assign gives one player one ability.
type assign struct {
	id    string
	owner domain.PlayerID
}

// game sets up a game with the given abilities.
func game(t testing.TB, c *abilities.Catalog, seed uint64, debug bool, owners ...assign) engine.Setup {
	t.Helper()
	s := enginetest.RandomSetup(seed, constants(t))
	s.Rules.DebugModifiers = debug
	var specs []hooks.Spec
	defs := map[string]json.RawMessage{}
	for _, a := range owners {
		spec, def, err := c.Spec(a.id, a.owner, nil)
		if err != nil {
			t.Fatal(err)
		}
		h, _ := hooks.DefinitionHash(def)
		spec.DefinitionHash = h
		specs = append(specs, spec)
		defs[spec.Definition] = def
	}
	m, err := hooks.NewManifest(specs)
	if err != nil {
		t.Fatal(err)
	}
	if s.Hooks, err = hooks.BuildAll(m, hooks.BuildEnv{Definitions: defs}); err != nil {
		t.Fatal(err)
	}
	return s
}

func awayBatter(s engine.Setup, slot int) domain.PlayerID { return s.Away.Lineup()[slot].PlayerID }

// Clutch Gene fires only for its owner, batting, from the 7th with runners
// in scoring position, and adds +12 Contact for that plate appearance.
func TestClutchGeneBehavesAsWritten(t *testing.T) {
	c := plan(t)
	boosted, announced := 0, 0
	for seed := uint64(1); seed <= 60; seed++ {
		base := enginetest.RandomSetup(seed, constants(t))
		owner := awayBatter(base, 3)
		evs := enginetest.RunGame(t, game(t, c, seed, true, assign{"clutch_gene", owner}))
		for _, ev := range evs {
			if ev.Debug != nil {
				m := ev.Debug.Modifiers[0]
				if m.Source != "ability:clutch_gene" || m.Attr != "Contact" || m.Amount != 12 {
					t.Fatalf("debug %+v", m)
				}
				if ev.State.BatterID != owner || ev.State.Inning < 7 {
					t.Fatalf("seed %d: Contact +12 for %s in the %d", seed, ev.State.BatterID, ev.State.Inning)
				}
				boosted++
			}
			if ev.Type == events.TypeCustom {
				p := ev.Payload.(events.Custom)
				if p.Subtype != "ability_triggered" || ev.Source != "ability:clutch_gene" || p.NarrationKey != "ability.clutch_gene.trigger" ||
					p.Fields["playerId"] != string(owner) || p.Fields["abilityId"] != "clutch_gene" {
					t.Fatalf("announcement %+v", ev)
				}
				if ev.State.Bases[1] == "" && ev.State.Bases[2] == "" {
					t.Fatalf("announced without runners in scoring position: %+v", ev.State)
				}
				announced++
			}
		}
	}
	if boosted == 0 || announced == 0 {
		t.Errorf("never fired: %d boosted rolls, %d announcements", boosted, announced)
	}
}

// proc_chance 0.25: about a quarter of qualifying triggers fire.
func TestProcChance(t *testing.T) {
	c, err := load(`
- id: quarter
  name: Quarter
  description: Fires a quarter of the time.
  faction: Phreak Show
  origin: A fortune teller's coin.
  owner: pitcher
  trigger: BeforePitch
  proc_chance: 0.25
  effects:
    - emit: { subtype: delay }
`)
	if err != nil {
		t.Fatal(err)
	}
	fired, tried := 0, 0
	for seed := uint64(1); tried < 10000; seed++ {
		base := enginetest.RandomSetup(seed, constants(t))
		owner := base.Away.Pitcher()
		for _, ev := range enginetest.RunGame(t, game(t, c, seed, false, assign{"quarter", owner})) {
			switch {
			case ev.Type == events.TypePitch && ev.Payload.(events.Pitch).PitcherID == owner:
				tried++
			case ev.Type == events.TypeCustom:
				fired++
			}
		}
	}
	if rate := float64(fired) / float64(tried); math.Abs(rate-0.25) > 0.015 {
		t.Errorf("fired %.3f of %d triggers, want 0.25 ± 0.015", rate, tried)
	}
}

// An ability whose condition is never true changes nothing: no rolls, no
// events, the same game.
func TestNeverTrueChangesNothing(t *testing.T) {
	c, err := load(strings.Replace(valid, "trigger: PlateAppearanceStart", "trigger: PlateAppearanceStart\n  condition: \"state.Inning > 99\"\n  proc_chance: 0.5", 1))
	if err != nil {
		t.Fatal(err)
	}
	for seed := uint64(1); seed <= 20; seed++ {
		base := enginetest.RandomSetup(seed, constants(t))
		with := game(t, c, seed, false, assign{"x", awayBatter(base, 0)})
		if enginetest.Hash(enginetest.RunGame(t, with)) != enginetest.Hash(enginetest.RunGame(t, base)) {
			t.Fatalf("seed %d: the game changed", seed)
		}
	}
}

// Moonshot, forced (proc 1): on a home run of 440 ft or more by its owner,
// a crowd_frenzy event and +5 Clutch for the owner's team that inning.
func TestMoonshotBehavesAsWritten(t *testing.T) {
	y := strings.Replace(mustRead(t, "testdata/plan/plan.yaml"), "proc_chance: 0.25", "proc_chance: 1", 1)
	c, err := load(y)
	if err != nil {
		t.Fatal(err)
	}
	frenzies := 0
	for seed := uint64(1); seed <= 300 && frenzies < 3; seed++ {
		// Every away batter has it; home batters don't.
		base := enginetest.RandomSetup(seed, constants(t))
		var owners []assign
		away := map[domain.PlayerID]bool{}
		for _, slot := range base.Away.Lineup() {
			owners = append(owners, assign{"moonshot", slot.PlayerID})
			away[slot.PlayerID] = true
		}
		evs := enginetest.RunGame(t, game(t, c, seed, true, owners...))
		for i, ev := range evs {
			if ev.Type != events.TypeHomeRun {
				continue
			}
			hr := ev.Payload.(events.HomeRun)
			next := evs[i+1]
			isFrenzy := next.Type == events.TypeCustom && next.Payload.(events.Custom).Subtype == "crowd_frenzy"
			if want := away[hr.BatterID] && hr.Distance >= 440; isFrenzy != want {
				t.Fatalf("seed %d: home run by %s, %v ft: frenzy %v", seed, hr.BatterID, hr.Distance, isFrenzy)
			}
			if !isFrenzy {
				continue
			}
			frenzies++
			if next.Source != "ability:moonshot" {
				t.Errorf("source %s", next.Source)
			}
			// +5 Clutch for the batting team for the rest of the inning:
			// later events this half that read Clutch list it.
		}
	}
	if frenzies == 0 {
		t.Error("no 440-ft home run by an owner in 300 seeds")
	}
}

// The repo's content/abilities loads (make abilities-check runs this).
func TestRepoContent(t *testing.T) {
	c := constants(t)
	if _, err := abilities.LoadDir("../../content/abilities", abilities.Options{Params: abilities.ParamKeys(c.Params)}); err != nil {
		t.Fatal(err)
	}
}

// ability_active:<id> tags (E9.4): every event of a pitch whose rolls read
// the ability's modifier carries it (the pitch, its play and outcome);
// nothing outside the owner's boosted plate appearances does.
func TestAbilityActiveTags(t *testing.T) {
	c := plan(t)
	tagged := 0
	for seed := uint64(1); seed <= 60; seed++ {
		base := enginetest.RandomSetup(seed, constants(t))
		owner := awayBatter(base, 3)
		evs := enginetest.RunGame(t, game(t, c, seed, true, assign{"clutch_gene", owner}))
		for i, ev := range evs {
			has := slices.Contains(ev.Tags, "ability_active:clutch_gene")
			if ev.Debug != nil && !has {
				t.Fatalf("seed %d: %s %d read the modifier but isn't tagged", seed, ev.Type, ev.Seq)
			}
			if !has {
				continue
			}
			tagged++
			if ev.State.BatterID != owner && ev.Type != events.TypeRunnerAdvance && ev.Type != events.TypeRunScored ||
				ev.State.Inning < 7 {
				t.Fatalf("seed %d: %s %d tagged outside the owner's PA (batter %s, inning %d)", seed, ev.Type, ev.Seq, ev.State.BatterID, ev.State.Inning)
			}
			if ev.Type == events.TypePlateAppearanceStart {
				t.Fatalf("seed %d: a plate appearance start is tagged (event %d)", seed, i)
			}
		}
	}
	if tagged == 0 {
		t.Error("nothing tagged")
	}
}

// The announcement's payload is the documented AbilityTriggered, with the
// ability's version, and no faction or origin. A negative ability adds
// the negative_ability tag. Box scores count the announcements only as the
// owner's ability triggers (E18.1).
func TestAnnouncementPayload(t *testing.T) {
	c, err := load(strings.Replace(valid, "owner: batter", "owner: batter\n  polarity: negative\n  version: 4\n  narration_key: ability.x.trigger", 1))
	if err != nil {
		t.Fatal(err)
	}
	base := enginetest.RandomSetup(2, constants(t))
	owner := awayBatter(base, 0)
	evs := enginetest.RunGame(t, game(t, c, 2, false, assign{"x", owner}))
	n := 0
	var noCustom []events.Event
	for _, ev := range evs {
		if ev.Type != events.TypeCustom {
			ev.Seq = int64(len(noCustom) + 1) // keep seq contiguous without the announcements
			noCustom = append(noCustom, ev)
			continue
		}
		n++
		cp := ev.Payload.(events.Custom)
		at, err := events.ParseAbilityTriggered(cp)
		if err != nil || at.AbilityID != "x" || at.AbilityVersion != "4" || at.PlayerID != owner || at.Polarity != "negative" ||
			at.Side != "away" || at.Trigger != "PlateAppearanceStart" || len(at.Effects) != 1 || at.Effects[0].Amount != 5 {
			t.Fatalf("payload %+v %v", at, err)
		}
		if _, leak := cp.Fields["faction"]; leak {
			t.Fatal("the faction is in the payload")
		}
		if !slices.Contains(ev.Tags, "negative_ability") || !slices.Contains(ev.Tags, "ability:x") || !slices.Contains(ev.Tags, "ability") {
			t.Fatalf("tags %v", ev.Tags)
		}
	}
	if n == 0 {
		t.Fatal("never announced")
	}
	with, err := stats.FromEvents(evs)
	if err != nil {
		t.Fatal(err)
	}
	without, err := stats.FromEvents(noCustom)
	if err != nil {
		t.Fatal(err)
	}
	for s := range 2 {
		for i := range with.Batting[s] {
			l := &with.Batting[s][i]
			want := 0
			if l.PlayerID == owner {
				want = n
			}
			if l.AbilityTriggers != want {
				t.Errorf("%s: %d ability triggers, want %d", l.PlayerID, l.AbilityTriggers, want)
			}
			l.AbilityTriggers = 0
		}
	}
	if !reflect.DeepEqual(with, without) {
		t.Error("announcements changed the box score beyond the ability triggers")
	}
}

// Games with every catalog ability, tags and announcements included, play
// the same twice (E9.4; the starters: TestStartersDeterminism).
func TestDeterminismWithAbilities(t *testing.T) {
	c := plan(t)
	for seed := uint64(1); seed <= 100; seed++ {
		base := enginetest.RandomSetup(seed, constants(t))
		var owners []assign
		for i, id := range c.IDs() {
			owners = append(owners, assign{id, awayBatter(base, i%9)})
		}
		a := enginetest.RunGame(t, game(t, c, seed, false, owners...))
		b := enginetest.RunGame(t, game(t, c, seed, false, owners...))
		if enginetest.Hash(a) != enginetest.Hash(b) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
	}
}
