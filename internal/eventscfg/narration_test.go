package eventscfg_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	_ "baseball-sim/internal/abilities/code" // the code abilities register themselves
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/eventscfg"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/narration"
)

// withAbility gives player id the ability.
func withAbility(ts engine.TeamSnapshot, id domain.PlayerID, ability string) engine.TeamSnapshot {
	players := make(map[domain.PlayerID]domain.Player, len(ts.Players))
	for k, p := range ts.Players {
		players[k] = p.Clone()
	}
	p := players[id]
	p.Abilities = append(p.Abilities, domain.AbilityRef{ID: ability})
	players[id] = p
	ts.Players = players
	return ts
}

// Over 1,000 headless games with every ability, the wind and the flavor
// events on, narration never falls back to last-resort text or a template
// gap, and the custom events, the wind reports and the ability lines come
// from keys of their own (E4b.6).
func TestNarrationWithAllHooks(t *testing.T) {
	if testing.Short() {
		t.Skip("1,000 games")
	}
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	params := abilities.ParamKeys(c.Params)
	cat, err := flavor.LoadDir("../../content/flavor", flavor.Options{Params: params})
	if err != nil {
		t.Fatal(err)
	}
	ab, err := abilities.LoadDir("../../content/abilities", abilities.Options{Params: params})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := abilities.NewRegistry(ab)
	if err != nil {
		t.Fatal(err)
	}
	lib, _, err := narration.Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := eventscfg.Defaults().Merge([]byte(`{"flavor": {"rate_per_game": 3, "max_per_game": 3}}`))
	if err != nil {
		t.Fatal(err)
	}
	position, pitcher := reg.Drawable(abilities.DrawPosition), reg.Drawable(abilities.DrawPitcher)

	kinds := map[string]int{}
	for seed := uint64(1); seed <= 1000; seed++ {
		s := enginetest.RandomSetup(seed, c)
		for _, ts := range []*engine.TeamSnapshot{&s.Away, &s.Home} {
			var fielders []domain.PlayerID
			for _, slot := range ts.Lineup() {
				if slot.Position != domain.PosP {
					fielders = append(fielders, slot.PlayerID)
				}
			}
			for i, id := range position {
				*ts = withAbility(*ts, fielders[(int(seed)+i)%len(fielders)], id)
			}
			for _, id := range pitcher {
				if !slices.Contains(position, id) {
					*ts = withAbility(*ts, ts.Pitcher(), id)
				}
			}
		}
		specs, defs, err := cfg.Plan(cat, s.Home.Team.Park)
		if err != nil {
			t.Fatal(err)
		}
		for i := range specs {
			if specs[i].Definition != "" {
				if specs[i].DefinitionHash, err = hooks.DefinitionHash(defs[specs[i].Definition]); err != nil {
					t.Fatal(err)
				}
			}
		}
		m, err := hooks.NewManifest(specs)
		if err != nil {
			t.Fatal(err)
		}
		global, err := hooks.BuildAll(m, hooks.BuildEnv{Definitions: map[string]json.RawMessage(defs)})
		if err != nil {
			t.Fatal(err)
		}
		roster, err := reg.BuildRoster(s.Away, s.Home)
		if err != nil {
			t.Fatal(err)
		}
		s.Hooks = append(global, roster...)

		evs := enginetest.RunGame(t, s)
		envs := make([]events.Envelope, len(evs))
		copy(envs, evs)
		res := narration.NarrateAll(lib, seed, narration.NewDirectory(s.Away, s.Home), narration.DefaultOptions(), envs)
		for i, r := range res {
			ev := evs[i]
			if r.LineID == "" || strings.Contains(r.Text, "<no value>") || strings.Contains(r.Text, "%!") {
				t.Fatalf("seed %d, seq %d %s: %q", seed, ev.Seq, ev.Type, r.Text)
			}
			switch p := ev.Payload.(type) {
			case events.Custom:
				kinds[p.Subtype]++
				if p.NarrationKey != "" && r.Key != p.NarrationKey && !strings.HasPrefix(r.Key, "custom.") {
					t.Fatalf("seed %d, seq %d: %s narrated from %s", seed, ev.Seq, p.NarrationKey, r.Key)
				}
				if strings.HasPrefix(r.Key, "fallback.") {
					t.Fatalf("seed %d, seq %d: custom %s fell back: %q", seed, ev.Seq, p.Subtype, r.Text)
				}
			case events.WeatherReport:
				kinds["weather_report"]++
				if r.Key != "weather_report" {
					t.Fatalf("seed %d: the wind report fell back to %s: %q", seed, r.Key, r.Text)
				}
			}
		}
	}
	for _, k := range []string{"weather_report", "flavor_event", "ability_triggered"} {
		if kinds[k] == 0 {
			t.Errorf("no %s in 1,000 games", k)
		}
	}
	t.Logf("events narrated: %v", kinds)
}
