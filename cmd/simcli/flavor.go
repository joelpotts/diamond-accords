package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"baseball-sim/internal/config"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

// flavorGame is one game played twice: with the flavor events and without.
type flavorGame struct {
	fires   map[string]int // flavor_event starts by event ID
	active  map[string]int // events whose rolls a flavor modifier changed (flavor_active:<id>)
	delayMs int            // pauses, at 1x
	with    gameResult
	without gameResult
	err     error
}

// gameResult is what the comparison needs from one game.
type gameResult struct {
	runs    int
	homeWon bool
}

// cmdFlavor is the flavor events' balance smoke test (E10.6): each game
// played with content/flavor and again without, on the same seed, and how
// often each event happens.
func cmdFlavor(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("flavor", stderr)
	n := fs.Int("n", 2000, "number of games")
	seed := fs.Uint64("seed", 1, "base seed; game i plays with rng.Hash64(seed, i)")
	workers := fs.Int("workers", 4, "games played in parallel (doesn't change the results)")
	leagueSeed := fs.Uint64("league-seed", 1, "seed for generating the teams")
	teams := fs.Int("teams", 6, "teams to generate")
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
	if e.flavor.Len() == 0 {
		return fmt.Errorf("no flavor events in %s/flavor", cfg.ContentDir)
	}
	// Without abilities, so the flavor events are the only difference.
	league, err := e.league(*leagueSeed, *teams, "normal", false)
	if err != nil {
		return err
	}
	bare := e
	bare.flavor = nil

	results := make([]flavorGame, *n)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range *workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = playFlavorGame(e, bare, league, *seed, i)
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
	if err := ctx.Err(); err != nil {
		return err
	}

	fires, active := map[string]int{}, map[string]int{}
	var delayMs int
	var with, without struct{ runs, homeWins int }
	for _, r := range results {
		if r.err != nil {
			return r.err
		}
		for id, k := range r.fires {
			fires[id] += k
		}
		for id, k := range r.active {
			active[id] += k
		}
		delayMs += r.delayMs
		with.runs += r.with.runs
		without.runs += r.without.runs
		if r.with.homeWon {
			with.homeWins++
		}
		if r.without.homeWon {
			without.homeWins++
		}
	}
	g := float64(*n)
	fmt.Fprintf(stdout, "flavor: %d games (seed %d, league seed %d, %d teams, engine %s)\n", *n, *seed, *leagueSeed, *teams, e.version)
	fmt.Fprintln(stdout, "each game played with the flavor events and again without; rates are per game")
	fmt.Fprintf(stdout, "%-20s %-9s %-26s %7s %8s\n", "event", "kind", "trigger", "fires", "active")
	total := 0
	for _, id := range e.flavor.IDs() {
		d, _ := e.flavor.Get(id)
		total += fires[id]
		fmt.Fprintf(stdout, "%-20s %-9s %-26s %7.3f %8.2f\n", id, d.Kind, d.Trigger, float64(fires[id])/g, float64(active[id])/g)
	}
	fmt.Fprintf(stdout, "all: %.2f a game, %.1f s of pauses a game at 1x\n", float64(total)/g, float64(delayMs)/1000/g)
	fmt.Fprintf(stdout, "%-16s %10s %10s\n", "", "with", "without")
	fmt.Fprintf(stdout, "%-16s %10.2f %10.2f\n", "runs a game", float64(with.runs)/g, float64(without.runs)/g)
	fmt.Fprintf(stdout, "%-16s %10.3f %10.3f\n", "home win rate", float64(with.homeWins)/g, float64(without.homeWins)/g)
	return nil
}

// playFlavorGame plays game i with the flavor events (e) and without (bare).
func playFlavorGame(e, bare env, league []engine.TeamSnapshot, seed uint64, i int) flavorGame {
	away, home := matchup(league, i)
	r := flavorGame{fires: map[string]int{}, active: map[string]int{}}
	id, s := fmt.Sprintf("flavor-%d-%d", seed, i), rng.Hash64(seed, strconv.Itoa(i))
	r.with, r.err = playCounted(e, id, s, away, home, func(ev events.Event) {
		if c, ok := ev.Payload.(events.Custom); ok && c.Subtype == "flavor_event" {
			if f, err := events.ParseFlavorEvent(c); err == nil && f.Phase == "start" {
				r.fires[f.EventID]++
				r.delayMs += c.DelayMs
			}
		}
		for _, tag := range ev.Tags {
			if fid, ok := strings.CutPrefix(tag, "flavor_active:"); ok {
				r.active[fid]++
			}
		}
	})
	if r.err == nil {
		r.without, r.err = playCounted(bare, id, s, away, home, func(events.Event) {})
	}
	return r
}

func playCounted(e env, gameID string, seed uint64, away, home engine.TeamSnapshot, observe func(events.Event)) (gameResult, error) {
	setup, err := e.setup(gameID, seed, away, home)
	if err != nil {
		return gameResult{}, err
	}
	var res gameResult
	err = playGame(setup, func(ev events.Event) error {
		observe(ev)
		if end, ok := ev.Payload.(events.GameEnd); ok {
			res.runs = end.Away + end.Home
			res.homeWon = end.WinnerTeamID == home.Team.ID
		}
		return nil
	})
	return res, err
}
