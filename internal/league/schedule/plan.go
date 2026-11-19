package schedule

import "errors"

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
