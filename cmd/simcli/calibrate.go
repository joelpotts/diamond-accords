package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"baseball-sim/internal/calibration"
	"baseball-sim/internal/config"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

// exitCodeError ends simcli with a given exit code; its message (if any)
// is printed. calibrate uses it for its own codes (E13.1): 1 for a
// tolerance failure with --fail-on-tolerance, 2 for an engine error.
type exitCodeError struct {
	code int
	err  error
}

func (e exitCodeError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func (e exitCodeError) Unwrap() error { return e.err }

// stringsFlag is a repeatable string flag.
type stringsFlag []string

func (f *stringsFlag) String() string     { return strings.Join(*f, ",") }
func (f *stringsFlag) Set(v string) error { *f = append(*f, v); return nil }

// cmdCalibrate simulates an average league and reports league-wide rates
// against the targets (E13.1). --set and --sweep are for tuning (E13.2);
// --format markdown and --from are for CI (E13.3).
func cmdCalibrate(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("calibrate", stderr)
	games := fs.Int("games", 20000, "number of games (2000 per value with --sweep)")
	seed := fs.Uint64("seed", 1, "base seed; game i plays with rng.Hash64(seed, i)")
	workers := fs.Int("workers", 0, "games played in parallel; 0 = all CPUs (doesn't change the results)")
	teams := fs.Int("teams", 8, "teams in the league")
	leagueSeed := fs.Uint64("league-seed", 1, "seed for generating the league's teams (matters for --league generated)")
	league := fs.String("league", "avg", "avg (all-average players, neutral parks) or generated (a normal random league)")
	targetsPath := fs.String("targets", "config/calibration.yaml", "calibration targets file")
	simConfig := fs.String("sim-config", cfg.SimConfigPath, "simulation constants file")
	jsonPath := fs.String("json", "", "also write the report as JSON to this file")
	extremes := fs.Bool("extremes", true, "also measure Contact-90 and Contact-30 batters, and Power-90 and Power-30 ones")
	failOnTolerance := fs.Bool("fail-on-tolerance", false, "exit 1 if any metric is outside its fail tolerance")
	format := fs.String("format", "text", "text or markdown")
	from := fs.String("from", "", "render this JSON report (with --format markdown) instead of running games")
	var sets stringsFlag
	fs.Var(&sets, "set", "override a sim.yaml key, e.g. --set pitch.zoneRate.base=0.48 (repeatable)")
	sweep := fs.String("sweep", "", "key=from:to:step: a short run per value, one row each")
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
		var doc calibration.JSON
		if err := json.Unmarshal(b, &doc); err != nil {
			return fmt.Errorf("%s: %w", *from, err)
		}
		fmt.Fprint(stdout, calibration.Markdown(doc))
		return nil
	}
	if *workers == 0 {
		*workers = runtime.GOMAXPROCS(0)
	}
	if *games < 1 || *workers < 1 || *teams < 2 {
		return usageError{"want --games >= 1, --workers >= 0 and --teams >= 2"}
	}
	mode := map[string]string{"avg": "average", "generated": "normal"}[*league]
	if mode == "" {
		return usageError{fmt.Sprintf("--league %q: want avg or generated", *league)}
	}
	var overrides []simcfg.Override
	for _, s := range sets {
		o, err := simcfg.ParseOverride(s)
		if err != nil {
			return usageError{err.Error()}
		}
		overrides = append(overrides, o)
	}
	targets, err := calibration.LoadTargets(*targetsPath)
	if err != nil {
		return err
	}
	run := calibrationRun{ctx: ctx, contentDir: cfg.ContentDir, simConfig: *simConfig, mode: mode, seed: *seed, leagueSeed: *leagueSeed, teams: *teams, workers: *workers}

	if *sweep != "" {
		gamesSet := false
		fs.Visit(func(f *flag.Flag) { gamesSet = gamesSet || f.Name == "games" })
		if !gamesSet {
			*games = 2000
		}
		return run.sweep(stdout, *sweep, overrides, *games, targets)
	}

	start := time.Now()
	res, err := run.run(overrides, *games, *extremes)
	if err != nil {
		return err
	}
	elapsed := time.Since(start)
	report := calibration.Compare(res.metrics, targets)
	_, hash, _ := strings.Cut(res.version, "+")
	ms, xs := report.JSONRows()
	doc := calibration.JSON{
		EngineVersion: res.version, SimConfigHash: hash, League: *league, Games: *games, ExtremesGames: res.extremeGames,
		Seed: *seed, Overrides: sets, ElapsedMs: elapsed.Milliseconds(), Metrics: ms, Extremes: xs, Counts: res.counts, Pass: report.Pass,
	}
	if *format == "markdown" {
		fmt.Fprint(stdout, calibration.Markdown(doc))
	} else {
		played := float64(*games + res.extremeGames)
		fmt.Fprintf(stdout, "calibrate: engine %s, sim config %s, league %s, %d games (+%d extremes), seed %d, workers %d, %.1fs, %.0f games/min\n",
			res.version, hash, *league, *games, res.extremeGames, *seed, *workers, elapsed.Seconds(), played/elapsed.Minutes())
		if len(sets) > 0 {
			fmt.Fprintf(stdout, "overrides: %s\n", strings.Join(sets, ", "))
		}
		fmt.Fprint(stdout, report.Table())
	}
	if *jsonPath != "" {
		b, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*jsonPath, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	if !report.Pass && *failOnTolerance {
		return exitCodeError{code: 1}
	}
	return nil
}

// calibrationRun is what every run of a calibrate command shares.
type calibrationRun struct {
	ctx        context.Context
	contentDir string
	simConfig  string
	mode       string // average or normal
	seed       uint64
	leagueSeed uint64
	teams      int
	workers    int
}

// calibrationResult is one run's numbers.
type calibrationResult struct {
	version      string
	counts       calibration.Counts
	metrics      calibration.Metrics
	extremeGames int
}

// run plays games (and the extremes) with the constants file plus
// overrides.
func (r calibrationRun) run(overrides []simcfg.Override, games int, extremes bool) (calibrationResult, error) {
	e, err := loadEnvWith(r.contentDir, r.simConfig, overrides)
	if err != nil {
		return calibrationResult{}, err
	}
	e.flavor = nil // the engine's own baseline: no flavor events (E10.4)
	teams, err := e.league(r.leagueSeed, r.teams, r.mode, false)
	if err != nil {
		return calibrationResult{}, err
	}
	seed := r.seed
	total, err := calibrateBatch(r.ctx, games, r.workers, 1, func(i int, acc []*calibration.Accumulator) error {
		away, home := matchup(teams, i)
		return playCalibrationGame(e, fmt.Sprintf("calibrate-%d-%d", seed, i), rng.Hash64(seed, strconv.Itoa(i)), away, home, acc[0])
	})
	if err != nil {
		return calibrationResult{}, exitCodeError{code: 2, err: err}
	}
	res := calibrationResult{version: e.version, counts: total[0].Counts, metrics: total[0].Metrics()}
	if !extremes {
		return res, nil
	}
	// One Contact-90 batter in each away lineup and one Contact-30 batter
	// in each home lineup, in the first slot that isn't the pitcher (the
	// most plate appearances).
	res.extremeGames = max(2000, games/10)
	hi, hiIDs := withBatter(teams, domain.Contact, 90)
	lo, loIDs := withBatter(teams, domain.Contact, 30)
	x, err := calibrateBatch(r.ctx, res.extremeGames, r.workers, 2, func(i int, acc []*calibration.Accumulator) error {
		a, h := matchupIndex(len(teams), i)
		acc[0].Batter, acc[1].Batter = hiIDs[a], loIDs[h]
		multi := multiObserver{acc[0], acc[1]}
		return playCalibrationGame(e, fmt.Sprintf("calibrate-extremes-%d-%d", seed, i),
			rng.Hash64(seed, "extremes:"+strconv.Itoa(i)), hi[a], lo[h], multi)
	})
	if err != nil {
		return calibrationResult{}, exitCodeError{code: 2, err: err}
	}
	res.metrics[calibration.Contact90BA] = x[0].Metrics()[calibration.BA]
	res.metrics[calibration.Contact30BA] = x[1].Metrics()[calibration.BA]

	// The same with Power 90 and 30 (E2b.1): their mean exit velocities.
	hi, hiIDs = withBatter(teams, domain.Power, 90)
	lo, loIDs = withBatter(teams, domain.Power, 30)
	x, err = calibrateBatch(r.ctx, res.extremeGames, r.workers, 2, func(i int, acc []*calibration.Accumulator) error {
		a, h := matchupIndex(len(teams), i)
		acc[0].Batter, acc[1].Batter = hiIDs[a], loIDs[h]
		multi := multiObserver{acc[0], acc[1]}
		return playCalibrationGame(e, fmt.Sprintf("calibrate-power-%d-%d", seed, i),
			rng.Hash64(seed, "power:"+strconv.Itoa(i)), hi[a], lo[h], multi)
	})
	if err != nil {
		return calibrationResult{}, exitCodeError{code: 2, err: err}
	}
	res.metrics[calibration.PowerEVGap] = x[0].Metrics()[calibration.EVMean] - x[1].Metrics()[calibration.EVMean]
	res.extremeGames *= 2
	return res, nil
}

// sweep runs games per value of one key (key=from:to:step) and prints a
// row of league metrics for each: for finding a base rate by bisection.
func (r calibrationRun) sweep(stdout io.Writer, spec string, overrides []simcfg.Override, games int, targets calibration.Targets) error {
	key, rng, ok := strings.Cut(spec, "=")
	parts := strings.Split(rng, ":")
	if !ok || key == "" || len(parts) != 3 {
		return usageError{fmt.Sprintf("--sweep %q: want key=from:to:step", spec)}
	}
	var lo, hi, step float64
	for i, p := range []*float64{&lo, &hi, &step} {
		v, err := strconv.ParseFloat(parts[i], 64)
		if err != nil {
			return usageError{fmt.Sprintf("--sweep %q: %q isn't a number", spec, parts[i])}
		}
		*p = v
	}
	if !(step > 0) || hi < lo {
		return usageError{fmt.Sprintf("--sweep %q: want from <= to and step > 0", spec)}
	}
	n := int(math.Round((hi-lo)/step)) + 1
	fmt.Fprintf(stdout, "sweep %s, %d games per value, seed %d\n", key, games, r.seed)
	fmt.Fprintf(stdout, "%-10s", "value")
	for _, name := range calibration.MetricNames {
		fmt.Fprintf(stdout, " %s", calibration.Short(name))
	}
	fmt.Fprintf(stdout, " %6s\n", "fails")
	for i := range n {
		v := math.Round((lo+float64(i)*step)*1e9) / 1e9
		val := strconv.FormatFloat(v, 'f', -1, 64)
		res, err := r.run(append(slices.Clone(overrides), simcfg.Override{Key: key, Value: val}), games, false)
		if err != nil {
			return err
		}
		report := calibration.Compare(res.metrics, targets)
		fails := 0
		fmt.Fprintf(stdout, "%-10s", val)
		for _, row := range report.Rows {
			fmt.Fprintf(stdout, " %s", calibration.ShortValue(row))
			if row.Status == calibration.StatusFail {
				fails++
			}
		}
		fmt.Fprintf(stdout, " %6d\n", fails)
	}
	return nil
}

// observer takes a game's events.
type observer interface{ Observe(events.Event) }

// multiObserver feeds several accumulators.
type multiObserver []*calibration.Accumulator

func (m multiObserver) Observe(ev events.Event) {
	for _, a := range m {
		a.Observe(ev)
	}
}

// calibrateBatch plays n games on workers goroutines. Each worker has its
// own k accumulators (for play to fill), and the totals are their sums: integer counts, so the
// result doesn't depend on --workers. On failure it returns the error of
// the lowest-numbered failed game.
func calibrateBatch(ctx context.Context, n, workers, k int, play func(i int, acc []*calibration.Accumulator) error) ([]*calibration.Accumulator, error) {
	accs := make([][]*calibration.Accumulator, workers)
	errs := make([]error, n)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := range workers {
		accs[w] = make([]*calibration.Accumulator, k)
		for j := range k {
			accs[w][j] = &calibration.Accumulator{}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				// Per-game accumulators, merged only when the game finished.
				game := make([]*calibration.Accumulator, k)
				for j := range k {
					game[j] = &calibration.Accumulator{}
				}
				if errs[i] = play(i, game); errs[i] == nil {
					for j := range k {
						accs[w][j].Merge(game[j])
					}
				}
			}
		}()
	}
	for i := range n {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	total := make([]*calibration.Accumulator, k)
	for j := range k {
		total[j] = &calibration.Accumulator{}
		for w := range workers {
			total[j].Merge(accs[w][j])
		}
	}
	return total, nil
}

// playCalibrationGame plays one game into obs. A panic is reported like an
// engine error, with the seed.
func playCalibrationGame(e env, gameID string, seed uint64, away, home engine.TeamSnapshot, obs observer) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = engineError{gameID: gameID, seed: seed, err: fmt.Errorf("panic: %v", r)}
		}
	}()
	setup, err := e.setup(gameID, seed, away, home)
	if err != nil {
		return err
	}
	return playGame(setup, func(ev events.Event) error {
		obs.Observe(ev)
		return nil
	})
}

// matchupIndex cycles through matchups as simcli games does: team i mod n
// away against a different team at home.
func matchupIndex(n, i int) (away, home int) {
	away = i % n
	return away, (away + 1 + (i/n)%(n-1)) % n
}

func matchup(teams []engine.TeamSnapshot, i int) (engine.TeamSnapshot, engine.TeamSnapshot) {
	a, h := matchupIndex(len(teams), i)
	return teams[a], teams[h]
}

// withBatter copies each team with attr set to v for the first batter in
// the order who isn't the pitcher, and returns those batters' IDs.
func withBatter(teams []engine.TeamSnapshot, attr domain.AttrID, v int) ([]engine.TeamSnapshot, []domain.PlayerID) {
	out := make([]engine.TeamSnapshot, len(teams))
	ids := make([]domain.PlayerID, len(teams))
	for t, ts := range teams {
		players := make(map[domain.PlayerID]domain.Player, len(ts.Players))
		for id, p := range ts.Players {
			players[id] = p.Clone()
		}
		for _, slot := range ts.Lineup() {
			if slot.Position != domain.PosP {
				p := players[slot.PlayerID]
				p.Attrs.Set(attr, v)
				players[slot.PlayerID] = p
				ids[t] = slot.PlayerID
				break
			}
		}
		ts.Players = players
		out[t] = ts
	}
	return out, ids
}
