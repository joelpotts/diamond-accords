// Command seed generates a league from a seed and writes it to the
// database. Re-running with the same flags changes nothing; a different
// league needs --reset.
//
//	seed --seed 1 --teams 6 --leagues 2 --divisions 1
//	seed --dry-run --mode average     # print the distribution report only
//	seed --league config/league.yaml  # the persistent league (E16.2)
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/league"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"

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
	league                    string // a league file (E16.2): seed and size come from it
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
	fs.StringVar(&f.league, "league", "", "seed the persistent league from this league file (config/league.yaml); takes the seed and size from it")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	if f.league != "" {
		var clash []string
		fs.Visit(func(fl *flag.Flag) {
			switch fl.Name {
			case "seed", "teams", "leagues", "divisions", "mode":
				clash = append(clash, "--"+fl.Name)
			}
		})
		if len(clash) > 0 {
			return f, fmt.Errorf("--league takes the seed and size from the file: leave out %s", strings.Join(clash, ", "))
		}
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

	// The gear catalog (E20.1): validated before anything is written.
	gearCat, err := gear.LoadDir(filepath.Join(cfg.ContentDir, "gear"), gear.Options{Abilities: registry})
	if err != nil {
		return err
	}

	// Abilities are drawn at random from what each kind of player may roll
	// (E9.3); all-average players get none.
	genCfg := gen.DefaultConfig(names)
	genCfg.Abilities.Pool = gen.AbilityPool{
		Position: registry.Drawable(abilities.DrawPosition), Pitcher: registry.Drawable(abilities.DrawPitcher),
	}
	if f.league != "" {
		return runLeagueFile(ctx, f, cfg, logger, genCfg, weights, catalog, registry, gearCat, stdout)
	}

	opts := gen.LeagueOptions{Seed: f.seed, Teams: f.teams, Leagues: f.leagues, DivisionsPerLeague: f.divisions}
	if f.mode == "average" {
		opts.Mode, opts.NeutralParks = gen.ModeAllAverage, true
	}
	// Generating first validates the sizes (e.g. 7 teams can't split into
	// 2 divisions) before the database is touched.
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
	rows, err := league.AbilityRows(catalog, registry)
	if err != nil {
		return err
	}
	if err := st.UpsertAbilities(ctx, rows); err != nil {
		return err
	}
	if err := st.UpsertGearTypes(ctx, gearCat.Types()); err != nil {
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

// runLeagueFile is seed --league (E16.2): the persistent league from a
// league file. With --dry-run it prints the league. Otherwise an empty
// database is seeded, the same file league is checked (cosmetic edits
// applied and printed, structural ones refused) and a random league is
// refused unless --reset replaces it.
func runLeagueFile(ctx context.Context, f flags, cfg config.Config, logger *slog.Logger, genCfg gen.Config,
	weights ratings.Weights, catalog *abilities.Catalog, registry *abilities.Registry, gearCat *gear.Catalog, stdout io.Writer) error {
	data, err := os.ReadFile(f.league)
	if err != nil {
		return err
	}
	lf, err := gen.ParseLeagueFile(filepath.Base(f.league), data)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	gl, err := gen.GenerateFromFile(lf, genCfg) // validates the file
	if err != nil {
		return err
	}
	if f.dryRun {
		fmt.Fprint(stdout, gen.TeamsReport(gl))
		fmt.Fprintln(stdout, "parks:")
		for _, t := range gl.Teams {
			fmt.Fprintf(stdout, "  %-30s %s\n", t.Park.Name, gen.ProfileOf(t.Park))
		}
		fmt.Fprint(stdout, gen.Summarize(gl.Players).String())
		return printStartingGear(stdout, gearCat, gl, lf.Seed)
	}

	st, err := store.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	rows, err := league.AbilityRows(catalog, registry)
	if err != nil {
		return err
	}
	if err := st.UpsertGearTypes(ctx, gearCat.Types()); err != nil {
		return err
	}
	startingGear := league.StartingGear(gearCat, gear.DefaultConfig(), lf.Seed)
	meta, err := st.LeagueMeta(ctx)
	if err != nil {
		return err
	}
	switch {
	case f.reset:
		if err := st.UpsertAbilities(ctx, rows); err != nil {
			return err
		}
		res, err := st.SeedFileLeague(ctx, store.FileSeedRequest{League: gl, Seed: lf.Seed, ConfigHash: hash, Weights: weights, Reset: true,
			After: func(ctx context.Context, q *db.Queries) error { return startingGear(ctx, q, gl) }})
		if err != nil {
			return err
		}
		logger.Info("league seeded from file", slog.String("file", f.league), slog.Uint64("seed", lf.Seed), slog.Int("teams", res.Teams), slog.Bool("reset", true))
		return nil
	case meta.Source == store.SourceRandom:
		return fmt.Errorf("%w (a random league, %d teams); run again with --reset to replace it", store.ErrLeagueExists, meta.Teams)
	}
	res, err := league.Boot(ctx, league.BootDeps{
		Store: st, File: lf, FileHash: hash, Gen: genCfg, Weights: weights, Abilities: rows, Logger: logger,
		StartingGear: startingGear,
	})
	if err != nil {
		return err
	}
	for _, c := range res.Changes {
		fmt.Fprintln(stdout, c)
	}
	logger.Info("league ready", slog.String("file", f.league), slog.String("mode", string(res.Mode)),
		slog.Uint64("seed", res.LeagueSeed), slog.Int("teams", res.Teams), slog.Int("changes", len(res.Changes)))
	return nil
}

// printStartingGear is --league --dry-run's starting gear (E20.1): each
// piece's holder, slot and name, then a count by type.
func printStartingGear(w io.Writer, cat *gear.Catalog, gl gen.GeneratedLeague, seed uint64) error {
	pieces, err := gear.Starting(cat, gear.DefaultConfig(), seed, gl.Teams)
	if err != nil {
		return err
	}
	players := map[domain.PlayerID]domain.Player{}
	for _, p := range gl.Players {
		players[p.ID] = p
	}
	fmt.Fprintf(w, "starting gear: %d pieces\n", len(pieces))
	count := map[string]int{}
	for _, p := range pieces {
		pl := players[p.Holder]
		fmt.Fprintf(w, "  %-26s %-24s %-5s %s\n", p.TeamID, pl.FirstName+" "+pl.LastName, p.Slot, p.Name)
		count[p.TypeID]++
	}
	fmt.Fprintln(w, "starting gear by type:")
	for _, id := range cat.IDs() {
		if count[id] > 0 {
			fmt.Fprintf(w, "  %-26s %d\n", id, count[id])
		}
	}
	return nil
}
