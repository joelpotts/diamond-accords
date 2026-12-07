// Package multiseason plays N back-to-back seasons of the persistent
// league with the full offseason in a temporary SQLite database (E22.2,
// `simcli seasons`). It runs the server's own code: the league is seeded
// by league.Boot, each season is created, closed, audited and revealed by
// the weekly cycle (E16.4) with the server's step functions, and each
// game's setup is built by league.BuilderSetups and finished by
// store.FinishGame, exactly as the scheduler does. Only the playing
// differs: games are played in memory by the engine (no runner,
// narration or pacing) and the cycle runs on a fake clock. The numbers it
// collects become an internal/calibration/multiseason report.
package multiseason

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/league"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"

	_ "baseball-sim/internal/abilities/code"  // registers the code abilities (E9.2)
	_ "baseball-sim/internal/offseason/items" // registers the code items (E19.1)
)

// Paths are the files a run loads, as the server loads them.
type Paths struct {
	ContentDir string // content/
	SimConfig  string // config/sim.yaml
	Ratings    string // config/ratings.yaml
	League     string // config/league.yaml
	Cycle      string // config/cycle.default.yaml: the week's offsets and season overrides
}

// Env is everything a run reads from disk, loaded and validated once.
type Env struct {
	LeagueFile    gen.LeagueFile
	LeagueName    string // the league file's base name
	LeagueHash    string // hex SHA-256 of its bytes
	Gen           gen.Config
	Weights       ratings.Weights
	Constants     engine.Constants
	EngineVersion string
	Abilities     *abilities.Registry
	AbilityRows   []store.Ability
	Flavor        *flavor.Catalog
	Categories    *offseason.CategoryPool
	Items         *offseason.Registry
	Gear          *gear.Catalog
	GearConfig    gear.Config
	Sky           []league.SkyColor
	Stakes        []string
	Cycle         league.CycleConfig
}

// LoadEnv loads and validates every file, as the server's setup does.
func LoadEnv(p Paths) (Env, error) {
	wrap := func(err error) (Env, error) { return Env{}, fmt.Errorf("multiseason: %w", err) }
	var e Env
	var err error
	if e.Weights, err = ratings.LoadWeights(p.Ratings); err != nil {
		return wrap(err)
	}
	if e.Constants, err = simcfg.Load(p.SimConfig); err != nil {
		return wrap(err)
	}
	e.EngineVersion = engine.Version(e.Constants)
	params := abilities.Options{Params: abilities.ParamKeys(e.Constants.Params)}
	catalog, err := abilities.LoadDir(filepath.Join(p.ContentDir, "abilities"), params)
	if err != nil {
		return wrap(err)
	}
	if e.Abilities, err = abilities.NewRegistry(catalog); err != nil {
		return wrap(err)
	}
	if e.AbilityRows, err = league.AbilityRows(catalog, e.Abilities); err != nil {
		return wrap(err)
	}
	if e.Flavor, err = flavor.LoadDir(filepath.Join(p.ContentDir, "flavor"), flavor.Options{Params: abilities.ParamKeys(e.Constants.Params)}); err != nil {
		return wrap(err)
	}
	if e.Categories, err = offseason.LoadCategories(os.DirFS(filepath.Join(p.ContentDir, "categories"))); err != nil {
		return wrap(err)
	}
	items, err := offseason.LoadItems(os.DirFS(filepath.Join(p.ContentDir, "items")))
	if err != nil {
		return wrap(err)
	}
	if e.Items, err = offseason.NewRegistry(items); err != nil {
		return wrap(err)
	}
	if e.Gear, err = gear.LoadDir(filepath.Join(p.ContentDir, "gear"), gear.Options{Abilities: e.Abilities}); err != nil {
		return wrap(err)
	}
	e.GearConfig = gear.DefaultConfig()
	if e.Sky, err = league.LoadSkyColors(os.DirFS(p.ContentDir)); err != nil {
		return wrap(err)
	}
	if e.Stakes, err = league.LoadStakes(os.DirFS(p.ContentDir)); err != nil {
		return wrap(err)
	}
	names, err := gen.LoadNames(filepath.Join(p.ContentDir, "names"))
	if err != nil {
		return wrap(err)
	}
	e.Gen = gen.DefaultConfig(names)
	e.Gen.Abilities.Pool = gen.AbilityPool{
		Position: e.Abilities.Drawable(abilities.DrawPosition), Pitcher: e.Abilities.Drawable(abilities.DrawPitcher),
	}
	data, err := os.ReadFile(p.League)
	if err != nil {
		return wrap(err)
	}
	e.LeagueName = filepath.Base(p.League)
	if e.LeagueFile, err = gen.ParseLeagueFile(e.LeagueName, data); err != nil {
		return wrap(err)
	}
	if err := e.LeagueFile.Validate(names.Teams); err != nil {
		return wrap(err)
	}
	sum := sha256.Sum256(data)
	e.LeagueHash = hex.EncodeToString(sum[:])
	if e.Cycle, err = league.LoadCycleConfig(p.Cycle); err != nil {
		return wrap(err)
	}
	return e, nil
}
