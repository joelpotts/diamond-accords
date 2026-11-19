package flavor_test

import (
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/effects"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/narration"
)

// The twelve starters (E10.6).
var starterIDs = []string{"brownout", "chant_war", "cheese_flood", "escaped_specimen", "hexed_equipment", "hot_dog_cannon",
	"kazoo_anthem", "lighter_vigil", "power_outage", "scoreboard_restored", "vitality_mist", "wind_experiment"}

func starters(t testing.TB) *flavor.Catalog {
	t.Helper()
	c, err := flavor.LoadDir("../../content/flavor", opts(t))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func repoLibrary(t testing.TB) *narration.Library {
	t.Helper()
	lib, _, err := narration.Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

// All twelve load with their kinds and importance, and every narration key
// they use (flavor.<id>, and flavor.<id>.end after a pause) has at least 3
// lines that never name a faction.
func TestStartersLoad(t *testing.T) {
	c := starters(t)
	if got := c.IDs(); !slices.Equal(got, starterIDs) {
		t.Fatalf("ids %v, want %v", got, starterIDs)
	}
	kinds := map[string]string{
		"brownout": "hindrance", "cheese_flood": "hindrance", "kazoo_anthem": "hindrance", "hexed_equipment": "hindrance",
		"chant_war": "boon", "vitality_mist": "boon", "lighter_vigil": "boon",
	}
	lib := repoLibrary(t)
	var factions []string
	for _, id := range starterIDs {
		d, _ := c.Get(id)
		factions = append(factions, d.Faction)
	}
	for _, id := range starterIDs {
		d, _ := c.Get(id)
		want := kinds[id]
		if want == "" {
			want = "action"
		}
		if d.Kind != want {
			t.Errorf("%s: kind %s, want %s", id, d.Kind, want)
		}
		imp := 1
		if d.HasModifiers() || id == "power_outage" {
			imp = 2
		}
		if d.Importance != imp {
			t.Errorf("%s: importance %d, want %d", id, d.Importance, imp)
		}
		keys := []string{d.NarrationKey}
		for _, a := range d.Actions {
			if a.Delay != nil {
				keys = append(keys, a.Delay.EndKey)
			}
		}
		for _, key := range keys {
			n := 0
			for _, e := range lib.Entries(key) {
				n += len(e.Lines)
				for _, l := range e.Lines {
					for _, f := range factions {
						if strings.Contains(l.Text, f) {
							t.Errorf("%s: names the faction %s: %q", key, f, l.Text)
						}
					}
				}
			}
			if n < 3 {
				t.Errorf("%s: %d lines, want at least 3", key, n)
			}
		}
	}
	if d, _ := c.Get("escaped_specimen"); len(d.Variants["specimen"]) < 3 {
		t.Errorf("specimens %v", d.Variants)
	}
}

// Variants: one picked per field, as a top-level payload field; bad names
// fail to load.
func TestVariantsValidate(t *testing.T) {
	base := strings.Replace(hindrance, "kind: hindrance", "kind: hindrance\n  variants:\n    thing: [a, b]", 1)
	if _, err := load(t, base); err != nil {
		t.Fatalf("valid variants: %v", err)
	}
	for name, v := range map[string]string{
		"reserved": "    kind: [a]", "bad name": "    Thing_1: [a]", "empty": "    thing: []", "blank": "    thing: [\"\"]",
	} {
		y := strings.Replace(hindrance, "kind: hindrance", "kind: hindrance\n  variants:\n"+v, 1)
		if _, err := load(t, y); err == nil || !strings.Contains(err.Error(), "variants.") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Each starter, forced (only it enabled, a high rate, chance 1): its
// event, its modifiers on everyone for the half-inning, its actions, and
// its narration.
func TestStarterScenarios(t *testing.T) {
	c := starters(t)
	lib := repoLibrary(t)
	one := 1.0
	for _, id := range starterIDs {
		t.Run(id, func(t *testing.T) {
			d, _ := c.Get(id)
			enabled := []string{id}
			if id == "scoreboard_restored" {
				enabled = append(enabled, "brownout") // something to clear
			}
			p := only(t, c, enabled...)
			p.RatePerGame, p.MaxPerGame = 3, 3
			p.Events[id] = flavor.EventParams{Chance: &one}
			fired := 0
			for seed := uint64(1); seed <= 300 && fired < 3; seed++ {
				s := game(t, seed, c, p)
				if s.Home.Team.Park.Dome && (id == "escaped_specimen" || id == "wind_experiment") {
					continue
				}
				bs := play(t, s)
				var evs []events.Event
				for _, b := range bs {
					evs = append(evs, b.events...)
				}
				res := narration.NarrateAll(lib, seed, narration.NewDirectory(s.Away, s.Home), narration.DefaultOptions(), evs)
				k := 0
				for bi, b := range bs {
					for _, ev := range b.events {
						r := res[k]
						k++
						f, ok := flavorEvent(ev)
						if !ok || f.EventID != id {
							continue
						}
						cp := ev.Payload.(events.Custom)
						if r.Key != cp.NarrationKey || r.Text == "" || strings.Contains(r.Text, "<no value>") {
							t.Fatalf("seed %d: %s narrated from %q: %q", seed, cp.NarrationKey, r.Key, r.Text)
						}
						if f.Phase == "end" {
							continue
						}
						fired++
						checkStarter(t, seed, d, ev, f, bs, bi, evs)
					}
				}
			}
			if fired == 0 {
				t.Fatal("never fired in 300 games")
			}
		})
	}
}

func checkStarter(t *testing.T, seed uint64, d *flavor.Def, ev events.Event, f events.FlavorEvent, bs []beat, bi int, evs []events.Event) {
	t.Helper()
	cp := ev.Payload.(events.Custom)
	if ev.Source != "hook:flavor" || ev.Importance != d.Importance || cp.NarrationKey != d.NarrationKey ||
		!slices.Contains(ev.Tags, "flavor:"+d.ID) {
		t.Fatalf("seed %d: %+v", seed, ev)
	}
	src := "flavor:" + d.ID
	if d.HasModifiers() {
		if len(f.Effects) != len(d.Effects) {
			t.Fatalf("seed %d: effects %+v", seed, f.Effects)
		}
		ended := slices.ContainsFunc(bs[bi].events, func(e events.Event) bool { return e.Type == events.TypeInningEnd })
		if n := countSource(bs[bi].mods, src); n != len(d.Effects) && !ended {
			t.Fatalf("seed %d: %d modifiers from %s, want %d", seed, n, src, len(d.Effects))
		}
		for _, later := range bs[bi+1:] {
			if later.events[0].Type == events.TypeInningStart {
				if countSource(later.mods, src) != 0 {
					t.Fatalf("seed %d: %s outlived its half-inning", seed, d.ID)
				}
				break
			}
		}
	}
	i := slices.IndexFunc(evs, func(e events.Event) bool { return e.Seq == ev.Seq })
	switch {
	case d.Has("delay"):
		end, ok := flavorEvent(evs[i+1])
		if cp.DelayMs != d.Actions[0].Delay.Ms || !ok || end.Phase != "end" ||
			evs[i+1].Payload.(events.Custom).NarrationKey != d.NarrationKey+".end" {
			t.Fatalf("seed %d: delay %d, then %+v", seed, cp.DelayMs, evs[i+1])
		}
	case d.Has("wind_shift"):
		if f.Wind == nil || evs[i+1].Type != events.TypeWeatherReport {
			t.Fatalf("seed %d: wind %v, then %s", seed, f.Wind, evs[i+1].Type)
		}
	case d.Has("clear"):
		if f.Cleared != "brownout" || countSource(bs[bi].mods, "flavor:brownout") != 0 {
			t.Fatalf("seed %d: cleared %q", seed, f.Cleared)
		}
	}
	for name, vs := range d.Variants {
		if !slices.Contains(vs, f.Variants[name]) || cp.Fields[name] != f.Variants[name] {
			t.Fatalf("seed %d: %s = %q", seed, name, f.Variants[name])
		}
	}
}

// Over 10,000 games with the defaults: about one random event a game, each
// random event's share matching its weight among those that could happen
// then (± 2 points), the triggered ones only under their conditions, and
// the same home win rate as without flavor events, since everything hits
// both teams.
func TestStarterRates(t *testing.T) {
	if testing.Short() {
		t.Skip("20,000 games")
	}
	c := starters(t)
	p := flavor.DefaultParams()
	noneC, none := mustLoad(t, "[]"), flavor.DefaultParams()
	var random []*flavor.Def
	for _, id := range starterIDs {
		if d, _ := c.Get(id); d.Trigger == flavor.TriggerRandom {
			random = append(random, d)
		}
	}
	openOnly := map[string]bool{"escaped_specimen": true, "wind_experiment": true}

	const games = 10000
	observed, expected := map[string]float64{}, map[string]float64{}
	fires := map[string]int{}
	moments, homeWith, homeWithout, runsWith, runsWithout := 0, 0, 0, 0, 0
	for seed := uint64(1); seed <= games; seed++ {
		s := game(t, seed, c, p)
		dome := s.Home.Team.Park.Dome
		evs := enginetest.RunGame(t, s)
		active := ""
		for i, ev := range evs {
			if ev.Type == events.TypeInningEnd {
				active = "" // ThisInning: over with the half-inning
			}
			f, ok := flavorEvent(ev)
			if !ok || f.Phase != "start" {
				continue
			}
			d, _ := c.Get(f.EventID)
			fires[d.ID]++
			if dome && openOnly[d.ID] {
				t.Fatalf("seed %d: %s in a dome", seed, d.ID)
			}
			switch d.ID {
			case "chant_war":
				prev := evs[i-1]
				if prev.Type != events.TypeRunScored || prev.State.Inning < 7 || !effects.NewEventView(&prev).LeadChanged {
					t.Fatalf("seed %d: chant war after %s in the %d", seed, prev.Type, prev.State.Inning)
				}
			case "lighter_vigil":
				next := evs[i+1]
				if next.Type != events.TypeInningStart || next.State.Inning < 7 || ev.State.Score.Away != ev.State.Score.Home {
					t.Fatalf("seed %d: lighter vigil before %s in the %d, %+v", seed, next.Type, next.State.Inning, ev.State.Score)
				}
			case "scoreboard_restored":
				if cleared, _ := c.Get(f.Cleared); cleared == nil || cleared.Kind != flavor.KindHindrance || f.Cleared != active {
					t.Fatalf("seed %d: cleared %q while %q was active", seed, f.Cleared, active)
				}
				active = ""
			}
			if d.Trigger == flavor.TriggerRandom {
				// What could have been picked: the weights of the events that
				// qualified (a wind shift's pick came a little earlier, in the
				// same half-inning; close enough).
				moments++
				observed[d.ID]++
				total := 0.0
				w := map[string]float64{}
				for _, r := range random {
					if dome && openOnly[r.ID] || r.HasModifiers() && active != "" && d.ID != "wind_experiment" {
						continue
					}
					w[r.ID] = *r.Weight
					total += *r.Weight
				}
				for id, x := range w {
					expected[id] += x / total
				}
			}
			if d.HasModifiers() {
				active = d.ID
			}
		}
		end := evs[len(evs)-1].Payload.(events.GameEnd)
		runsWith += end.Away + end.Home
		if end.WinnerTeamID == s.Home.Team.ID {
			homeWith++
		}
		without := enginetest.RunGame(t, game(t, seed, noneC, none))
		end = without[len(without)-1].Payload.(events.GameEnd)
		runsWithout += end.Away + end.Home
		if end.WinnerTeamID == s.Home.Team.ID {
			homeWithout++
		}
	}
	if avg := float64(moments) / games; math.Abs(avg-1) > 0.05 {
		t.Errorf("%.3f random flavor events a game, want 1 ± 0.05", avg)
	}
	for _, r := range random {
		obs, exp := observed[r.ID]/float64(moments), expected[r.ID]/float64(moments)
		if math.Abs(obs-exp) > 0.02 {
			t.Errorf("%s: %.1f%% of random events, want %.1f%% ± 2", r.ID, 100*obs, 100*exp)
		}
	}
	for _, id := range starterIDs {
		t.Logf("%-20s %.3f a game", id, float64(fires[id])/games)
	}
	with, without := float64(homeWith)/games, float64(homeWithout)/games
	t.Logf("home wins %.3f with flavor events, %.3f without; runs a game %.2f and %.2f",
		with, without, float64(runsWith)/games, float64(runsWithout)/games)
	if math.Abs(with-without) > 0.02 {
		t.Errorf("home win rate %.3f with flavor events, %.3f without", with, without)
	}
	for _, id := range []string{"chant_war", "lighter_vigil", "scoreboard_restored"} {
		if fires[id] == 0 {
			t.Errorf("%s never fired", id)
		}
	}
}

// Determinism with all twelve on: the same seed gives the same game.
func TestStarterDeterminism(t *testing.T) {
	c := starters(t)
	p := flavor.DefaultParams()
	p.RatePerGame = 3
	for seed := uint64(1); seed <= 100; seed++ {
		a := enginetest.Hash(enginetest.RunGame(t, game(t, seed, c, p)))
		if b := enginetest.Hash(enginetest.RunGame(t, game(t, seed, c, p))); a != b {
			t.Fatalf("seed %d: two runs differ", seed)
		}
	}
}
