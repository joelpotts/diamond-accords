package eventscfg_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/eventscfg"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/hooks"
)

func catalog(t testing.TB) *flavor.Catalog {
	t.Helper()
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := flavor.LoadDir("../../content/flavor", flavor.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func ids(specs []hooks.Spec) []string {
	var out []string
	for _, s := range specs {
		out = append(out, s.ID)
	}
	return out
}

func TestDefaults(t *testing.T) {
	cat := catalog(t)
	d := eventscfg.Defaults()
	if err := d.Validate(cat); err != nil {
		t.Fatal(err)
	}
	specs, defs, err := d.Plan(cat, domain.Park{Name: "Test Park"})
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(specs); !slices.Equal(got, []string{"weather", "wind", "flavor"}) {
		t.Fatalf("specs %v", got)
	}
	if specs[1].Params["ftPerMph"] != 3.0 || specs[1].Params["minLaDeg"] != 10.0 {
		t.Errorf("wind params %v", specs[1].Params)
	}
	if specs[2].Params["ratePerGame"] != 1.0 || specs[2].Params["maxPerGame"] != 3.0 || specs[2].Params["maxActive"] != 1.0 {
		t.Errorf("flavor params %v", specs[2].Params)
	}
	if len(defs[flavor.DefinitionKey]) == 0 {
		t.Error("no flavor definitions")
	}
	// Defaults() hands out copies.
	d.Flavor.Events = map[string]flavor.EventParams{"x": {}}
	if eventscfg.Defaults().Flavor.Events != nil && len(eventscfg.Defaults().Flavor.Events) != 0 {
		t.Error("Defaults shares its map")
	}
}

func TestMerge(t *testing.T) {
	d := eventscfg.Defaults()
	c, err := d.Merge([]byte(`{"wind": {"ft_per_mph": 4.0}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := d
	want.Wind.FtPerMph = 4
	if c.Wind != want.Wind || c.Weather != d.Weather || c.Flavor.RatePerGame != d.Flavor.RatePerGame {
		t.Errorf("merged %+v", c)
	}

	c, err = d.Merge([]byte(`{"flavor": {"events": {"brownout": {"enabled": false}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	e := c.Flavor.Events["brownout"]
	if len(c.Flavor.Events) != 1 || e.Enabled == nil || *e.Enabled || e.Weight != nil || !c.Flavor.Enabled {
		t.Errorf("merged %+v", c.Flavor)
	}
	if len(d.Flavor.Events) != 0 {
		t.Error("the base changed")
	}

	if c, err = d.Merge([]byte(`"off"`)); err != nil || c.Weather.Enabled || c.Wind.Enabled || c.Flavor.Enabled {
		t.Errorf("off: %+v %v", c, err)
	}
	// YAML works too, and null changes nothing.
	if c, err = d.Merge([]byte("flavor:\n  max_per_game: 2\n")); err != nil || c.Flavor.MaxPerGame != 2 {
		t.Errorf("yaml: %+v %v", c, err)
	}
	if c, err = d.Merge([]byte(`null`)); err != nil || c.Wind != d.Wind {
		t.Errorf("null: %+v %v", c, err)
	}
}

func TestInvalid(t *testing.T) {
	cat := catalog(t)
	for _, tc := range []struct{ name, in, want string }{
		{"chance", `{"flavor":{"events":{"brownout":{"chance":1.2}}}}`, "events.flavor.events.brownout.chance"},
		{"weight", `{"flavor":{"events":{"brownout":{"weight":-1}}}}`, "events.flavor.events.brownout.weight"},
		{"wind without weather", `{"weather":{"enabled":false}}`, "events.wind.enabled"},
		{"unknown event", `{"flavor":{"events":{"brwonout":{"enabled":false}}}}`, "events.flavor.events.brwonout"},
		{"rate", `{"flavor":{"rate_per_game":6}}`, "events.flavor.rate_per_game"},
		{"max per game", `{"flavor":{"max_per_game":11}}`, "events.flavor.max_per_game"},
		{"max active", `{"flavor":{"max_active":0}}`, "events.flavor.max_active"},
		{"carry", `{"wind":{"ft_per_mph":11}}`, "events.wind.ft_per_mph"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := eventscfg.Defaults().Merge([]byte(tc.in))
			if err == nil {
				err = c.Validate(cat)
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %v, want one naming %s", err, tc.want)
			}
		})
	}
	for in, want := range map[string]string{
		`{"wnid":{}}`:                                "events.wnid: unknown key",
		`{"wind":{"ft_per_meter":1}}`:                "events.wind.ft_per_meter: unknown key",
		`{"flavor":{"events":{"brownout":{"x":1}}}}`: "events.flavor.events.brownout.x: unknown key",
		`{"wind":{"enabled":"yes"}}`:                 "events",
	} {
		if _, err := eventscfg.Defaults().Merge([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", in, err, want)
		}
	}
}

func TestPlanOffAndDisabled(t *testing.T) {
	cat := catalog(t)
	park := domain.Park{Name: "P"}
	specs, defs, err := eventscfg.Off().Plan(cat, park)
	if err != nil || len(specs) != 0 || len(defs) != 0 {
		t.Errorf("off: %v %v %v", specs, defs, err)
	}
	c, _ := eventscfg.Defaults().Merge([]byte(`{"wind":{"enabled":false},"flavor":{"enabled":false}}`))
	specs, _, err = c.Plan(cat, park)
	if err != nil || !slices.Equal(ids(specs), []string{"weather"}) {
		t.Errorf("only weather: %v %v", ids(specs), err)
	}
}

// With the weather off, a flavor event that shifts the wind is switched off.
func TestPlanWithoutWeatherDropsWindShifts(t *testing.T) {
	cat := catalog(t)
	c, _ := eventscfg.Defaults().Merge([]byte(`{"weather":{"enabled":false},"wind":{"enabled":false}}`))
	specs, _, err := c.Plan(cat, domain.Park{Name: "P"})
	if err != nil || !slices.Equal(ids(specs), []string{"flavor"}) {
		t.Fatalf("%v %v", ids(specs), err)
	}
	events, _ := specs[0].Params["events"].(map[string]any)
	off := 0
	for _, id := range cat.IDs() {
		d, _ := cat.Get(id)
		for _, a := range d.Actions {
			if a.WindShift != nil {
				off++
				e, _ := events[id].(map[string]any)
				if e["enabled"] != false {
					t.Errorf("%s still enabled: %v", id, events[id])
				}
			}
		}
	}
	if off == 0 {
		t.Fatal("no wind-shift event in the catalog to check")
	}
}

func TestSpecsAreStable(t *testing.T) {
	cat := catalog(t)
	c, _ := eventscfg.Defaults().Merge([]byte(`{"flavor":{"events":{"chant_war":{"chance":0.5},"brownout":{"weight":2}}}}`))
	var hashes []string
	for range 5 {
		specs, defs, err := c.Plan(cat, domain.Park{Name: "P"})
		if err != nil {
			t.Fatal(err)
		}
		m, err := hooks.NewManifest(specs)
		if err != nil {
			t.Fatal(err)
		}
		_ = defs
		hashes = append(hashes, m.Hash())
	}
	if !slices.Equal(hashes, slices.Repeat(hashes[:1], 5)) {
		t.Errorf("hashes differ: %v", hashes)
	}
}

func TestMergeFile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "config", "events.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := eventscfg.Off().MergeFile(raw)
	if err != nil || c.Flavor.Enabled != true || c.Wind.FtPerMph != 3 {
		t.Errorf("%+v %v", c, err)
	}
	if _, err := eventscfg.Defaults().MergeFile([]byte("wind: {}")); err == nil {
		t.Error("a file without the events key was accepted")
	}
}
