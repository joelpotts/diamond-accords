// Package eventscfg is the "events" config block (E10.5): which global hooks
// (the pregame wind, the wind's carry, flavor events) a game gets and how
// they're tuned. The defaults are config/events.yaml; seasons and
// exhibitions give only what they change. It sits above gameevents and
// flavor, which it turns into hook specs.
//
// Unlike config/sim.yaml this is per-game input, not part of the engine
// version: the resolved params are stored in games.hooks, so a game replays
// with the config it was played with.
package eventscfg

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	configfiles "baseball-sim/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/gameevents"
	"baseball-sim/internal/hooks"
)

// Config is the events block.
type Config struct {
	Weather Weather `json:"weather"`
	Wind    Wind    `json:"wind"`
	Flavor  Flavor  `json:"flavor"`
}

// Weather is the pregame wind (E10.1).
type Weather struct {
	Enabled bool `json:"enabled"`
}

// Wind is the wind's carry (E10.3). It needs the weather.
type Wind struct {
	Enabled  bool    `json:"enabled"`
	FtPerMph float64 `json:"ft_per_mph"`
	MinLADeg float64 `json:"min_la_deg"`
}

// Flavor is the flavor events (E10.4, E10.6): as a group, and one by one.
type Flavor struct {
	Enabled     bool                          `json:"enabled"`
	RatePerGame float64                       `json:"rate_per_game"`
	MaxPerGame  int                           `json:"max_per_game"`
	MaxActive   int                           `json:"max_active"`
	Events      map[string]flavor.EventParams `json:"events"`
}

var defaults = sync.OnceValues(func() (Config, error) {
	var file struct {
		Events any `yaml:"events"`
	}
	if err := yaml.Unmarshal(configfiles.EventsYAML, &file); err != nil {
		return Config{}, fmt.Errorf("eventscfg: config/events.yaml: %w", err)
	}
	// The file starts from zero values: it must say everything.
	c, err := Config{}.merge(file.Events)
	if err != nil {
		return Config{}, fmt.Errorf("eventscfg: config/events.yaml: %w", err)
	}
	return c, nil
})

// Defaults is config/events.yaml.
func Defaults() Config {
	c, err := defaults()
	if err != nil {
		panic(err) // the embedded file is checked by a test
	}
	return c.clone()
}

// Off is every global hook disabled: no wind, no flavor events.
func Off() Config {
	c := Defaults()
	c.Weather.Enabled, c.Wind.Enabled, c.Flavor.Enabled = false, false, false
	return c
}

func (c Config) clone() Config {
	c.Flavor.Events = maps.Clone(c.Flavor.Events)
	return c
}

// Merge returns c with override applied: JSON (or YAML) in the shape of the
// block, giving only the fields to change. The string "off" is Off().
// Unknown keys are errors naming their path, so typos don't do nothing. The
// result is not validated: Validate it.
func (c Config) Merge(override []byte) (Config, error) {
	if s := strings.TrimSpace(string(override)); s == `"off"` || s == "off" {
		return Off(), nil
	}
	var v any
	if err := yaml.Unmarshal(override, &v); err != nil {
		return Config{}, fmt.Errorf("events: %w", err)
	}
	return c.merge(v)
}

// MergeFile is Merge for a file in the shape of config/events.yaml: the
// block under a top-level "events" key.
func (c Config) MergeFile(raw []byte) (Config, error) {
	var v map[string]any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		return Config{}, fmt.Errorf("events file: %w", err)
	}
	body, ok := v["events"]
	if !ok || len(v) != 1 {
		return Config{}, errors.New("events file: want a single top-level key, events")
	}
	return c.merge(body)
}

func (c Config) merge(v any) (Config, error) {
	if v == nil {
		return c.clone(), nil
	}
	if errs := unknownKeys("events", v, reflect.TypeOf(Config{})); len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return Config{}, fmt.Errorf("events: %w", err)
	}
	out := c.clone()
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return Config{}, fmt.Errorf("events: %w", err)
	}
	return out, nil
}

// unknownKeys walks a decoded value against t's json tags and reports every
// key t doesn't have, by path.
func unknownKeys(path string, v any, t reflect.Type) []error {
	var errs []error
	switch t.Kind() {
	case reflect.Struct:
		m, ok := v.(map[string]any)
		if !ok {
			return []error{fmt.Errorf("%s: want an object", path)}
		}
		fields := map[string]reflect.Type{}
		for i := range t.NumField() {
			name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
			fields[name] = t.Field(i).Type
		}
		for _, k := range slices.Sorted(maps.Keys(m)) {
			ft, ok := fields[k]
			if !ok {
				errs = append(errs, fmt.Errorf("%s.%s: unknown key", path, k))
				continue
			}
			errs = append(errs, unknownKeys(path+"."+k, m[k], ft)...)
		}
	case reflect.Map:
		if v == nil {
			return nil
		}
		m, ok := v.(map[string]any)
		if !ok {
			return []error{fmt.Errorf("%s: want an object", path)}
		}
		for _, k := range slices.Sorted(maps.Keys(m)) {
			errs = append(errs, unknownKeys(path+"."+k, m[k], t.Elem())...)
		}
	case reflect.Pointer:
		if v == nil {
			return nil
		}
		return unknownKeys(path, v, t.Elem())
	}
	return errs
}

// Validate checks ranges and, against the flavor catalog, event IDs; every
// error names its path, e.g. events.flavor.events.brownout.weight. A nil
// catalog skips the ID check.
func (c Config) Validate(cat *flavor.Catalog) error {
	var errs []error
	add := func(path, format string, args ...any) {
		errs = append(errs, fmt.Errorf("events.%s: %s", path, fmt.Sprintf(format, args...)))
	}
	if c.Wind.Enabled && !c.Weather.Enabled {
		add("wind.enabled", "true, but weather.enabled is false: the wind depends on the weather")
	}
	if !(c.Wind.FtPerMph >= 0 && c.Wind.FtPerMph <= 10) {
		add("wind.ft_per_mph", "%v, want 0..10", c.Wind.FtPerMph)
	}
	if !(c.Wind.MinLADeg >= -90 && c.Wind.MinLADeg <= 90) {
		add("wind.min_la_deg", "%v, want -90..90", c.Wind.MinLADeg)
	}
	f := c.Flavor
	if !(f.RatePerGame >= 0 && f.RatePerGame <= 5) || math.IsNaN(f.RatePerGame) {
		add("flavor.rate_per_game", "%v, want 0..5", f.RatePerGame)
	}
	if f.MaxPerGame < 0 || f.MaxPerGame > 10 {
		add("flavor.max_per_game", "%d, want 0..10", f.MaxPerGame)
	}
	if f.MaxActive < 1 {
		add("flavor.max_active", "%d, want >= 1", f.MaxActive)
	}
	for _, id := range slices.Sorted(maps.Keys(f.Events)) {
		e := f.Events[id]
		p := "flavor.events." + id
		if cat != nil {
			if _, ok := cat.Get(id); !ok {
				add(p, "unknown flavor event (have %s)", strings.Join(cat.IDs(), ", "))
				continue
			}
		}
		if e.Weight != nil && !(*e.Weight >= 0) {
			add(p+".weight", "%v, want >= 0", *e.Weight)
		}
		if e.Chance != nil && !(*e.Chance >= 0 && *e.Chance <= 1) {
			add(p+".chance", "%v, want 0..1", *e.Chance)
		}
	}
	return errors.Join(errs...)
}

// Plan is the global hooks for a game in park, in a fixed order, with the
// definitions they name (the flavor events', stored with the game). Disabled
// hooks are left out. With the weather off, flavor events that shift the wind
// are switched off too. The config is validated first.
func (c Config) Plan(cat *flavor.Catalog, park domain.Park) ([]hooks.Spec, map[string]json.RawMessage, error) {
	if err := c.Validate(cat); err != nil {
		return nil, nil, err
	}
	var specs []hooks.Spec
	defs := map[string]json.RawMessage{}
	if c.Weather.Enabled {
		specs = append(specs, gameevents.WeatherSpec(park))
	}
	if c.Wind.Enabled {
		specs = append(specs, gameevents.WindSpec(gameevents.WindParams{FtPerMph: c.Wind.FtPerMph, MinLADeg: c.Wind.MinLADeg}))
	}
	if c.Flavor.Enabled {
		params := flavor.Params{
			RatePerGame: c.Flavor.RatePerGame, MaxPerGame: c.Flavor.MaxPerGame, MaxActive: c.Flavor.MaxActive,
			Events: maps.Clone(c.Flavor.Events),
		}
		if !c.Weather.Enabled && cat.Len() > 0 {
			for _, id := range cat.IDs() {
				d, _ := cat.Get(id)
				for _, a := range d.Actions {
					if a.WindShift != nil {
						if params.Events == nil {
							params.Events = map[string]flavor.EventParams{}
						}
						off := false
						e := params.Events[id]
						e.Enabled = &off
						params.Events[id] = e
					}
				}
			}
		}
		spec, def, err := flavor.Spec(cat, params, park)
		if err != nil {
			return nil, nil, err
		}
		if spec != nil {
			specs = append(specs, *spec)
			defs[flavor.DefinitionKey] = def
		}
	}
	return specs, defs, nil
}
