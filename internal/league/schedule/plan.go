package schedule

import (
	"errors"
	"maps"
	"slices"
)

// planLengths says how many series of each length make up total game-days
// when every series length is in [lo, hi]: counts[l] series of l games.
// Series of length prefer (3, kept inside the range) are favoured, so a
// 114-game season is thirty-eight 3-game series, not a mix.
func planLengths(total, lo, hi, prefer int) (map[int]int, error) {
	prefer = min(max(prefer, lo), hi)
	const unreachable = 1 << 30
	cost := make([]int, total+1) // cheapest way to fill t days
	last := make([]int, total+1) // the series length that ends it
	for t := 1; t <= total; t++ {
		cost[t] = unreachable
		for l := lo; l <= hi && l <= t; l++ {
			if cost[t-l] == unreachable {
				continue
			}
			d := l - prefer
			if d < 0 {
				d = -d
			}
			if c := cost[t-l] + d*d + 1; c < cost[t] || c == cost[t] && l == prefer {
				cost[t], last[t] = c, l
			}
		}
	}
	if total > 0 && cost[total] == unreachable {
		return nil, errors.New("schedule: game-days cannot be split into series of the allowed lengths")
	}
	counts := map[int]int{}
	for t := total; t > 0; t -= last[t] {
		counts[last[t]]++
	}
	return counts, nil
}

// balanced says whether a team with these series (counts[l] series of l
// games) can host within one game of half its games: some of the series
// add up to within one of half the total. Every series of three with an odd
// number of them can't (3 hosted series of 9 games is 9, 6 is 6: never 4.5
// ± 1).
func balanced(counts map[int]int) bool {
	total := 0
	for l, n := range counts {
		total += l * n
	}
	can := make([]bool, total+1) // can[s]: some series add up to s
	can[0] = true
	for _, l := range slices.Sorted(maps.Keys(counts)) {
		for range counts[l] {
			for s := total; s >= l; s-- {
				can[s] = can[s] || can[s-l]
			}
		}
	}
	for s, ok := range can {
		if ok && 2*s >= total-2 && 2*s <= total+2 {
			return true
		}
	}
	return false
}

// evenBalanced is a stronger balance every team can reach at once: each
// length of 3 or more is used an even number of times (each length's series
// then split evenly into home and away, league-wide), and only series of 2
// or 1 may be odd. balanced alone isn't enough: with 3+3+4, a team that
// hosts its 4-game series must be away for both 3-game ones, and the teams
// can't all arrange that together.
func evenBalanced(counts map[int]int) bool {
	odd := 0
	for l, n := range counts {
		if n%2 == 1 {
			if l >= 3 {
				return false
			}
			odd += l
		}
	}
	return odd <= 2
}

// planBalanced is planLengths for one team's game-days that also keeps home
// and away balanced: the cheapest plan if it is evenBalanced; otherwise the
// cheapest evenBalanced plan with a few series of other lengths in place of
// preferred ones; otherwise the cheapest that is at least balanced. A plan
// that can't balance is still returned when nothing better exists: the
// generator then reports it.
func planBalanced(total, lo, hi, prefer int) (map[int]int, error) {
	best, err := planLengths(total, lo, hi, prefer)
	if err != nil || evenBalanced(best) {
		return best, err
	}
	prefer = min(max(prefer, lo), hi)
	cost := func(c map[int]int) int {
		n := 0
		for l, k := range c {
			d := l - prefer
			n += k * (d*d + 1)
		}
		return n
	}
	var found, weak map[int]int
	// Up to six series of other lengths, the rest of the preferred length.
	var try func(c map[int]int, extra, from int)
	try = func(c map[int]int, extra, from int) {
		rest := total
		for l, k := range c {
			rest -= l * k
		}
		if rest >= 0 && rest%prefer == 0 {
			plan := maps.Clone(c)
			if rest > 0 {
				plan[prefer] += rest / prefer
			}
			switch {
			case evenBalanced(plan):
				if found == nil || cost(plan) < cost(found) {
					found = plan
				}
			case balanced(plan):
				if weak == nil || cost(plan) < cost(weak) {
					weak = plan
				}
			}
		}
		if extra == 0 {
			return
		}
		for l := from; l <= hi; l++ {
			if l == prefer {
				continue
			}
			c[l]++
			try(c, extra-1, l)
			if c[l]--; c[l] == 0 {
				delete(c, l)
			}
		}
	}
	try(map[int]int{}, 6, lo)
	switch {
	case found != nil:
		return found, nil
	case weak != nil && !balanced(best):
		return weak, nil
	}
	return best, nil
}
