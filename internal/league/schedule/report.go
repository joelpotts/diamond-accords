package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"baseball-sim/internal/league"
)

// Range is the fewest and most of something.
type Range struct{ Min, Max int }

// Report measures a schedule: the soft constraints (how long the road trips
// are, whether the same teams meet twice in a row) and the shape of the
// matchups. The code that creates a season logs it.
type Report struct {
	Attempts int // attempts it took (1 is the first seed)
	Games    int
	GameDays int

	Teams            []TeamStats // one per team, in league order
	Home             Range       // team home games
	LongestRoadTrip  int         // consecutive away game-days, any team
	LongestHomeStand int
	LongestOffRun    int // consecutive off game-days (odd-sized leagues), any team
	MaxPairHomeGap   int // most a pair's home games differ, either way round
	BackToBackSeries int // times a team meets the same opponent in two series in a row
	SeriesByLength   map[int]int
	Division         Range // games per pair, by how the two teams are related
	League           Range
	Interleague      Range
}

// TeamStats is how one team's season looks.
type TeamStats struct {
	Team             TeamID
	Games, Home      int
	LongestRoadTrip  int // consecutive away game-days
	LongestHomeStand int
	LongestOffRun    int // consecutive off game-days (odd-sized leagues)
}

var _ fmt.Stringer = Report{}

// String lists the report, one line per measure.
func (r Report) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "games %d over %d game-days (attempt %d)\n", r.Games, r.GameDays, r.Attempts)
	fmt.Fprintf(&b, "home games per team %d to %d\n", r.Home.Min, r.Home.Max)
	fmt.Fprintf(&b, "longest road trip %d days, longest home stand %d days, longest off run %d days\n", r.LongestRoadTrip, r.LongestHomeStand, r.LongestOffRun)
	fmt.Fprintf(&b, "same opponent in back-to-back series %d, widest pair home gap %d games\n", r.BackToBackSeries, r.MaxPairHomeGap)
	b.WriteString("series by length:")
	for _, l := range slices.Sorted(maps.Keys(r.SeriesByLength)) {
		fmt.Fprintf(&b, " %d×%d", r.SeriesByLength[l], l)
	}
	fmt.Fprintf(&b, "\ngames per pair: division %d to %d, league %d to %d, interleague %d to %d", r.Division.Min, r.Division.Max, r.League.Min, r.League.Max, r.Interleague.Min, r.Interleague.Max)
	return b.String()
}

// stretch is what one team does on one game-day: off, or a game.
type stretch struct {
	played bool
	opp    int
	home   bool
	series int
}

// measure fills in the report from the games alone.
func measure(sch Schedule, s league.Structure) Report {
	layout := layoutOf(s, false)
	index := map[TeamID]int{}
	for i, t := range layout {
		index[t.id] = i
	}
	n := len(layout)
	days := make([][]stretch, n) // days[team][day-1]
	for i := range days {
		days[i] = make([]stretch, sch.GameDays)
	}
	pair := make([][]int, n) // games between two teams
	hosted := make([][]int, n)
	for i := range n {
		pair[i], hosted[i] = make([]int, n), make([]int, n)
	}
	seriesLen := map[int]int{}
	for _, g := range sch.Games {
		h, a := index[g.Home], index[g.Away]
		days[h][g.GameDay-1] = stretch{true, a, true, g.SeriesID}
		days[a][g.GameDay-1] = stretch{true, h, false, g.SeriesID}
		pair[h][a]++
		pair[a][h]++
		hosted[h][a]++
		seriesLen[g.SeriesID]++
	}
	r := Report{Games: len(sch.Games), GameDays: sch.GameDays, SeriesByLength: map[int]int{}}
	for _, l := range seriesLen {
		r.SeriesByLength[l]++
	}
	r.Home = Range{Min: 1 << 30}
	for t := range n {
		ts := TeamStats{Team: layout[t].id}
		var run, last int // run of the same kind: 1 home, -1 away, 0 off
		prev, prevSeries := -1, 0
		for _, d := range days[t] {
			kind := 0
			switch {
			case d.played && d.home:
				kind, ts.Home = 1, ts.Home+1
			case d.played:
				kind = -1
			}
			if d.played {
				ts.Games++
			}
			if kind == last {
				run++
			} else {
				last, run = kind, 1
			}
			switch kind {
			case 1:
				ts.LongestHomeStand = max(ts.LongestHomeStand, run)
			case -1:
				ts.LongestRoadTrip = max(ts.LongestRoadTrip, run)
			default:
				ts.LongestOffRun = max(ts.LongestOffRun, run)
			}
			if d.played && d.series != prevSeries {
				if prev == d.opp {
					r.BackToBackSeries++
				}
				prev, prevSeries = d.opp, d.series
			}
		}
		r.Teams = append(r.Teams, ts)
		r.Home.Min, r.Home.Max = min(r.Home.Min, ts.Home), max(r.Home.Max, ts.Home)
		r.LongestRoadTrip = max(r.LongestRoadTrip, ts.LongestRoadTrip)
		r.LongestHomeStand = max(r.LongestHomeStand, ts.LongestHomeStand)
		r.LongestOffRun = max(r.LongestOffRun, ts.LongestOffRun)
	}
	first := [3]bool{true, true, true}
	for i := range n {
		for j := i + 1; j < n; j++ {
			r.MaxPairHomeGap = max(r.MaxPairHomeGap, abs(hosted[i][j]-hosted[j][i]))
			kind, rg := 2, &r.Interleague
			switch {
			case layout[i].division == layout[j].division:
				kind, rg = 0, &r.Division
			case layout[i].league == layout[j].league:
				kind, rg = 1, &r.League
			}
			if first[kind] {
				*rg, first[kind] = Range{pair[i][j], pair[i][j]}, false
			}
			rg.Min, rg.Max = min(rg.Min, pair[i][j]), max(rg.Max, pair[i][j])
		}
	}
	return r
}
