package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"sync"
	"time"

	"baseball-sim/internal/config"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

// gameSummary is what the games command keeps from each game.
type gameSummary struct {
	runs    [2]int
	pitches int
	innings int
	events  int
	err     error
}

func cmdGames(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("games", stderr)
	n := fs.Int("n", 100, "number of games")
	seed := fs.Uint64("seed", 1, "base seed; game i plays with rng.Hash64(seed, i)")
	workers := fs.Int("workers", 4, "games played in parallel (doesn't change the results)")
	leagueSeed := fs.Uint64("league-seed", 1, "seed for generating the teams")
	teams := fs.Int("teams", 6, "teams to generate")
	mode := fs.String("mode", "normal", "normal, or average (all-average players, neutral parks)")
	withAbilities := fs.Bool("abilities", true, "give players random abilities, as a seeded league has (E9.3)")
	simConfig := fs.String("sim-config", cfg.SimConfigPath, "simulation constants file")
	eventsFlag := fs.String("events", "default", "global events (wind, flavor events): off, default, or a YAML file like config/events.yaml (E10.5)")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *n < 1 || *workers < 1 || *teams < 2 {
		return usageError{"want --n >= 1, --workers >= 1 and --teams >= 2"}
	}
	e, err := loadEnv(cfg.ContentDir, *simConfig)
	if err != nil {
		return err
	}
	if err := e.withEvents(*eventsFlag); err != nil {
		return err
	}
	league, err := e.league(*leagueSeed, *teams, *mode, *withAbilities)
	if err != nil {
		return err
	}

	start := time.Now()
	results := make([]gameSummary, *n)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range *workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = playSummary(e, league, *seed, i)
			}
		}()
	}
	for i := range *n {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	elapsed := time.Since(start)

	// Aggregate in game order, so the output doesn't depend on --workers.
	var runs, pitches, innings, evs, extra int
	for _, r := range results {
		if r.err != nil {
			return r.err
		}
		runs += r.runs[0] + r.runs[1]
		pitches += r.pitches
		innings += r.innings
		evs += r.events
		if r.innings > 9 {
			extra++
		}
	}
	g := float64(*n)
	fmt.Fprintf(stdout, "games: %d (seed %d, league seed %d, %d teams, engine %s)\n", *n, *seed, *leagueSeed, *teams, e.version)
	fmt.Fprintf(stdout, "runs/team/game: %.2f\n", float64(runs)/(2*g))
	fmt.Fprintf(stdout, "pitches/game: %.1f\n", float64(pitches)/g)
	fmt.Fprintf(stdout, "innings/game: %.2f\n", float64(innings)/g)
	fmt.Fprintf(stdout, "extra-inning games: %.1f%%\n", 100*float64(extra)/g)
	fmt.Fprintf(stdout, "events/game: %.1f\n", float64(evs)/g)
	// Timing lines vary from run to run; they come last and start with "time".
	fmt.Fprintf(stdout, "time: %.2fs wall, %.0f games/s\n", elapsed.Seconds(), g/elapsed.Seconds())
	return nil
}

// playSummary plays game i. Its seed depends only on (seed, i), never on
// which worker runs it.
func playSummary(e env, league []engine.TeamSnapshot, seed uint64, i int) gameSummary {
	t := len(league)
	away := i % t
	home := (away + 1 + (i/t)%(t-1)) % t
	gameSeed := rng.Hash64(seed, strconv.Itoa(i))
	var s gameSummary
	setup, err := e.setup(fmt.Sprintf("sim-%d-%d", seed, i), gameSeed, league[away], league[home])
	if err != nil {
		s.err = err
		return s
	}
	s.err = playGame(setup, func(ev events.Event) error {
		s.events++
		switch p := ev.Payload.(type) {
		case events.Pitch:
			s.pitches++
		case events.GameEnd:
			s.runs = [2]int{p.Away, p.Home}
			s.innings = p.Innings
		}
		return nil
	})
	return s
}
