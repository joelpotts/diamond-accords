package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	balance "baseball-sim/internal/calibration/abilities"
	"baseball-sim/internal/config"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/stats"
	"baseball-sim/internal/teamabilities"
)

// teamABReport is simcli team-abilities' result: the holder team's lines
// with the grant minus without it, ± a 95% CI from paired games.
type teamABReport struct {
	Ability       string  `json:"ability"`
	EngineVersion string  `json:"engineVersion"`
	Games         int     `json:"games"`
	Seed          uint64  `json:"seed"`
	Teams         int     `json:"teams"`
	Metrics       []teamM `json:"metrics"`
	// Flags: unexpected_sign when the win% delta is negative beyond two
	// standard errors (E21.5): a boon that loses games.
	Flags []string `json:"flags"`
}

// teamM is one metric: its mean without the grant, with it, and the
// paired difference.
type teamM struct {
	Name    string           `json:"name"`
	Without float64          `json:"without"`
	With    float64          `json:"with"`
	Delta   balance.Estimate `json:"delta"`
}

// teamGame is the holder team's line in one game.
type teamGame struct {
	runs, win, avg, slg, ra9 float64
}

// cmdTeamAbilities is the team A/B experiment (E21.4): game i of the
// average league is played twice with the same seed and teams, with and
// without a team ability granted to one of them against the other.
func cmdTeamAbilities(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("team-abilities", stderr)
	id := fs.String("ability", "", "the team ability (e.g. grudge)")
	games := fs.Int("games", 4000, "games, each played with and without the grant")
	seed := fs.Uint64("seed", 1, "base seed; game i plays with rng.Hash64(seed, i) with and without the grant")
	workers := fs.Int("workers", 0, "games played in parallel; 0 = all CPUs (doesn't change the results)")
	teams := fs.Int("teams", 8, "teams in the average league")
	simConfig := fs.String("sim-config", cfg.SimConfigPath, "simulation constants file")
	jsonPath := fs.String("json", "", "also write the report as JSON to this file")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *workers == 0 {
		*workers = runtime.GOMAXPROCS(0)
	}
	if *games < 2 || *workers < 1 || *teams < 2 {
		return usageError{"want --games >= 2, --workers >= 0 and --teams >= 2"}
	}
	if _, ok := teamabilities.Lookup(*id); !ok {
		return usageError{fmt.Sprintf("--ability %q: want one of %s", *id, strings.Join(teamabilities.IDs(), ", "))}
	}
	e, err := loadEnv(cfg.ContentDir, *simConfig)
	if err != nil {
		return err
	}
	e.flavor = nil // the engine's own baseline, as calibrate and abilities-report play it
	league, err := e.league(1, *teams, "average", false)
	if err != nil {
		return err
	}
	with, without := make([]teamGame, *games), make([]teamGame, *games)
	jobs := make(chan int)
	errs := make([]error, *workers)
	var wg sync.WaitGroup
	for w := range *workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if errs[w] != nil || ctx.Err() != nil {
					continue
				}
				if without[i], errs[w] = e.teamGame(league, *id, *seed, i, false); errs[w] != nil {
					continue
				}
				with[i], errs[w] = e.teamGame(league, *id, *seed, i, true)
			}
		}()
	}
	for i := range *games {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return exitCodeError{code: 2, err: err}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	r := teamABReport{Ability: *id, EngineVersion: e.version, Games: *games, Seed: *seed, Teams: *teams}
	for _, m := range []struct {
		name string
		get  func(teamGame) float64
	}{
		{"runs/game", func(g teamGame) float64 { return g.runs }},
		{"win%", func(g teamGame) float64 { return 100 * g.win }},
		{"batters AVG", func(g teamGame) float64 { return g.avg }},
		{"batters SLG", func(g teamGame) float64 { return g.slg }},
		{"pitcher RA/9", func(g teamGame) float64 { return g.ra9 }},
	} {
		x, y := make([]float64, *games), make([]float64, *games)
		for i := range *games {
			x[i], y[i] = m.get(with[i]), m.get(without[i])
		}
		r.Metrics = append(r.Metrics, teamM{Name: m.name, Without: mean(y), With: mean(x), Delta: balance.PairedMean(x, y, 1.96)})
	}
	r.Flags = teamFlags(r.Metrics)
	fmt.Fprint(stdout, r.text())
	if *jsonPath != "" {
		b, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(*jsonPath, append(b, '\n'), 0o644)
	}
	return nil
}

// teamGame plays game i, with or without the grant, and returns the
// holder team's line. The holder is home in odd games and away in even
// ones, so a home-field edge can't pass for an effect; the opponent is
// the grant's "against".
func (e env) teamGame(league []engine.TeamSnapshot, id string, seed uint64, i int, with bool) (teamGame, error) {
	away, home := matchup(league, i)
	side := i % 2 // 1: the holder is home
	holder, opp := away.Team.ID, home.Team.ID
	if side == 1 {
		holder, opp = opp, holder
	}
	setup, err := e.setup(fmt.Sprintf("teamab-%d-%d", seed, i), rng.Hash64(seed, strconv.Itoa(i)), away, home)
	if err != nil {
		return teamGame{}, err
	}
	if with {
		hs, err := teamabilities.BuildHooks([]teamabilities.Grant{{AbilityID: id, TeamID: holder,
			Params: map[string]any{"against": string(opp)}, Source: "experiment"}}, away.Team.ID, home.Team.ID)
		if err != nil {
			return teamGame{}, err
		}
		setup.Hooks = append(setup.Hooks, hs...)
	}
	var evs []events.Event
	if err := playGame(setup, func(ev events.Event) error { evs = append(evs, ev); return nil }); err != nil {
		return teamGame{}, err
	}
	box, err := stats.FromEvents(evs)
	if err != nil {
		return teamGame{}, err
	}
	return holderLine(box, side), nil
}

// holderLine is side's line in a box score.
func holderLine(box stats.BoxScore, side int) teamGame {
	g := teamGame{runs: float64(box.Totals[side].R)}
	if box.Totals[side].R > box.Totals[1-side].R {
		g.win = 1
	}
	var ab, h, tb int
	for _, l := range box.Batting[side] {
		ab += l.AB
		h += l.H
		tb += l.H + l.D2B + 2*l.D3B + 3*l.HR
	}
	if ab > 0 {
		g.avg, g.slg = float64(h)/float64(ab), float64(tb)/float64(ab)
	}
	if p := box.Pitching[side]; p.Outs > 0 {
		g.ra9 = float64(p.R) * 27 / float64(p.Outs)
	}
	return g
}

// teamFlags flags a report: unexpected_sign when the win% delta is below
// zero by more than two standard errors.
func teamFlags(ms []teamM) []string {
	flags := []string{}
	for _, m := range ms {
		if m.Name == "win%" && m.Delta.Delta < -2*m.Delta.SE {
			flags = append(flags, "unexpected_sign")
		}
	}
	return flags
}

func mean(xs []float64) float64 {
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func (r teamABReport) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "team-abilities: A/B, %s, %d games (each with and without it, same seeds), seed %d, %d-team average league, engine %s\n",
		r.Ability, r.Games, r.Seed, r.Teams, r.EngineVersion)
	fmt.Fprintln(&b, "the holder team's lines; delta is with minus without ± a 95% CI (paired per game; AVG and SLG are per-game means)")
	fmt.Fprintf(&b, "%-14s %10s %10s  %s\n", "metric", "without", "with", "delta")
	for _, m := range r.Metrics {
		f := "%.2f"
		if strings.HasPrefix(m.Name, "batters") {
			f = "%.3f"
		}
		fmt.Fprintf(&b, "%-14s %10s %10s  %s ± %s\n", m.Name, fmt.Sprintf(f, m.Without), fmt.Sprintf(f, m.With),
			fmt.Sprintf("%+"+f[1:], m.Delta.Delta), fmt.Sprintf(f, m.Delta.CIHigh-m.Delta.Delta))
	}
	if len(r.Flags) > 0 {
		fmt.Fprintf(&b, "flags: %s\n", strings.Join(r.Flags, ", "))
	}
	return b.String()
}
