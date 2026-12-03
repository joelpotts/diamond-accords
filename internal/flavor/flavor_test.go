package flavor_test

import (
	"encoding/json"
	"errors"
	"math"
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
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/gameevents"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/runner"
)

var cachedConstants engine.Constants

func constants(t testing.TB) engine.Constants {
	t.Helper()
	if cachedConstants.Version == 0 {
		c, err := simcfg.Load("../../config/sim.yaml")
		if err != nil {
			t.Fatal(err)
		}
		cachedConstants = c
	}
	return cachedConstants
}

func opts(t testing.TB) flavor.Options {
	return flavor.Options{Params: abilities.ParamKeys(constants(t).Params)}
}

func examples(t testing.TB) *flavor.Catalog {
	t.Helper()
	c, err := flavor.LoadDir("testdata/examples", opts(t))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func load(t testing.TB, yaml string) (*flavor.Catalog, error) {
	t.Helper()
	return flavor.Load(fstest.MapFS{"a.yaml": {Data: []byte(yaml)}}, opts(t))
}

func mustLoad(t testing.TB, yaml string) *flavor.Catalog {
	t.Helper()
	c, err := load(t, yaml)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The repo's content/flavor loads (make flavor-check runs this).
func TestRepoContent(t *testing.T) {
	if _, err := flavor.LoadDir("../../content/flavor", opts(t)); err != nil {
		t.Fatal(err)
	}
}

// The story's examples load with the documented defaults.
func TestExamplesLoad(t *testing.T) {
	c := examples(t)
	if got := strings.Join(c.IDs(), ","); got != "brownout,chant_war,power_outage,scoreboard_restored,wind_experiment" {
		t.Fatalf("ids %s", got)
	}
	b, _ := c.Get("brownout")
	if b.Trigger != "random" || *b.Weight != 1 || *b.Chance != 1 || b.NarrationKey != "flavor.brownout" ||
		b.Effects[0].Modifier.Target != "all" || b.Effects[0].Modifier.Stacking != "replace" {
		t.Errorf("brownout defaults %+v", b)
	}
	p, _ := c.Get("power_outage")
	if p.Importance != 1 || p.Actions[0].Delay.EndKey != "flavor.power_outage.end" {
		t.Errorf("power_outage %+v", p)
	}
	var back []flavor.Def
	if err := json.Unmarshal(c.Definition(), &back); err != nil || len(back) != 5 || back[0].ID != "brownout" {
		t.Errorf("definition %s: %v", c.Definition(), err)
	}
	if empty, err := flavor.LoadDir("testdata/none", opts(t)); err != nil || empty.Len() != 0 || string(empty.Definition()) != "[]" {
		t.Errorf("a missing directory: %v %v", empty, err)
	}
}

const hindrance = `
- id: x
  name: X
  faction: Helios
  origin: A test.
  kind: hindrance
  effects:
    - modifier: { attr: Hands, op: add, amount: -5, duration: ThisInning }
`

// Each broken definition fails with the file, line and ID.
func TestInvalidDefinitions(t *testing.T) {
	if _, err := load(t, hindrance); err != nil {
		t.Fatalf("the valid base: %v", err)
	}
	cases := map[string]struct{ old, new, want string }{
		"target team":          {"duration: ThisInning }", "duration: ThisInning, target: team }", "every player"},
		"raising hindrance":    {"amount: -5", "amount: 5", "only lowers"},
		"this game":            {"ThisInning", "ThisGame", "ThisPA, ThisInning or NEvents"},
		"unknown attr":         {"attr: Hands", "attr: Handz", "Handz"},
		"unknown action":       {"kind: hindrance\n  effects:\n    - modifier: { attr: Hands, op: add, amount: -5, duration: ThisInning }", "kind: action\n  actions:\n    - teleport: {}", "unknown key actions.teleport"},
		"actor in a condition": {"kind: hindrance", "kind: hindrance\n  condition: \"actor.IsBatter\"", "actor"},
		"lowering boon":        {"kind: hindrance", "kind: boon", "only raises"},
		"set op":               {"op: add, amount: -5", "op: set, amount: 1", "op set"},
		"unknown kind":         {"kind: hindrance", "kind: curse", "kind"},
		"no faction":           {"faction: Helios", "faction: Pepsi", "faction"},
		"bad chance":           {"kind: hindrance", "kind: hindrance\n  chance: 1.5", "chance"},
		"negative weight":      {"kind: hindrance", "kind: hindrance\n  weight: -1", "weight"},
		"actions on hindrance": {"kind: hindrance", "kind: hindrance\n  actions:\n    - clear: {}", "no actions"},
		"long delay":           {"kind: hindrance\n  effects:\n    - modifier: { attr: Hands, op: add, amount: -5, duration: ThisInning }", "kind: action\n  actions:\n    - delay: { ms: 90000 }", "delay 90000"},
		"wind mid-inning":      {"kind: hindrance\n  effects:\n    - modifier: { attr: Hands, op: add, amount: -5, duration: ThisInning }", "kind: action\n  trigger: BeforePitch\n  actions:\n    - wind_shift: {}", "wind_shift needs"},
		"emit effect":          {"- modifier: { attr: Hands, op: add, amount: -5, duration: ThisInning }", "- emit: { subtype: crowd_frenzy }", "unknown key effects.emit"},
		"unknown key":          {"kind: hindrance", "kind: hindrance\n  colour: red", "unknown key colour"},
		"amount_from":          {"amount: -5,", "amount_from: { attr: Leadership, per: 5, min: 1, max: 8 },", "unknown key modifier.amount_from"},
		"limit_from":           {"kind: hindrance", "kind: hindrance\n  limit_from: { attr: Stamina, per: 20 }", "unknown key limit_from"},
		"bad trigger":          {"kind: hindrance", "kind: hindrance\n  trigger: OnEvent(homer)", "homer"},
	}
	for name, c := range cases {
		y := strings.Replace(hindrance, c.old, c.new, 1)
		if y == hindrance {
			t.Fatalf("%s: the replacement didn't apply", name)
		}
		_, err := load(t, y)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if msg := err.Error(); !strings.Contains(msg, "a.yaml:2 x:") || !strings.Contains(msg, c.want) {
			t.Errorf("%s: %v (want a.yaml:2 x: … %s)", name, err, c.want)
		}
	}
	if _, err := load(t, hindrance+strings.TrimPrefix(hindrance, "\n")); err == nil || !strings.Contains(err.Error(), "duplicate id") {
		t.Errorf("duplicate: %v", err)
	}
}

// game is a random game with the weather and flavor hooks, as the server
// plans them, with debug modifiers on.
func game(t testing.TB, seed uint64, c *flavor.Catalog, p flavor.Params) engine.Setup {
	t.Helper()
	s := enginetest.RandomSetup(seed, constants(t))
	s.Rules.DebugModifiers = true
	park := s.Home.Team.Park
	spec, def, err := flavor.Spec(c, p, park)
	if err != nil {
		t.Fatal(err)
	}
	specs := []hooks.Spec{gameevents.WeatherSpec(park)}
	defs := map[string]json.RawMessage{}
	if spec != nil {
		if spec.DefinitionHash, err = hooks.DefinitionHash(def); err != nil {
			t.Fatal(err)
		}
		specs = append(specs, *spec)
		defs[flavor.DefinitionKey] = def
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

// beat is one Next(): its events and the active modifiers after it.
type beat struct {
	events []events.Event
	mods   []mods.Active
}

func play(t testing.TB, s engine.Setup) []beat {
	t.Helper()
	g, err := engine.New(s)
	if err != nil {
		t.Fatal(err)
	}
	var out []beat
	for {
		evs, err := g.Next()
		if errors.Is(err, engine.ErrGameOver) {
			if d := g.Diagnostics(); len(d) > 0 {
				t.Fatalf("seed %d: diagnostics %+v", s.Seed, d)
			}
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, beat{events: evs, mods: g.Modifiers()})
	}
}

// flavorEvent returns the flavor_event payload, if ev is one.
func flavorEvent(ev events.Event) (events.FlavorEvent, bool) {
	c, ok := ev.Payload.(events.Custom)
	if !ok || c.Subtype != "flavor_event" {
		return events.FlavorEvent{}, false
	}
	f, err := events.ParseFlavorEvent(c)
	return f, err == nil
}

func only(t testing.TB, c *flavor.Catalog, ids ...string) flavor.Params {
	t.Helper()
	p := flavor.DefaultParams()
	p.Events = map[string]flavor.EventParams{}
	off := false
	for _, id := range c.IDs() {
		if !slices.Contains(ids, id) {
			p.Events[id] = flavor.EventParams{Enabled: &off}
		}
	}
	return p
}

// At rate 1, random flavor events average one a game (a moment in a
// half-inning that's never played doesn't fire), never more than the cap,
// and the plan is in the flags.
func TestRandomRate(t *testing.T) {
	if testing.Short() {
		t.Skip("10,000 games")
	}
	c := examples(t)
	p := only(t, c, "power_outage") // always qualifies
	total, games := 0, 10000
	for seed := uint64(1); seed <= uint64(games); seed++ {
		n := 0
		for _, ev := range enginetest.RunGame(t, game(t, seed, c, p)) {
			if f, ok := flavorEvent(ev); ok && f.Phase == "start" {
				n++
			}
		}
		if n > p.MaxPerGame {
			t.Fatalf("seed %d: %d random flavor events, cap %d", seed, n, p.MaxPerGame)
		}
		total += n
	}
	if avg := float64(total) / float64(games); math.Abs(avg-1) > 0.05 {
		t.Errorf("%.3f random flavor events a game, want 1 ± 0.05", avg)
	}
}

// The plan: distinct half-innings in game order, plate appearances 1-3,
// stored as a flag the game state carries.
func TestPlanFlag(t *testing.T) {
	c := examples(t)
	p := only(t, c, "power_outage")
	p.RatePerGame, p.MaxPerGame = 3, 3
	g, err := engine.New(game(t, 7, c, p))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Next(); err != nil {
		t.Fatal(err)
	}
	plan, ok := g.State().Flags["flavor/plan"].([]any)
	if !ok || len(plan) == 0 || len(plan) > 3 {
		t.Fatalf("plan flag %v", g.State().Flags)
	}
	prev := -1
	for _, m := range plan {
		mm := m.(map[string]any)
		half := 2 * (int(mm["inning"].(float64)) - 1)
		if mm["half"] == "bottom" {
			half++
		}
		if half <= prev || mm["pa"].(float64) < 1 || mm["pa"].(float64) > 3 {
			t.Fatalf("plan %v", plan)
		}
		prev = half
	}
}

// A hindrance hits every player, on both teams, for its duration only;
// every flavor event is a custom flavor_event from hook:flavor with its
// tags.
func TestHindranceOnEveryone(t *testing.T) {
	c := examples(t)
	p := only(t, c, "brownout")
	p.RatePerGame = 3
	started := 0
	for seed := uint64(1); seed <= 20; seed++ {
		bs := play(t, game(t, seed, c, p))
		var half *events.InningStart
		for i, b := range bs {
			for _, ev := range b.events {
				if is, ok := ev.Payload.(events.InningStart); ok {
					half = &is
				}
				f, ok := flavorEvent(ev)
				if !ok {
					continue
				}
				if ev.Source != "hook:flavor" || ev.Category != events.CategoryCustom ||
					!slices.Equal(ev.Tags, []string{"flavor", "flavor:brownout", "flavor_kind:hindrance"}) ||
					ev.Importance != 2 || len(f.Effects) != 2 || f.Effects[0].Attr != "Hands" {
					t.Fatalf("seed %d: flavor event %+v", seed, ev)
				}
				started++
				// Right after: two modifiers on everyone, from flavor:brownout.
				for _, m := range b.mods {
					if m.Source == "flavor:brownout" && m.Target.Who != mods.All() {
						t.Fatalf("seed %d: target %v", seed, m.Target.Who)
					}
				}
				if n := countSource(b.mods, "flavor:brownout"); n != 2 {
					t.Fatalf("seed %d: %d brownout modifiers active", seed, n)
				}
				// Gone once the half-inning is over.
				for _, later := range bs[i+1:] {
					if _, ok := later.events[0].Payload.(events.InningStart); ok {
						if countSource(later.mods, "flavor:brownout") != 0 {
							t.Fatalf("seed %d: brownout outlived the %s of the %d", seed, half.Half, half.Inning)
						}
						break
					}
				}
			}
			// Rolls it changed are tagged, and only in its half-inning.
			for _, ev := range b.events {
				if slices.Contains(ev.Tags, "flavor_active:brownout") && countSource(b.mods, "flavor:brownout") == 0 &&
					ev.Type != events.TypeInningEnd {
					t.Fatalf("seed %d: %s tagged with no brownout active", seed, ev.Type)
				}
			}
		}
	}
	if started == 0 {
		t.Fatal("no brownout in 20 games")
	}
}

func countSource(ms []mods.Active, src string) int {
	n := 0
	for _, m := range ms {
		if m.Source == src {
			n++
		}
	}
	return n
}

const longOnes = `
- id: long_hindrance
  name: Long Hindrance
  faction: Helios
  origin: A test.
  kind: hindrance
  effects:
    - modifier: { attr: Hands, op: add, amount: -5, duration: "NEvents(300)" }
- id: long_boon
  name: Long Boon
  faction: Gulp
  origin: A test.
  kind: boon
  effects:
    - modifier: { attr: Clutch, op: add, amount: 5, duration: "NEvents(300)" }
- id: pause
  name: Pause
  faction: Synthexa
  origin: A test.
  kind: action
  actions:
    - delay: { ms: 8000 }
- id: restore
  name: Restore
  faction: Byte Knights
  origin: A test.
  kind: action
  trigger: InningStart
  condition: "state.Flavor.Active != ''"
  chance: 0.2
  actions:
    - clear: {}
`

// One hindrance or boon at a time; actions still happen meanwhile. A
// clear ends the active one at once and names it.
func TestOneAtATimeAndClear(t *testing.T) {
	c := mustLoad(t, longOnes)
	p := flavor.DefaultParams()
	p.RatePerGame, p.MaxPerGame = 12, 12
	actionsWhileActive, clears := 0, 0
	for seed := uint64(1); seed <= 30; seed++ {
		for _, b := range play(t, game(t, seed, c, p)) {
			active := map[string]bool{}
			for _, m := range b.mods {
				if strings.HasPrefix(m.Source, "flavor:") {
					active[m.Source] = true
				}
			}
			if len(active) > 1 {
				t.Fatalf("seed %d: %v active at once", seed, active)
			}
			for _, ev := range b.events {
				f, ok := flavorEvent(ev)
				if !ok {
					continue
				}
				if f.EventID == "pause" && f.Phase == "start" && len(active) == 1 {
					actionsWhileActive++
				}
				if f.EventID == "restore" {
					clears++
					if f.Cleared != "long_hindrance" && f.Cleared != "long_boon" || len(active) != 0 {
						t.Fatalf("seed %d: cleared %q, still active %v", seed, f.Cleared, active)
					}
				}
			}
		}
	}
	if actionsWhileActive == 0 || clears == 0 {
		t.Errorf("%d pauses while a hindrance or boon ran, %d clears", actionsWhileActive, clears)
	}
}

// A delay is a start event held for the delay (at 1x) and an end event.
func TestDelay(t *testing.T) {
	c := examples(t)
	p := only(t, c, "power_outage")
	p.RatePerGame = 3
	for seed := uint64(1); seed <= 10; seed++ {
		evs := enginetest.RunGame(t, game(t, seed, c, p))
		for i, ev := range evs {
			f, ok := flavorEvent(ev)
			if !ok || f.Phase != "start" {
				continue
			}
			cp := ev.Payload.(events.Custom)
			if cp.DelayMs != 20000 || cp.NarrationKey != "flavor.power_outage" || runner.DefaultPacing().DisplayMs(ev) != 20000 {
				t.Fatalf("start %+v", cp)
			}
			end, ok := flavorEvent(evs[i+1])
			if !ok || end.Phase != "end" || evs[i+1].Payload.(events.Custom).NarrationKey != "flavor.power_outage.end" {
				t.Fatalf("after the start: %+v", evs[i+1])
			}
			return
		}
	}
	t.Fatal("no power outage in 10 games")
}

// A wind shift happens at the end of a half-inning: the flavor event with
// the new wind, then the engine's weather_report from hook:flavor, then
// inning_end, and state.wind follows it.
func TestWindShift(t *testing.T) {
	c := examples(t)
	p := only(t, c, "wind_experiment")
	p.RatePerGame = 3
	shifts := 0
	for seed := uint64(1); seed <= 20; seed++ {
		evs := enginetest.RunGame(t, game(t, seed, c, p))
		for i, ev := range evs {
			f, ok := flavorEvent(ev)
			if !ok {
				continue
			}
			shifts++
			wr, ok := evs[i+1].Payload.(events.WeatherReport)
			if !ok || evs[i+1].Source != "hook:flavor" || f.Wind == nil || wr.WindMph != f.Wind.Mph || wr.WindDir != f.Wind.Dir ||
				evs[i+2].Type != events.TypeInningEnd || *evs[i+2].State.Wind != *f.Wind {
				t.Fatalf("seed %d: %+v then %+v, %+v", seed, ev, evs[i+1], evs[i+2])
			}
		}
	}
	if shifts == 0 {
		t.Fatal("no wind shift in 20 games")
	}
}

// strip removes what flavor actions add: their events, the weather reports
// they cause, the wind in the state (it changes nothing without the wind hook, E10.3) and
// display times; seq is renumbered.
func strip(evs []events.Event) []events.Event {
	var out []events.Event
	for _, ev := range evs {
		if _, ok := flavorEvent(ev); ok || ev.Type == events.TypeWeatherReport && ev.Source == "hook:flavor" {
			continue
		}
		ev.State.Wind, ev.DisplayMs = nil, 0
		ev.Seq = int64(len(out) + 1)
		out = append(out, ev)
	}
	return out
}

// Actions are flavor only: with only actions enabled, the engine events
// are those of a game without flavor events, over 100 seeds. And the same
// seed gives the same game.
func TestActionsChangeNoRolls(t *testing.T) {
	c := examples(t)
	p := only(t, c, "power_outage", "wind_experiment", "scoreboard_restored")
	p.RatePerGame = 3
	none := flavor.DefaultParams()
	none.RatePerGame = 0
	noneC := mustLoad(t, "[]")
	for seed := uint64(1); seed <= 100; seed++ {
		with := enginetest.RunGame(t, game(t, seed, c, p))
		without := enginetest.RunGame(t, game(t, seed, noneC, none))
		if enginetest.Hash(strip(with)) != enginetest.Hash(strip(without)) {
			t.Fatalf("seed %d: actions changed the game", seed)
		}
		if enginetest.Hash(with) != enginetest.Hash(enginetest.RunGame(t, game(t, seed, c, p))) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
	}
}

// A game is rebuilt from the definitions stored with it: an edited
// content/flavor changes new games, never a replay.
func TestReplayUsesStoredDefinitions(t *testing.T) {
	c := examples(t)
	p := only(t, c, "brownout", "power_outage")
	p.RatePerGame = 3
	original := game(t, 11, c, p)
	first := enginetest.Hash(enginetest.RunGame(t, original))

	// The stored manifest and definitions rebuild the same game...
	spec, def, err := flavor.Spec(c, p, original.Home.Team.Park)
	if err != nil {
		t.Fatal(err)
	}
	spec.DefinitionHash, _ = hooks.DefinitionHash(def)
	m, _ := hooks.NewManifest([]hooks.Spec{gameevents.WeatherSpec(original.Home.Team.Park), *spec})
	stored, _ := json.Marshal(m)
	var back hooks.Manifest
	if err := json.Unmarshal(stored, &back); err != nil {
		t.Fatal(err)
	}
	replay := original
	if replay.Hooks, err = hooks.BuildAll(back, hooks.BuildEnv{Definitions: map[string]json.RawMessage{flavor.DefinitionKey: def}}); err != nil {
		t.Fatal(err)
	}
	if enginetest.Hash(enginetest.RunGame(t, replay)) != first {
		t.Fatal("the replay differs")
	}
	// ...and a definition edited since doesn't match the stored hash.
	edited := strings.Replace(string(def), `"amount":-8`, `"amount":-12`, 1)
	if _, err := hooks.BuildAll(back, hooks.BuildEnv{Definitions: map[string]json.RawMessage{flavor.DefinitionKey: json.RawMessage(edited)}}); err == nil {
		t.Error("an edited definition built")
	}
}

// Triggered events fire on their trigger with their chance: the chant war
// only after a late lead change.
func TestTriggeredEvent(t *testing.T) {
	c := examples(t)
	p := only(t, c, "chant_war")
	p.RatePerGame = 0
	fired := 0
	for seed := uint64(1); seed <= 300 && fired < 3; seed++ {
		evs := enginetest.RunGame(t, game(t, seed, c, p))
		for i, ev := range evs {
			if f, ok := flavorEvent(ev); ok && f.EventID == "chant_war" {
				fired++
				prev := evs[i-1]
				if prev.Type != events.TypeRunScored || prev.State.Inning < 7 {
					t.Fatalf("seed %d: chant war after %s in the %d", seed, prev.Type, prev.State.Inning)
				}
			}
		}
	}
	if fired == 0 {
		t.Error("no chant war in 300 games")
	}
}

// The params check: a bad spec doesn't build.
func TestParams(t *testing.T) {
	c := examples(t)
	bad := flavor.DefaultParams()
	bad.MaxActive = 0
	if _, _, err := flavor.Spec(c, bad, domain.Park{}); err == nil {
		t.Error("maxActive 0 accepted")
	}
	if spec, _, err := flavor.Spec(mustLoad(t, "[]"), flavor.DefaultParams(), domain.Park{}); spec != nil || err != nil {
		t.Errorf("an empty catalog planned %v %v", spec, err)
	}
}
