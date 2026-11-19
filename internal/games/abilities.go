package games

import (
	"encoding/json"
	"errors"
	"maps"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/eventscfg"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/hooks"
)

// RosterAbilities plans a game's ability hooks: one per player ability,
// data or code (E9.2).
type RosterAbilities struct {
	Registry *abilities.Registry
}

// PlanHooks implements HookPlanner.
func (r RosterAbilities) PlanHooks(snap Snapshot) ([]hooks.Spec, map[string]json.RawMessage, error) {
	return r.Registry.PlanRoster(snap.Away, snap.Home)
}

// Planners combines planners: the global hooks (E10.5) and the roster's
// abilities, say. Their specs and definitions are merged.
type Planners []HookPlanner

// PlanHooks implements HookPlanner.
func (ps Planners) PlanHooks(snap Snapshot) ([]hooks.Spec, map[string]json.RawMessage, error) {
	var specs []hooks.Spec
	defs := map[string]json.RawMessage{}
	var errs []error
	for _, p := range ps {
		s, d, err := p.PlanHooks(snap)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		specs = append(specs, s...)
		maps.Copy(defs, d)
	}
	return specs, defs, errors.Join(errs...)
}

// GlobalEvents plans the global hooks every new game gets (E10.5): the
// weather (E10.1), the wind's carry (E10.3) and the flavor events (E10.4),
// as the events config says, with the game's park.
type GlobalEvents struct {
	Flavor *flavor.Catalog // nil or empty: no flavor hook
	// Events is the config new games get (a season's, or the defaults) when
	// the game doesn't bring its own (an exhibition's override). Nil means
	// eventscfg.Defaults.
	Events *eventscfg.Config
}

// PlanHooks implements HookPlanner.
func (g GlobalEvents) PlanHooks(snap Snapshot) ([]hooks.Spec, map[string]json.RawMessage, error) {
	park := snap.Park
	if park.Name == "" {
		park = snap.Home.Team.Park
	}
	cfg := eventscfg.Defaults()
	switch {
	case snap.Events != nil:
		cfg = *snap.Events
	case g.Events != nil:
		cfg = *g.Events
	}
	return cfg.Plan(g.Flavor, park)
}

// ValidateEvents checks an events config against the flavor catalog.
func (g GlobalEvents) ValidateEvents(cfg eventscfg.Config) error { return cfg.Validate(g.Flavor) }

// ValidateEvents checks an events config with the planners that know the
// flavor catalog.
func (ps Planners) ValidateEvents(cfg eventscfg.Config) error {
	for _, p := range ps {
		if v, ok := p.(interface{ ValidateEvents(eventscfg.Config) error }); ok {
			if err := v.ValidateEvents(cfg); err != nil {
				return err
			}
		}
	}
	return nil
}
