// Command seed generates a league from a seed and writes it to the
// database. Re-running with the same flags changes nothing; a different
// league needs --reset.
//
//	seed --seed 1 --teams 6 --leagues 2 --divisions 1
//	seed --dry-run --mode average     # print the distribution report only
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/store"

	_ "baseball-sim/internal/abilities/code" // registers the code abilities (E9.2)
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

// flags holds the parsed command line.
type flags struct {
	seed                      uint64
	teams, leagues, divisions int
	mode                      string
	season                    string
	reset, dryRun             bool
	ratingsPath               string
}

func parseFlags(args []string, stderr io.Writer) (flags, error) {
	var f flags
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Uint64Var(&f.seed, "seed", 1, "generation seed; the only source of variation")
	fs.IntVar(&f.teams, "teams", 30, "number of teams")
	fs.IntVar(&f.leagues, "leagues", 2, "number of leagues")
	fs.IntVar(&f.divisions, "divisions", 3, "divisions per league")
	fs.StringVar(&f.mode, "mode", "normal", "normal, or average (all-average players and neutral parks: the calibration league)")
	fs.StringVar(&f.season, "season", "exhibition", "season the rosters belong to (created as a draft if missing)")
	fs.BoolVar(&f.reset, "reset", false, "delete the existing league first")
	fs.BoolVar(&f.dryRun, "dry-run", false, "generate and print the distribution report; no database")
	fs.StringVar(&f.ratingsPath, "ratings", "", "ratings weights file (default RATINGS_CONFIG_PATH)")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	if fs.NArg() > 0 {
		return f, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	if f.mode != "normal" && f.mode != "average" {
		return f, fmt.Errorf("--mode %q: want normal or average", f.mode)
	}
	if f.season == "" {
		return f, errors.New("--season must not be empty")
	}
	return f, nil
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	start := time.Now()
	f, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}
	cfg, err := config.Load(config.Requirements{DB: !f.dryRun})
	if err != nil {
		return err
	}
	logger := logging.New(stderr, cfg.Level(), cfg.LogFormat)

	if f.ratingsPath == "" {
		f.ratingsPath = cfg.RatingsConfigPath
	}
	weights, err := ratings.LoadWeights(f.ratingsPath)
	if err != nil {
		return err
	}
	names, err := gen.LoadNames(filepath.Join(cfg.ContentDir, "names"))
	if err != nil {
		return err
	}
	// The ability catalog (E9.1): validated before anything is written.
	constants, err := simcfg.Load(cfg.SimConfigPath)
	if err != nil {
		return err
	}
	catalog, err := abilities.LoadDir(filepath.Join(cfg.ContentDir, "abilities"), abilities.Options{Params: abilities.ParamKeys(constants.Params)})
	if err != nil {
		return err
	}
	registry, err := abilities.NewRegistry(catalog) // a data/code ID clash stops it here
	if err != nil {
		return err
	}

	opts := gen.LeagueOptions{Seed: f.seed, Teams: f.teams, Leagues: f.leagues, DivisionsPerLeague: f.divisions}
	if f.mode == "average" {
		opts.Mode, opts.NeutralParks = gen.ModeAllAverage, true
	}
	// Generating first validates the sizes (e.g. 7 teams can't split into
	// 2 divisions) before the database is touched.
	// Abilities are drawn at random from what each kind of player may roll
	// (E9.3); all-average players get none.
	genCfg := gen.DefaultConfig(names)
	genCfg.Abilities.Pool = gen.AbilityPool{
		Position: registry.Drawable(abilities.DrawPosition), Pitcher: registry.Drawable(abilities.DrawPitcher),
	}
	gl, err := gen.GenerateLeague(opts, genCfg)
	if err != nil {
		return err
	}

	if f.dryRun {
		fmt.Fprint(stdout, gen.TeamsReport(gl))
		fmt.Fprint(stdout, gen.Summarize(gl.Players).String())
		return nil
	}

	st, err := store.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	rows, err := abilityRows(catalog, registry)
	if err != nil {
		return err
	}
	if err := st.UpsertAbilities(ctx, rows); err != nil {
		return err
	}

	seasonName := f.season
	if f.season == "exhibition" {
		seasonName = "Exhibition"
	}
	res, err := st.SeedLeague(ctx, store.SeedRequest{
		Options: opts, League: gl, SeasonID: f.season, SeasonName: seasonName,
		Weights: weights, Reset: f.reset,
	})
	if errors.Is(err, store.ErrLeagueExists) {
		return fmt.Errorf("%w; run again with --reset to replace it", err)
	}
	if err != nil {
		return err
	}

	if res.NewVersions > 0 {
		logger.Warn("attributes changed for existing players; added new versions", "players", res.NewVersions)
	}
	pitchers := 0
	for _, p := range gl.Players {
		if p.CanPitch() {
			pitchers++
		}
	}
	logger.Info("league seeded",
		slog.Uint64("seed", f.seed),
		slog.String("database", cfg.DatabasePath),
		logging.Season(f.season),
		slog.Int("teams", res.Teams),
		slog.Int("players", res.Players),
		slog.Int("pitchers", pitchers),
		slog.Int("new_players", res.NewPlayers),
		slog.Int("new_attribute_versions", res.NewVersions),
		slog.Bool("reset", f.reset),
		slog.Duration("elapsed", time.Since(start)),
	)
	return nil
}

// abilityRows are the abilities table: data abilities with their
// canonical definition (what games store), code abilities with their Meta
// as JSON (E9.2).
func abilityRows(c *abilities.Catalog, r *abilities.Registry) ([]store.Ability, error) {
	var rows []store.Ability
	for _, id := range r.IDs() {
		info, _ := r.Info(id)
		row := store.Ability{ID: id, Name: info.Name, Description: info.Description, Kind: info.Kind}
		if raw, ok := c.Definition(id); ok {
			d, _ := c.Get(id)
			row.Definition, row.Version = string(raw), int64(d.Version)
		} else {
			meta, _ := abilities.CodeMeta(id)
			raw, err := json.Marshal(meta)
			if err != nil {
				return nil, err
			}
			// The table's version is a number; a code ability's version is
			// a string, kept whole in its definition.
			row.Definition, row.Version = string(raw), 1
			if v, err := strconv.ParseInt(meta.Version, 10, 64); err == nil {
				row.Version = v
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}
