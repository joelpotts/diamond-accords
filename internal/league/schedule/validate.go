package schedule

import (
	"fmt"
	"maps"
	"slices"

	"baseball-sim/internal/league"
)

// Violation kinds: the hard constraints Validate checks.
const (
	KindUnknownTeam  = "unknown-team"  // a team that is not in the league
	KindSelfPlay     = "self-play"     // a team playing itself
	KindGameDay      = "game-day"      // a game-day outside 1..GameDays
	KindDoubleBooked = "double-booked" // a team in two games of one game-day
	KindGamesPerDay  = "games-per-day" // the wrong number of games in a game-day
	KindGamesPerTeam = "games-per-team"
	KindHomeBalance  = "home-balance" // home games not within one of half
	KindSeries       = "series"       // a series that is not one pair, one host, consecutive days
	KindSeriesLength = "series-length"
	KindTotal        = "total" // the wrong number of games overall
)

// Violation is one broken hard constraint.
type Violation struct {
	Kind   string
	Team   TeamID // when it is about one team
	Day    int    // when it is about one game-day
	Detail string
}

// A misspelled String would still compile and print the raw struct.
var _ fmt.Stringer = Violation{}

func (v Violation) String() string {
	s := v.Kind
	if v.Team != "" {
		s += " " + v.Team
	}
	if v.Day != 0 {
		s += fmt.Sprintf(" day %d", v.Day)
	}
	return s + ": " + v.Detail
}

// teamDay is one team on one game-day.
type teamDay struct {
	team TeamID
	day  int
}

// Validate checks the hard constraints of a schedule against the config and
// the league, and returns every violation (none: it is valid). It looks only
// at the games, so it also checks schedules from elsewhere.
func Validate(sch Schedule, cfg league.SeasonConfig, s league.Structure) []Violation {
	var out []Violation
	add := func(kind string, team TeamID, day int, format string, args ...any) {
		out = append(out, Violation{kind, team, day, fmt.Sprintf(format, args...)})
	}
	teams := map[TeamID]bool{}
	for _, t := range s.Teams() {
		teams[t] = true
	}
	if sch.GameDays != cfg.GameDays() {
		add(KindGameDay, "", 0, "%d game-days, want %d", sch.GameDays, cfg.GameDays())
	}
	if len(sch.Games) != cfg.TotalGames() {
		add(KindTotal, "", 0, "%d games, want %d", len(sch.Games), cfg.TotalGames())
	}
	played := map[TeamID]int{}
	home := map[TeamID]int{}
	booked := map[teamDay]bool{}
	perDay := map[int]int{}
	type seriesInfo struct {
		home, away TeamID
		days       []int
		nums       []int
	}
	series := map[int]*seriesInfo{}
	for _, g := range sch.Games {
		bad := false
		for _, t := range []TeamID{g.Home, g.Away} {
			if !teams[t] {
				add(KindUnknownTeam, t, g.GameDay, "not in the league")
				bad = true
			}
		}
		if g.Home == g.Away {
			add(KindSelfPlay, g.Home, g.GameDay, "plays itself")
			bad = true
		}
		if g.GameDay < 1 || g.GameDay > sch.GameDays {
			add(KindGameDay, "", g.GameDay, "outside 1..%d", sch.GameDays)
			bad = true
		}
		if bad {
			continue
		}
		perDay[g.GameDay]++
		for _, t := range []TeamID{g.Home, g.Away} {
			key := teamDay{t, g.GameDay}
			if booked[key] {
				add(KindDoubleBooked, t, g.GameDay, "plays twice")
			}
			booked[key] = true
			played[t]++
		}
		home[g.Home]++
		si := series[g.SeriesID]
		if si == nil {
			si = &seriesInfo{home: g.Home, away: g.Away}
			series[g.SeriesID] = si
		}
		if si.home != g.Home || si.away != g.Away {
			add(KindSeries, g.Home, g.GameDay, "series %d changes teams or host", g.SeriesID)
		}
		si.days = append(si.days, g.GameDay)
		si.nums = append(si.nums, g.GameInSeries)
	}
	for d := 1; d <= sch.GameDays; d++ {
		if want := cfg.Teams / 2; perDay[d] != want {
			add(KindGamesPerDay, "", d, "%d games, want %d", perDay[d], want)
		}
	}
	for _, t := range s.Teams() {
		if played[t] != cfg.GamesPerTeam {
			add(KindGamesPerTeam, t, 0, "plays %d games, want %d", played[t], cfg.GamesPerTeam)
		}
		// within one game of half: |home - G/2| <= 1, in whole numbers
		if abs(2*home[t]-cfg.GamesPerTeam) > 2 {
			add(KindHomeBalance, t, 0, "%d home games of %d", home[t], cfg.GamesPerTeam)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(series)) {
		si := series[id]
		slices.Sort(si.days)
		slices.Sort(si.nums)
		if n := len(si.days); n < cfg.SeriesLength[0] || n > cfg.SeriesLength[1] {
			add(KindSeriesLength, si.home, si.days[0], "series %d has %d games, want %d to %d", id, n, cfg.SeriesLength[0], cfg.SeriesLength[1])
		}
		for k, d := range si.days {
			if d != si.days[0]+k || si.nums[k] != k+1 {
				add(KindSeries, si.home, si.days[0], "series %d is not on consecutive game-days, numbered from 1", id)
				break
			}
		}
	}
	return out
}
