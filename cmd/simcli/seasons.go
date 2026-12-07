package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"time"

	"baseball-sim/internal/calibration"
	ms "baseball-sim/internal/calibration/multiseason"
	"baseball-sim/internal/config"
	"baseball-sim/internal/league/multiseason"
)

// cmdSeasons plays N back-to-back seasons of the persistent league with
// the full offseason in a temporary database and judges whether the
// league stays sane (E22.2). It never opens DATABASE_PATH: only its own
// new file, removed afterwards unless --keep-db names it. Exit codes as
// calibrate's: 1 for a gate failure with --fail-on-gate, 2 for an engine
// error (naming the game and its seed).
func cmdSeasons(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("seasons", stderr)
	n := fs.Int("n", 20, "seasons to play")
	leaguePath := fs.String("league", cfg.LeagueConfigPath, "the league file")
	seed := fs.Uint64("seed", 0, "league seed (0: the league file's)")
	offseasonFlag := fs.String("offseason", "on", "on (the full offseason) or off (the baseline: the closes and the Hopper only)")
	seasonConfig := fs.String("season-config", "", "YAML merged over config/season.default.yaml for every season (replaces the cycle file's season overrides)")
	cyclePath := fs.String("cycle", cfg.CycleConfigPath, "the weekly cycle file: the week's offsets and season overrides")
	workers := fs.Int("workers", 0, "games of one game-day played in parallel; 0 = all CPUs (doesn't change the results)")
	gatePath := fs.String("gate", "config/multiseason.yaml", "the gate file")
	targetsPath := fs.String("targets", "config/calibration.yaml", "calibration targets, shown as a reference column")
	simConfig := fs.String("sim-config", cfg.SimConfigPath, "simulation constants file")
	jsonPath := fs.String("json", "", "also write the report as JSON to this file")
	format := fs.String("format", "text", "text or markdown")
	from := fs.String("from", "", "render this JSON report (with --format markdown) instead of running seasons")
	failOnGate := fs.Bool("fail-on-gate", false, "exit 1 if the gate fails")
	keepDB := fs.String("keep-db", "", "keep the run's database at this path (it must not exist yet)")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *format != "text" && *format != "markdown" {
		return usageError{fmt.Sprintf("--format %q: want text or markdown", *format)}
	}
	if *from != "" {
		if *format != "markdown" {
			return usageError{"--from needs --format markdown"}
		}
		b, err := os.ReadFile(*from)
		if err != nil {
			return err
		}
		var r ms.Report
		if err := json.Unmarshal(b, &r); err != nil {
			return fmt.Errorf("%s: %w", *from, err)
		}
		fmt.Fprint(stdout, ms.Markdown(r))
		return nil
	}
	if *n < 1 || *workers < 0 {
		return usageError{"want --n >= 1 and --workers >= 0"}
	}
	if *offseasonFlag != "on" && *offseasonFlag != "off" {
		return usageError{fmt.Sprintf("--offseason %q: want on or off", *offseasonFlag)}
	}
	if *workers == 0 {
		*workers = runtime.GOMAXPROCS(0)
	}
	gate, err := ms.LoadGate(*gatePath)
	if err != nil {
		return err
	}
	targets, err := calibration.LoadTargets(*targetsPath)
	if err != nil {
		return err
	}
	env, err := multiseason.LoadEnv(multiseason.Paths{
		ContentDir: cfg.ContentDir, SimConfig: *simConfig, Ratings: cfg.RatingsConfigPath, League: *leaguePath, Cycle: *cyclePath,
	})
	if err != nil {
		return err
	}
	opts := multiseason.Options{Seasons: *n, Offseason: *offseasonFlag == "on", Workers: *workers, DBPath: *keepDB}
	if *seed != 0 {
		opts.Seed = seed
	}
	if *seasonConfig != "" {
		if opts.SeasonConfig, err = os.ReadFile(*seasonConfig); err != nil {
			return err
		}
	}
	opts.Progress = func(season int) { fmt.Fprintf(stderr, "season %d/%d done\n", season, *n) }

	// The run allocates a lot (the pure-Go SQLite) and keeps little: fewer
	// collections make it about 10% faster and change no result.
	defer debug.SetGCPercent(debug.SetGCPercent(400))
	start := time.Now()
	r, err := multiseason.Run(ctx, env, opts)
	if err != nil {
		var ge multiseason.GameError
		if errors.As(err, &ge) {
			return exitCodeError{code: 2, err: err}
		}
		return err
	}
	r.ElapsedMs, r.Workers = time.Since(start).Milliseconds(), *workers
	for _, t := range targets.Metrics {
		for _, m := range ms.OffenseMetrics {
			if t.Name == m {
				r.References = append(r.References, ms.Reference{Metric: m, Lo: t.Lo, Hi: t.Hi})
			}
		}
	}
	ms.Evaluate(r, gate)

	if *format == "markdown" {
		fmt.Fprint(stdout, ms.Markdown(*r))
	} else {
		fmt.Fprint(stdout, r.Text())
	}
	if *jsonPath != "" {
		b, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*jsonPath, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	if !r.Pass && *failOnGate {
		return exitCodeError{code: 1}
	}
	return nil
}
