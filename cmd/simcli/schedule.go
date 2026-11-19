package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"baseball-sim/internal/config"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
)

// cmdSchedule generates a season's schedule in memory (E11.2): no database,
// teams named T01, T02, ... laid out as the config says.
func cmdSchedule(_ context.Context, _ config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("schedule", stderr)
	configPath := fs.String("config", "", "season config YAML, giving what it changes from config/season.default.yaml")
	seed := fs.Uint64("seed", 0, "season seed (default: the config's)")
	list := fs.Bool("games", false, "also list every game")
	if err := parse(fs, args); err != nil {
		return err
	}
	seedGiven := false
	fs.Visit(func(f *flag.Flag) { seedGiven = seedGiven || f.Name == "seed" })

	sc := league.Default()
	if *configPath != "" {
		raw, err := os.ReadFile(*configPath)
		if err != nil {
			return err
		}
		if sc, err = sc.Merge(raw); err != nil {
			return usageError{err.Error()}
		}
	}
	if seedGiven {
		sc.Seed = league.Seed(*seed)
	}
	if err := sc.Validate(); err != nil {
		return usageError{err.Error()}
	}

	width := len(strconv.Itoa(sc.Teams))
	ids := make([]string, sc.Teams)
	for i := range ids {
		ids[i] = fmt.Sprintf("T%0*d", width, i+1)
	}
	layout, err := league.Assign(ids, sc)
	if err != nil {
		return err
	}
	sch, rep, err := schedule.Generate(sc, layout)
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "%s: %d teams, %d games each, %d games over %d game-days, seed %d\n", sc.Name, sc.Teams, sc.GamesPerTeam, len(sch.Games), sch.GameDays, sc.Seed)
	fmt.Fprintf(stdout, "schedule hash %s\n%s\n\n", sch.Hash(), rep)
	fmt.Fprintf(stdout, "%-*s  games  home  away  road trip  home stand  off\n", width+1, "team")
	for _, ts := range rep.Teams {
		fmt.Fprintf(stdout, "%-*s  %5d  %4d  %4d  %9d  %10d  %3d\n", width+1, ts.Team, ts.Games, ts.Home, ts.Games-ts.Home, ts.LongestRoadTrip, ts.LongestHomeStand, ts.LongestOffRun)
	}
	if *list {
		fmt.Fprintln(stdout)
		for _, g := range sch.Games {
			fmt.Fprintf(stdout, "day %3d  %s @ %s  series %d game %d\n", g.GameDay, g.Away, g.Home, g.SeriesID, g.GameInSeries)
		}
	}
	return nil
}
