package schedule

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/league"
)

// Generate builds the schedule for cfg and the league s with the default
// options. See GenerateWith.
func Generate(cfg league.SeasonConfig, s league.Structure) (Schedule, Report, error) {
	return GenerateWith(cfg, s, Options{})
}

// Games is Generate shaped as a league.GenerateFunc, for CreateSeason:
// league.ScheduleWith(schedule.Games, log).
func Games(cfg league.SeasonConfig, s league.Structure) ([]league.ScheduledGame, string, error) {
	sch, rep, err := Generate(cfg, s)
	if err != nil {
		return nil, "", err
	}
	return sch.Games, rep.String(), nil
}

var _ league.GenerateFunc = Games

// GenerateWith builds the schedule. Each attempt draws from streams seeded by
// hash(seasonSeed, "schedule", attempt): the first attempt that passes
// Validate wins, so the result still depends only on the inputs. It fails
// loudly after MaxAttempts.
func GenerateWith(cfg league.SeasonConfig, s league.Structure, opt Options) (Schedule, Report, error) {
	opt = opt.withDefaults()
	if err := cfg.Validate(); err != nil {
		return Schedule{}, Report{}, fmt.Errorf("schedule: invalid config: %w", err)
	}
	if err := s.Check(cfg); err != nil {
		return Schedule{}, Report{}, fmt.Errorf("schedule: %w", err)
	}
	odd := cfg.Teams%2 == 1
	days := cfg.GameDays()
	if odd && days*(cfg.Teams-1) != cfg.Teams*cfg.GamesPerTeam {
		return Schedule{}, Report{}, fmt.Errorf("schedule: with %d teams exactly one team sits out each game-day only if gamesPerTeam (%d) is a multiple of %d", cfg.Teams, cfg.GamesPerTeam, cfg.Teams-1)
	}
	layout := layoutOf(s, odd)
	plan, err := lengthPlan(cfg, odd)
	if err != nil {
		return Schedule{}, Report{}, err
	}
	// The first attempt with no hard violation and no streak over the limits
	// wins. If every attempt has some streak over, the one with the least
	// excess is returned (the report says so): the streak limits are soft.
	var (
		best     Schedule
		bestRep  Report
		bestOver = -1
		last     error
	)
	for attempt := range opt.MaxAttempts {
		seed := rng.Hash64(uint64(cfg.Seed), "schedule", strconv.Itoa(attempt))
		sch, rep, err := build(cfg, s, layout, plan, opt, rng.New(seed))
		if err == nil {
			if v := Validate(sch, cfg, s); len(v) > 0 {
				err = fmt.Errorf("attempt broke a hard constraint: %s", v[0])
			}
		}
		if err != nil {
			last = err
			continue
		}
		rep.Attempts = attempt + 1
		over := max(rep.LongestRoadTrip-opt.MaxRoadTrip, 0) + max(rep.LongestHomeStand-opt.MaxHomeStand, 0) + rep.BackToBackSeries
		if over == 0 {
			return sch, rep, nil
		}
		if bestOver < 0 || over < bestOver {
			best, bestRep, bestOver = sch, rep, over
		}
	}
	if bestOver >= 0 {
		return best, bestRep, nil
	}
	return Schedule{}, Report{}, fmt.Errorf("schedule: no schedule found in %d attempts: %w", opt.MaxAttempts, last)
}

// lengthPlan says how many blocks of each length the season has. With an odd
// number of teams every block has one team sitting out, and every team must
// sit out the same number of blocks of each length. So each length is used a
// multiple of n times: the plan is made for one team's share of the
// game-days, then multiplied by n.
func lengthPlan(cfg league.SeasonConfig, odd bool) (map[int]int, error) {
	lo, hi := cfg.SeriesLength[0], cfg.SeriesLength[1]
	if !odd {
		return planLengths(cfg.GameDays(), lo, hi, preferredSeries)
	}
	if cfg.GameDays()%cfg.Teams != 0 {
		return nil, fmt.Errorf("schedule: %d game-days cannot be shared evenly by %d teams", cfg.GameDays(), cfg.Teams)
	}
	per := cfg.GameDays() / cfg.Teams // each team's share of the game-days
	// Short off stretches if the game-days can be split that way.
	counts, err := planLengths(per, lo, min(hi, maxOffRun), preferredSeries)
	if err != nil {
		if counts, err = planLengths(per, lo, hi, preferredSeries); err != nil {
			return nil, err
		}
	}
	for l := range counts {
		counts[l] *= cfg.Teams
	}
	return counts, nil
}

// build makes one attempt at a schedule.
func build(cfg league.SeasonConfig, s league.Structure, layout []slot, plan map[int]int, opt Options, src *rng.RNG) (Schedule, Report, error) {
	ow := [3]float64{cfg.OpponentWeights.Division, cfg.OpponentWeights.League, cfg.OpponentWeights.Interleague}
	w := weights(layout, ow)
	var blocks []block
	for _, l := range slices.Sorted(maps.Keys(plan)) { // sorted: map order is random
		a, err := allocate(ideal(w, plan[l]), plan[l], src.Stream("allocate"))
		if err != nil {
			return Schedule{}, Report{}, err
		}
		matchings, err := decompose(a, plan[l], src.Stream("decompose"))
		if err != nil {
			return Schedule{}, Report{}, err
		}
		for _, m := range matchings {
			blocks = append(blocks, block{length: l, partner: m})
		}
	}
	blocks, ok := order(blocks, src.Stream("order"))
	if !ok {
		return Schedule{}, Report{}, errors.New("schedule: could not order the blocks without repeats")
	}
	ss := seriesOf(layout, blocks)
	if err := homeAway(len(layout), ss, opt, src.Stream("homeaway")); err != nil {
		return Schedule{}, Report{}, err
	}
	sch := Schedule{Games: gamesOf(layout, ss), GameDays: cfg.GameDays()}
	return sch, measure(sch, s), nil
}
