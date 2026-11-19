package main

import (
	"fmt"
	"os"
	"path/filepath"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/models"
	"baseball-sim/internal/eventscfg"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/hooks"
)

// env is what every subcommand loads once and shares (all immutable).
type env struct {
	constants engine.Constants
	version   string
	names     gen.Names
	content   string              // content directory
	abilities *abilities.Registry // data and code abilities (E9.1, E9.2)
	flavor    *flavor.Catalog     // flavor events (E10.4); nil plays none
	events    eventscfg.Config    // which global hooks games get (E10.5); --events
}

func loadEnv(contentDir, simConfig string) (env, error) {
	return loadEnvWith(contentDir, simConfig, nil)
}

// loadEnvWith is loadEnv with sim.yaml keys overridden (calibrate --set).
func loadEnvWith(contentDir, simConfig string, overrides []simcfg.Override) (env, error) {
	c, err := simcfg.LoadWithOverrides(simConfig, overrides)
	if err != nil {
		return env{}, err
	}
	names, err := gen.LoadNames(filepath.Join(contentDir, "names"))
	if err != nil {
		return env{}, err
	}
	// An invalid ability definition stops simcli too (E9.1).
	catalog, err := abilities.LoadDir(filepath.Join(contentDir, "abilities"), abilities.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		return env{}, err
	}
	reg, err := abilities.NewRegistry(catalog)
	if err != nil {
		return env{}, err
	}
	fl, err := flavor.LoadDir(filepath.Join(contentDir, "flavor"), flavor.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		return env{}, err
	}
	return env{constants: c, version: engine.Version(c), names: names, content: contentDir, abilities: reg, flavor: fl, events: eventscfg.Defaults()}, nil
}

// newResolvers builds the models: pitch, ball in play and the running
// game. A variable so tests can make a game fail.
var newResolvers = models.New

// league generates teams in memory (no database) and snapshots them.
// withAbilities gives players random abilities, as a seeded league has.
func (e env) league(seed uint64, teams int, mode string, withAbilities bool) ([]engine.TeamSnapshot, error) {
	opts := gen.LeagueOptions{Seed: seed, Teams: teams, Leagues: 1, DivisionsPerLeague: 1}
	switch mode {
	case "normal":
	case "average":
		opts.Mode, opts.NeutralParks = gen.ModeAllAverage, true
	default:
		return nil, usageError{fmt.Sprintf("--mode %q: want normal or average", mode)}
	}
	cfg := gen.DefaultConfig(e.names)
	if e.abilities != nil && withAbilities {
		// Drawn at random, as cmd/seed does (E9.3); all-average players get none.
		cfg.Abilities.Pool = gen.AbilityPool{
			Position: e.abilities.Drawable(abilities.DrawPosition), Pitcher: e.abilities.Drawable(abilities.DrawPitcher),
		}
	}
	gl, err := gen.GenerateLeague(opts, cfg)
	if err != nil {
		return nil, usageError{err.Error()}
	}
	byID := make(map[domain.PlayerID]domain.Player, len(gl.Players))
	for _, p := range gl.Players {
		byID[p.ID] = p
	}
	out := make([]engine.TeamSnapshot, 0, len(gl.Teams))
	for _, t := range gl.Teams {
		ps := make([]domain.Player, 0, len(t.Roster))
		for _, id := range t.Roster {
			ps = append(ps, byID[id])
		}
		ts, err := engine.NewTeamSnapshot(t, ps)
		if err != nil {
			return nil, err
		}
		out = append(out, ts)
	}
	return out, nil
}

// setup is one game's engine setup, with the players' abilities (built
// through the same specs a stored game uses, E8.5).
func (e env) setup(gameID string, seed uint64, away, home engine.TeamSnapshot) (engine.Setup, error) {
	p, b, ch := newResolvers(e.constants)
	s := engine.Setup{
		GameID: gameID, Seed: seed, Away: away, Home: home, Rules: engine.DefaultRules(),
		Version: e.version, Constants: e.constants, Pitch: p, BIP: b, Chaos: ch,
	}
	// The global hooks as the server plans them, with the home park and the
	// events config (E10.5): the weather, the wind's carry, the flavor events.
	specs, defs, err := e.events.Plan(e.flavor, home.Team.Park)
	if err != nil {
		return engine.Setup{}, err
	}
	for i := range specs {
		if specs[i].Definition != "" {
			if specs[i].DefinitionHash, err = hooks.DefinitionHash(defs[specs[i].Definition]); err != nil {
				return engine.Setup{}, err
			}
		}
	}
	m, err := hooks.NewManifest(specs)
	if err != nil {
		return engine.Setup{}, err
	}
	global, err := hooks.BuildAll(m, hooks.BuildEnv{Definitions: defs})
	if err != nil {
		return engine.Setup{}, err
	}
	s.Hooks = global
	if e.abilities != nil {
		hs, err := e.abilities.BuildRoster(away, home)
		if err != nil {
			return engine.Setup{}, err
		}
		s.Hooks = append(s.Hooks, hs...)
	}
	return s, nil
}

// withEvents sets the events config from an --events flag: "default" (or
// empty), "off", or a YAML file in the shape of config/events.yaml.
func (e *env) withEvents(spec string) error {
	switch spec {
	case "", "default":
		e.events = eventscfg.Defaults()
		return nil
	case "off":
		e.events = eventscfg.Off()
		return nil
	}
	raw, err := os.ReadFile(spec)
	if err != nil {
		return usageError{fmt.Sprintf("--events: %v", err)}
	}
	cfg, err := eventscfg.Defaults().MergeFile(raw)
	if err == nil {
		err = cfg.Validate(e.flavor)
	}
	if err != nil {
		return usageError{fmt.Sprintf("--events %s: %v", spec, err)}
	}
	e.events = cfg
	return nil
}

// usageError is a bad flag or argument: exit code 2.
type usageError struct{ msg string }

func (u usageError) Error() string { return u.msg }
