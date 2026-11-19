package schedule

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
)

// series is one series between two teams, hosted by host (a or b).
type series struct {
	a, b   int
	host   int
	length int
	start  int // first game-day, 1-based
}

func (s series) guest() int { return s.a + s.b - s.host }

// seriesOf lists the real series of the blocks in time order. A pair with the
// bye slot is no series: it is an off stretch.
func seriesOf(layout []slot, blocks []block) []series {
	var out []series
	day := 1
	for _, b := range blocks {
		for i, j := range b.partner {
			if i < j && !layout[i].bye && !layout[j].bye {
				out = append(out, series{a: i, b: j, host: i, length: b.length, start: day})
			}
		}
		day += b.length
	}
	return out
}

// homeAway decides who hosts each series, in two passes. The first walks the
// series in time order and picks the host who is most overdue for home games
// or has been away longest, which keeps streaks short. It cannot see the end
// of the season, so a few teams finish a series or two off an even split. The
// second pass (rebalance) fixes that.
func homeAway(teams int, ss []series, opt Options, r *rand.Rand) error {
	tl := newTally(teams)
	run := make([]int, teams) // consecutive game-days: > 0 at home, < 0 away
	for k := range ss {
		s := &ss[k]
		i, j, l := s.a, s.b, s.length
		// want is how much a team would like to host: more when it is
		// behind on home games or has been away a while, less after a home
		// stand, less when it has already hosted this opponent more.
		want := func(t, other int) int {
			return -tl.diff[t] - 3*run[t] - 2*(tl.hosted[t][other]-tl.hosted[other][t])
		}
		// tooLong counts the streak limits a choice of host would break.
		tooLong := func(host, guest int) (bad int) {
			if run[host] > 0 && run[host]+l > opt.MaxHomeStand {
				bad++
			}
			if run[guest] < 0 && -run[guest]+l > opt.MaxRoadTrip {
				bad++
			}
			return bad
		}
		ci, cj := tooLong(i, j), tooLong(j, i)
		si, sj := want(i, j)-want(j, i), want(j, i)-want(i, j)
		switch {
		case ci != cj:
			if cj < ci {
				s.host = j
			}
		case sj > si, sj == si && r.IntN(2) == 0:
			s.host = j
		}
		tl.add(*s)
		run[s.host] = max(run[s.host], 0) + l
		run[s.guest()] = min(run[s.guest()], 0) - l
	}
	return rebalance(teams, ss, tl, opt)
}

func newMatrix(n int) [][]int {
	m := make([][]int, n)
	for i := range m {
		m[i] = make([]int, n)
	}
	return m
}

// tally is how the hosts of the series add up: diff[t] is team t's home games
// minus away games, hosted[a][b] the games a hosted against b.
type tally struct {
	diff   []int
	hosted [][]int
}

func newTally(teams int) *tally {
	return &tally{diff: make([]int, teams), hosted: newMatrix(teams)}
}

// add counts series s, with its host as it is now.
func (t *tally) add(s series) { t.count(s, 1) }

// flip makes the guest of series k its host.
func (t *tally) flip(ss []series, k int) {
	t.count(ss[k], -1)
	ss[k].host = ss[k].guest()
	t.count(ss[k], 1)
}

func (t *tally) count(s series, sign int) {
	t.diff[s.host] += sign * s.length
	t.diff[s.guest()] -= sign * s.length
	t.hosted[s.host][s.guest()] += sign * s.length
}

// rebalance flips hosts until every team's home games are within one of
// half. It takes the team furthest over and the one furthest under and flips
// a chain of series between them (flipPath): the teams in between each gain
// one home series and lose another, so only the two ends change.
func rebalance(teams int, ss []series, t *tally, opt Options) error {
	for range 10 * teams * teams {
		hi, lo := 0, 0
		for i := range teams {
			if t.diff[i] > t.diff[hi] {
				hi = i
			}
			if t.diff[i] < t.diff[lo] {
				lo = i
			}
		}
		if t.diff[hi] <= 2 && t.diff[lo] >= -2 {
			return nil
		}
		path := flipPath(ss, teams, hi, lo, t, opt)
		if path == nil {
			return errors.New("schedule: home and away cannot be balanced")
		}
		for _, k := range path {
			t.flip(ss, k)
		}
	}
	return errors.New("schedule: home and away did not settle")
}

// flipPath finds, breadth first, a shortest chain of series from team from to
// team to in which each team hosted the next, all of one length l that moves
// both ends towards balance. A series may be flipped only if its pair has not
// hosted it fewer times than the other side (so pairs do not drift apart) and
// if neither team's streaks get longer.
func flipPath(ss []series, teams, from, to int, tl *tally, opt Options) []int {
	var lengths []int
	for _, s := range ss {
		if !slices.Contains(lengths, s.length) {
			lengths = append(lengths, s.length)
		}
	}
	slices.Sort(lengths)
	for _, l := range lengths {
		if tl.diff[from]-2*l < -2 || tl.diff[to]+2*l > 2 {
			continue
		}
		via := make([]int, teams) // the series that first reached each team
		seen := make([]bool, teams)
		seen[from] = true
		queue := []int{from}
		for len(queue) > 0 && !seen[to] {
			t := queue[0]
			queue = queue[1:]
			for k, s := range ss {
				g := s.guest()
				if s.length != l || s.host != t || seen[g] {
					continue
				}
				if tl.hosted[t][g]-tl.hosted[g][t] < l || !flipKeepsStreaks(ss, k, opt) {
					continue
				}
				seen[g] = true
				via[g] = k
				queue = append(queue, g)
			}
		}
		if !seen[to] {
			continue
		}
		var path []int
		for t := to; t != from; t = ss[via[t]].host {
			path = append(path, via[t])
		}
		return path
	}
	return nil
}

// flipKeepsStreaks says whether flipping series k leaves both teams' longest
// road trip and home stand no further over the limits than they were.
func flipKeepsStreaks(ss []series, k int, opt Options) bool {
	for _, t := range []int{ss[k].a, ss[k].b} {
		if streakExcess(ss, t, k, opt) > streakExcess(ss, t, -1, opt) {
			return false
		}
	}
	return true
}

// streakExcess is how far team t's longest road trip and home stand run over
// the limits, with series flip (-1 for none) flipped.
func streakExcess(ss []series, t, flip int, opt Options) int {
	over, run := 0, 0 // run: > 0 home, < 0 away, in game-days
	for k, s := range ss {
		if s.a != t && s.b != t {
			continue
		}
		host := s.host
		if k == flip {
			host = s.guest()
		}
		days := s.length
		if host != t {
			days = -days
		}
		if run*days > 0 { // same kind of stretch as the last one
			run += days
		} else {
			run = days
		}
		over = max(over, run-opt.MaxHomeStand, -run-opt.MaxRoadTrip)
	}
	return over
}

// gamesOf writes the games of the series, sorted by (GameDay, Home).
func gamesOf(layout []slot, ss []series) []ScheduledGame {
	var out []ScheduledGame
	for k, s := range ss {
		for g := range s.length {
			out = append(out, ScheduledGame{
				GameDay: s.start + g, Away: layout[s.guest()].id, Home: layout[s.host].id,
				SeriesID: k + 1, GameInSeries: g + 1,
			})
		}
	}
	slices.SortFunc(out, func(a, b ScheduledGame) int {
		if a.GameDay != b.GameDay {
			return a.GameDay - b.GameDay
		}
		return strings.Compare(a.Home, b.Home)
	})
	return out
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
