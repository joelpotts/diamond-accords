// Command recompute-stats rebuilds stat lines, scores and standings from
// the event log, the source of truth (D3, E6.3). Use it after a scoring-rule
// fix, or to repair damaged lines.
//
//	recompute-stats --game <id>       one game
//	recompute-stats --season <id>     every final game of a season
//	recompute-stats --all             every final game
//	    --dry-run                     report what would change; write nothing
//	    --concurrency N               games recomputed at once (default 4)
//
// For each final game it scores the log with stats.FromEvents and, in one
// transaction, replaces the game's batting, pitching, fielding and team
// lines (and its scores and innings if they differ). Then it rebuilds the
// standings of every season it touched. Running it twice changes nothing
// the second time.
//
// It also fills what newer migrations added for games played before them:
// the Audit's counters and team_lines (E18.1) need `recompute-stats --all`
// once on a database from before that migration.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"sync"

	"baseball-sim/internal/config"
	"baseball-sim/internal/store"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "recompute-stats:", err)
		os.Exit(1)
	}
}

type flags struct {
	game, season string
	all, dryRun  bool
	concurrency  int
}

func parseFlags(args []string, stderr io.Writer) (flags, error) {
	var f flags
	fs := flag.NewFlagSet("recompute-stats", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&f.game, "game", "", "recompute one game")
	fs.StringVar(&f.season, "season", "", "recompute every final game of a season")
	fs.BoolVar(&f.all, "all", false, "recompute every final game")
	fs.BoolVar(&f.dryRun, "dry-run", false, "report what would change; write nothing")
	fs.IntVar(&f.concurrency, "concurrency", 4, "games recomputed at once")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	n := 0
	for _, set := range []bool{f.game != "", f.season != "", f.all} {
		if set {
			n++
		}
	}
	if n != 1 {
		return f, errors.New("give exactly one of --game, --season or --all")
	}
	if f.concurrency < 1 {
		return f, errors.New("--concurrency must be at least 1")
	}
	return f, nil
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	f, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}
	cfg, err := config.Load(config.Requirements{DB: true})
	if err != nil {
		return err
	}
	s, err := store.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer s.Close()
	return recompute(ctx, s, f, stdout)
}

// recompute does the work, given an open store.
func recompute(ctx context.Context, s *store.Store, f flags, out io.Writer) error {
	games, err := s.R.ListGamesByStatus(ctx, store.StatusFinal)
	if err != nil {
		return err
	}
	type target struct{ id, season string }
	var targets []target
	for _, g := range games {
		season := ""
		if g.SeasonID != nil {
			season = *g.SeasonID
		}
		if f.all || g.ID == f.game || (f.season != "" && season == f.season) {
			targets = append(targets, target{g.ID, season})
		}
	}
	if f.game != "" && len(targets) == 0 {
		return fmt.Errorf("game %s: not found or not final", f.game)
	}

	// The writer is one connection, so the transactions queue anyway;
	// workers overlap reading and scoring with writing.
	var (
		mu      sync.Mutex
		changed []string
		errs    []error
		wg      sync.WaitGroup
		work    = make(chan target)
	)
	for range f.concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range work {
				c, err := s.ReplaceLines(ctx, t.id, f.dryRun)
				mu.Lock()
				if err != nil {
					errs = append(errs, err)
				} else if c {
					changed = append(changed, t.id)
				}
				mu.Unlock()
			}
		}()
	}
	for _, t := range targets {
		work <- t
	}
	close(work)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}

	slices.Sort(changed)
	verb := "recomputed"
	if f.dryRun {
		verb = "would change"
	}
	fmt.Fprintf(out, "%d final games checked, %d %s\n", len(targets), len(changed), verb)
	for _, id := range changed {
		fmt.Fprintf(out, "  %s\n", id)
	}
	if f.dryRun {
		return nil
	}

	seasons := map[string]bool{}
	for _, t := range targets {
		if t.season != "" {
			seasons[t.season] = true
		}
	}
	for _, season := range slices.Sorted(maps.Keys(seasons)) {
		if err := s.RecomputeStandings(ctx, season); err != nil {
			return fmt.Errorf("standings of %s: %w", season, err)
		}
		if err := s.RecomputeSeasonTotals(ctx, season); err != nil {
			return fmt.Errorf("season totals of %s: %w", season, err)
		}
		fmt.Fprintf(out, "standings and season totals rebuilt: %s\n", season)
	}
	return nil
}
