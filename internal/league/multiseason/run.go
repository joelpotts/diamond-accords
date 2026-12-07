package multiseason

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	ms "baseball-sim/internal/calibration/multiseason"
	"baseball-sim/internal/games"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/weekend"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"

	"go.yaml.in/yaml/v3"
)

// Options are one run's settings. The same Env and Options give the same
// report, whatever Workers is.
type Options struct {
	Seed      *uint64 // overrides the league file's seed
	Seasons   int     // N, at least 1
	Offseason bool    // false: the baseline (the closes and the Hopper only)
	// SeasonConfig is YAML merged over config/season.default.yaml for
	// every season, in place of the cycle file's season overrides; empty
	// keeps the cycle file's.
	SeasonConfig []byte
	Workers      int    // games of one game-day played in parallel; 0 = all CPUs
	DBPath       string // "" = a file in a new temp directory, removed afterwards
	// Progress, when set, is called after each season's Reveal.
	Progress func(season int)
	Logger   *slog.Logger // nil: discard
}

// GameError is a game the engine couldn't play: simcli's exit 2.
type GameError struct {
	GameID string
	Seed   uint64
	Err    error
}

func (e GameError) Error() string {
	return fmt.Sprintf("multiseason: game %s (seed %d): %v", e.GameID, e.Seed, e.Err)
}

func (e GameError) Unwrap() error { return e.Err }

// defaultAnchor is season 1's start when the cycle file says "now": a
// Monday, so the run never depends on the wall clock.
var defaultAnchor = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

// Run plays opts.Seasons seasons and returns the report, not yet judged
// (multiseason.Evaluate does that). ElapsedMs and Workers are left for
// the caller.
func Run(ctx context.Context, env Env, opts Options) (*ms.Report, error) {
	if opts.Seasons < 1 {
		return nil, errors.New("multiseason: want at least 1 season")
	}
	if opts.Workers <= 0 {
		opts.Workers = runtime.GOMAXPROCS(0)
	}
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	file := env.LeagueFile
	if opts.Seed != nil {
		file.Seed = *opts.Seed
	}
	cycle := env.Cycle
	if len(opts.SeasonConfig) > 0 {
		var m map[string]any
		if err := yaml.Unmarshal(opts.SeasonConfig, &m); err != nil {
			return nil, fmt.Errorf("multiseason: season config: %w", err)
		}
		b, err := json.Marshal(m)
		if err != nil {
			return nil, fmt.Errorf("multiseason: season config: %w", err)
		}
		cycle.Season = b
	}
	if cycle.Anchor.Now {
		cycle.Anchor = league.Anchor{At: defaultAnchor}
	}
	if err := cycle.Validate(file.Shape()); err != nil {
		return nil, fmt.Errorf("multiseason: %w", err)
	}

	path := opts.DBPath
	if path == "" {
		dir, err := os.MkdirTemp("", "simcli-seasons-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		path = filepath.Join(dir, "seasons.db")
	} else if _, err := os.Stat(path); err == nil {
		return nil, fmt.Errorf("multiseason: %s already exists: the run needs a new database", path)
	}
	st, err := store.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return nil, err
	}
	// A throwaway database: no fsync. It changes no row, only the speed.
	if _, err := st.WriteDB().ExecContext(ctx, "PRAGMA synchronous = OFF"); err != nil {
		return nil, err
	}

	if err := st.UpsertGearTypes(ctx, env.Gear.Types()); err != nil {
		return nil, err
	}
	if _, err := league.Boot(ctx, league.BootDeps{
		Store: st, File: file, FileHash: env.LeagueHash, Gen: env.Gen, Weights: env.Weights,
		Abilities: env.AbilityRows, Logger: log,
		StartingGear: league.StartingGear(env.Gear, env.GearConfig, file.Seed),
	}); err != nil {
		return nil, err
	}

	d := &driver{env: env, opts: opts, st: st, log: log, clock: &clock{now: cycle.Anchor.At}}
	d.setups = league.BuilderSetups{Builder: newBuilder(env, st), Legacy: st}
	d.cycle = league.NewCycle(league.CycleDeps{
		Store: st, Generate: schedule.Games, Config: cycle, Stakes: d.stakes(),
		Steps: d.steps(), Clock: d.clock, Logger: log,
	})
	return d.run(ctx, file)
}

// newBuilder is the server's game builder (cmd/server newBuilder): the
// global events, the roster abilities, gear moments and team abilities,
// with the players' gear.
func newBuilder(env Env, st *store.Store) *games.Builder {
	return &games.Builder{Store: st, Constants: env.Constants, Abilities: env.Abilities, Gear: st,
		Planner: games.Planners{games.GlobalEvents{Flavor: env.Flavor}, games.RosterAbilities{Registry: env.Abilities}, games.GearMoments{}, games.TeamAbilities{}}}
}

// driver is one run.
type driver struct {
	env    Env
	opts   Options
	st     *store.Store
	log    *slog.Logger
	clock  *clock
	cycle  *league.Cycle
	setups league.BuilderSetups
}

// stakes are the Grievance stakes: none in the baseline (no Settlements).
func (d *driver) stakes() []string {
	if !d.opts.Offseason {
		return nil
	}
	return d.env.Stakes
}

// steps are the server's cycle steps (cmd/server). The baseline keeps the
// close and the Hopper: its Audit records an empty audit (no categories,
// awards or candidates), its Reveal runs only the Hopper, and a new
// season drops the team abilities the next-season step granted.
func (d *driver) steps() league.CycleSteps {
	e := d.env
	revealer := &weekend.Revealer{
		Items: e.Items, Abilities: e.Abilities, Weights: e.Weights,
		Gear: e.Gear, GearWeights: e.GearConfig.RarityWeights,
		Steps: weekend.HopperSteps(e.Gen), RosterSeason: league.CurrentRosterSeason, Log: d.log,
	}
	steps := league.CycleSteps{Close: league.CloseDeps{Sky: e.Sky, Log: d.log}.Step()}
	if d.opts.Offseason {
		steps.Audit = (&weekend.Auditor{
			Categories: e.Categories, Items: e.Items, Abilities: e.Abilities, Weights: e.Weights,
			Gear: e.Gear, GearWeights: e.GearConfig.RarityWeights,
			HopperCalls: weekend.ThirdCrown, RosterSeason: league.CurrentRosterSeason, Log: d.log,
		}).Step()
		steps.Reveal = revealer.Step()
		return steps
	}
	steps.Audit = func(ctx context.Context, sc league.StepContext) error {
		return store.SaveAudit(ctx, sc.Q, sc.Season.ID, offseason.Audit{}, sc.At, "baseline", "baseline")
	}
	revealer.HopperOnly = true
	steps.Reveal = revealer.Step()
	steps.NewSeason = []league.StepFunc{dropTeamAbilities}
	return steps
}

// dropTeamAbilities is the baseline's new-season hook: the next-season
// step copied the closed season's team abilities into the new season's
// config; the baseline plays without them.
func dropTeamAbilities(ctx context.Context, sc league.StepContext) error {
	if _, err := sc.Tx.ExecContext(ctx, `DELETE FROM team_ability_grants WHERE season_number = ?`, sc.Season.Number); err != nil {
		return err
	}
	_, err := sc.Tx.ExecContext(ctx, `UPDATE seasons SET config = json_remove(config, '$.teamAbilities') WHERE id = ?`, sc.Season.ID)
	return err
}

// run plays every season and collects the report.
func (d *driver) run(ctx context.Context, file interface{ Shape() (int, int, int) }) (*ms.Report, error) {
	teams, _, _ := file.Shape()
	r := &ms.Report{
		EngineVersion: d.env.EngineVersion, LeagueFile: d.env.LeagueName, LeagueHash: d.env.LeagueHash,
		Seasons: d.opts.Seasons, Offseason: d.opts.Offseason, Teams: teams,
	}
	if d.opts.Seed != nil {
		r.Seed = *d.opts.Seed
	} else {
		r.Seed = d.env.LeagueFile.Seed
	}
	f := newFiring(d.env, d.opts.Offseason)
	if err := d.tick(ctx, league.CycleRunning); err != nil { // season 1
		return nil, err
	}
	for n := 1; n <= d.opts.Seasons; n++ {
		status, err := d.cycle.Status(ctx)
		if err != nil {
			return nil, err
		}
		season, err := d.playSeason(ctx, status.SeasonID, n, f)
		if err != nil {
			return nil, err
		}
		if err := league.SetStatus(ctx, d.st, status.SeasonID, league.StatusCompleted); err != nil {
			return nil, err
		}
		times := status.Times
		for _, step := range []struct {
			at   time.Time
			want league.CycleState
		}{{times.CloseAt, league.CycleClosed}, {times.AuditAt, league.CycleAudited}, {times.RevealAt, league.CycleRevealed}} {
			d.clock.set(step.at)
			if err := d.tick(ctx, step.want); err != nil {
				return nil, err
			}
		}
		if err := d.collect(ctx, status.SeasonID, n, &season, f); err != nil {
			return nil, err
		}
		violations, err := CheckCaps(ctx, d.st.ReadDB(), status.SeasonID, n)
		if err != nil {
			return nil, err
		}
		r.CapViolations = append(r.CapViolations, violations...)
		season.Round()
		r.PerSeason = append(r.PerSeason, season)
		d.log.Info("season done", "season", n)
		if d.opts.Progress != nil {
			d.opts.Progress(n)
		}
		if n < d.opts.Seasons {
			d.clock.set(times.NextSeasonAt)
			if err := d.tick(ctx, league.CycleRunning); err != nil {
				return nil, err
			}
		}
	}
	if err := f.finish(ctx, d.st.ReadDB(), r); err != nil {
		return nil, err
	}
	if r.CapViolations == nil {
		r.CapViolations = []string{}
	}
	return r, nil
}

// tick runs the cycle's due steps and checks it reached want; a failed
// step is returned with its error.
func (d *driver) tick(ctx context.Context, want league.CycleState) error {
	if err := d.cycle.Tick(ctx); err != nil {
		return err
	}
	s, err := d.cycle.Status(ctx)
	if err != nil {
		return err
	}
	if s.Failing != nil {
		return fmt.Errorf("multiseason: %s step of %s failed: %s", s.Failing.Step, s.Failing.SeasonID, s.Failing.LastError)
	}
	if s.State != want {
		return fmt.Errorf("multiseason: the cycle is %q at %s (season %s), want %q (waiting for %s)",
			s.State, d.clock.Now().Format(time.RFC3339), s.SeasonID, want, s.WaitingFor)
	}
	return nil
}

// clock is the cycle's fake clock: it stands still until the driver moves
// it to the next step's time. The cycle's loop (Run) isn't used, so its
// timers never fire.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

func (c *clock) NewTimer(time.Duration) runner.Timer { return stopped{} }

type stopped struct{}

func (stopped) C() <-chan time.Time      { return nil }
func (stopped) Stop() bool               { return false }
func (stopped) Reset(time.Duration) bool { return false }

var _ runner.Clock = (*clock)(nil)

// seasonGames lists a season's scheduled games by game-day, then ID.
func seasonGames(ctx context.Context, st *store.Store, season string) ([][]league.StartableGame, error) {
	rows, err := st.ReadDB().QueryContext(ctx, `
SELECT id, COALESCE(game_day, 0), away_team_id, home_team_id, seed, scheduled_at
FROM games WHERE season_id = ? AND status = 'scheduled'
ORDER BY game_day, id`, season)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var days [][]league.StartableGame
	for rows.Next() {
		var g league.StartableGame
		var seed int64
		var at string
		if err := rows.Scan(&g.ID, &g.GameDay, &g.Away, &g.Home, &seed, &at); err != nil {
			return nil, err
		}
		g.Seed = uint64(seed)
		if g.ScheduledAt, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, fmt.Errorf("multiseason: game %s scheduled_at %q: %w", g.ID, at, err)
		}
		if len(days) == 0 || days[len(days)-1][0].GameDay != g.GameDay {
			days = append(days, nil)
		}
		days[len(days)-1] = append(days[len(days)-1], g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return days, nil
}
