package games

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/eventscfg"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/teamabilities"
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

// GearMoments plans the gear moments hook (E20.3) when a game's snapshot
// has any Custom or Prototype piece in play: one entry per piece, in
// player-ID then slot order. A game without such gear gets no hook, so it
// stays byte-identical.
type GearMoments struct{}

// PlanHooks implements HookPlanner.
func (GearMoments) PlanHooks(snap Snapshot) ([]hooks.Spec, map[string]json.RawMessage, error) {
	var pieces []gear.MomentPiece
	for _, id := range slices.Sorted(maps.Keys(snap.Gear)) {
		side, team := "away", snap.Away.Team
		if _, ok := snap.Home.Players[id]; ok {
			side, team = "home", snap.Home.Team
		}
		catcher := slices.ContainsFunc(team.Lineup[:], func(s domain.LineupSlot) bool { return s.PlayerID == id && s.Position == domain.PosC })
		for _, p := range snap.Gear[id] { // slot order already
			if p.Rarity != gear.Custom && p.Rarity != gear.Prototype {
				continue
			}
			pieces = append(pieces, gear.MomentPiece{PlayerID: id, Side: side, Serial: p.Serial, Name: p.Name,
				Ref: gear.Ref(p.Name, p.Rarity), Rarity: p.Rarity, Slot: p.Slot,
				Moment: gear.MomentFor(p.Bonuses, catcher), Stolen: gear.IsStolen(p.Source)})
		}
	}
	spec, ok := gear.MomentsSpec(pieces)
	if !ok {
		return nil, nil, nil
	}
	return []hooks.Spec{spec}, nil, nil
}

// TeamAbilities plans a game's team ability hooks (E21.3) from the
// snapshot's grants: one spec of kind team per grant whose team plays and
// whose ability applies against the opponent. No grants, no specs.
type TeamAbilities struct{}

// PlanHooks implements HookPlanner.
func (TeamAbilities) PlanHooks(snap Snapshot) ([]hooks.Spec, map[string]json.RawMessage, error) {
	if len(snap.TeamAbilities) == 0 {
		return nil, nil, nil
	}
	specs, err := teamabilities.Plan(snap.TeamAbilities, snap.Away.Team.ID, snap.Home.Team.ID)
	return specs, nil, err
}
