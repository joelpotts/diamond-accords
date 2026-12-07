// Command season creates a season over the league in the database and
// starts it, for a server to play (`make season`). The league must be
// seeded first (cmd/seed); the season's rosters are copied from it.
//
//	season --teams 6 --leagues 2 --divisions 1 --games 20 --slot 5m --pace 0.25
//
// The season starts at the current slot (so its first game-day is due at
// once), or with --catch-up at the start of the week, so it is already
// under way and lasts exactly as long as its game-days need: one every --slot,
// skipping --rest-days. The server's scheduler (E11.4) then starts every
// game-day on time.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"baseball-sim/internal/config"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/store"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, time.Now); err != nil {
		fmt.Fprintln(os.Stderr, "season:", err)
		os.Exit(1)
	}
}

// flags holds the parsed command line.
type flags struct {
	name                      string
	seed                      uint64
	teams, leagues, divisions int
	games                     int
	slot                      time.Duration
	pace                      float64
	restDays                  string
	start                     string
	noStart                   bool
	catchUp                   bool
}

func parseFlags(args []string, stderr io.Writer) (flags, error) {
	var f flags
	fs := flag.NewFlagSet("season", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&f.name, "name", "Demo Season", "season name")
	fs.Uint64Var(&f.seed, "seed", 1, "season seed: the schedule and every game's seed derive from it")
	fs.IntVar(&f.teams, "teams", 6, "teams in the league (the seeded league must have exactly this shape)")
	fs.IntVar(&f.leagues, "leagues", 2, "leagues")
	fs.IntVar(&f.divisions, "divisions", 1, "divisions per league")
	fs.IntVar(&f.games, "games", 20, "games per team")
	fs.DurationVar(&f.slot, "slot", 5*time.Minute, "how often a game-day starts (every team plays once per game-day)")
	fs.Float64Var(&f.pace, "pace", 0.25, "game speed: 1 is live (a game takes about 15 minutes), 0.25 about 4, 0 runs games in fast mode (not shown live)")
	fs.StringVar(&f.restDays, "rest-days", "", `UTC weekdays with no games, comma-separated (e.g. "saturday,sunday"); empty: games every day`)
	fs.StringVar(&f.start, "start", "now", `when the first game-day starts: "now" (the current slot) or an RFC 3339 time on a slot boundary`)
	fs.BoolVar(&f.catchUp, "catch-up", false, `start the season at the beginning of this week (Monday 00:00 UTC, or the first playing slot after it), so it is where it would be by now: the game-days already due are played at once, in fast mode, and the current one is shown live, partway through`)
	fs.BoolVar(&f.noStart, "no-start", false, "create the season but leave it scheduled (start it from /admin)")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	if fs.NArg() > 0 {
		return f, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	if f.slot <= 0 {
		return f, fmt.Errorf("--slot %v: want more than 0", f.slot)
	}
	if f.catchUp && f.start != "now" {
		return f, errors.New("--catch-up chooses the start itself: leave --start out")
	}
	return f, nil
}

// seasonConfig is the default season with the flags applied: the size,
// the slot, the pace and the rest days, starting at start and lasting
// exactly as long as its game-days need.
func seasonConfig(f flags, now time.Time) (league.SeasonConfig, error) {
	cfg := league.Default()
	cfg.Name, cfg.Seed = f.name, league.Seed(f.seed)
	cfg.Teams, cfg.Leagues, cfg.DivisionsPerLeague, cfg.GamesPerTeam = f.teams, f.leagues, f.divisions, f.games
	cfg.SlotLength, cfg.PaceMultiplier = league.Duration(f.slot), f.pace
	cfg.MaxConcurrentGames = max(cfg.Teams/2, 1)
	cfg.RestDays = nil
	for _, d := range strings.Split(f.restDays, ",") {
		if d = strings.TrimSpace(d); d == "" {
			continue
		}
		var w league.Weekday
		if err := w.UnmarshalJSON([]byte(`"` + d + `"`)); err != nil {
			return cfg, fmt.Errorf("--rest-days: %w", err)
		}
		cfg.RestDays = append(cfg.RestDays, w)
	}
	if len(cfg.RestDays) >= 7 {
		return cfg, errors.New("--rest-days: leave at least one day to play on")
	}
	switch {
	case f.catchUp:
		cfg.StartsAt = weekStart(cfg, now)
	case f.start == "now":
		cfg.StartsAt = currentSlot(cfg, now)
	default:
		t, err := time.Parse(time.RFC3339, f.start)
		if err != nil {
			return cfg, fmt.Errorf("--start %q: want now or an RFC 3339 time", f.start)
		}
		cfg.StartsAt = t.UTC()
	}
	cfg.SeasonDuration = league.Duration(lengthFor(cfg))
	return cfg, cfg.Validate()
}

// weekStart is where a season started on Monday would be: Monday 00:00 UTC
// of the week now falls in, or the first playing slot after it when Monday
// is a rest day.
func weekStart(cfg league.SeasonConfig, now time.Time) time.Time {
	day := now.UTC().Truncate(24 * time.Hour)
	back := (int(day.Weekday()) + 6) % 7 // days since Monday
	t := day.AddDate(0, 0, -back)
	slot := cfg.SlotLength.D()
	for range 8 * 24 * int(time.Hour/slot+1) {
		if !cfg.IsRestDay(t) {
			break
		}
		t = t.Add(slot)
	}
	return t
}

// currentSlot is the start of the slot now falls in (slots are multiples
// of the slot length after midnight UTC), or of the next playing slot when
// now is on a rest day.
func currentSlot(cfg league.SeasonConfig, now time.Time) time.Time {
	slot := cfg.SlotLength.D()
	day := now.UTC().Truncate(24 * time.Hour)
	t := day.Add(now.UTC().Sub(day) / slot * slot)
	for range 8 * 24 * int(time.Hour/slot+1) {
		if !cfg.IsRestDay(t) {
			break
		}
		t = t.Add(slot)
	}
	return t
}

// lengthFor is how long the season must be to fit its game-days: from its
// start to the end of its last playing slot.
func lengthFor(cfg league.SeasonConfig) time.Duration {
	slot := cfg.SlotLength.D()
	left := cfg.GameDays()
	t := cfg.StartsAt
	for left > 0 && t.Sub(cfg.StartsAt) < 400*24*time.Hour {
		if !cfg.IsRestDay(t) {
			left--
		}
		t = t.Add(slot)
	}
	return max(t.Sub(cfg.StartsAt), slot)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, now func() time.Time) error {
	f, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}
	cfg, err := seasonConfig(f, now())
	if err != nil {
		return err
	}
	pc, err := config.Load(config.Requirements{DB: true})
	if err != nil {
		return err
	}
	logger := logging.New(stderr, pc.Level(), pc.LogFormat)
	st, err := store.Open(ctx, pc.DatabasePath)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	if meta, err := st.LeagueMeta(ctx); err != nil {
		return err
	} else if meta.Source == store.SourceFile {
		return errors.New("this league runs on the weekly cycle (config/league.yaml); seasons are created by the server")
	}
	stakes, err := league.LoadStakesDir(pc.ContentDir) // Grievances (E21.1)
	if err != nil {
		return err
	}
	id, err := league.CreateSeason(ctx, st, cfg, league.CreateOptions{Scheduler: league.ScheduleWith(schedule.Games, logger), Stakes: stakes})
	if errors.Is(err, league.ErrInvalidConfig) {
		// The config validated above, so the stored league has another shape.
		return fmt.Errorf("%w (seed the league with --teams %d --leagues %d --divisions %d)", err, f.teams, f.leagues, f.divisions)
	}
	if err != nil {
		return err
	}
	status := league.StatusScheduled
	if !f.noStart {
		if err := league.SetStatus(ctx, st, id, league.StatusRunning); err != nil {
			return err
		}
		status = league.StatusRunning
	}

	last, _ := cfg.SlotTime(cfg.GameDays())
	fmt.Fprintf(stdout, "season %s (%s): %d teams, %d games each, %d games over %d game-days\n",
		id, status, cfg.Teams, cfg.GamesPerTeam, cfg.TotalGames(), cfg.GameDays())
	fmt.Fprintf(stdout, "a game-day every %v at pace %v; first %s, last %s (local times)\n",
		cfg.SlotLength.D(), cfg.PaceMultiplier, cfg.StartsAt.Local().Format("Mon 15:04"), last.Local().Format("Mon Jan 2 15:04"))
	for _, w := range cfg.Warnings() {
		fmt.Fprintln(stdout, "warning:", w)
	}
	return nil
}
