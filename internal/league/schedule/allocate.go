package schedule

import (
	"errors"
	"math"
	"math/rand/v2"
)

// weights returns w[i][j], how much more often teams i and j meet: the
// division, league or interleague weight, by how the two are related. The bye
// slot (the dummy team of an odd-sized league) is an equal opponent to
// everyone, so every team sits out equally often.
func weights(layout []slot, ow [3]float64) [][]float64 {
	n := len(layout)
	w := make([][]float64, n)
	for i := range w {
		w[i] = make([]float64, n)
		for j := range w[i] {
			switch {
			case i == j:
			case layout[i].bye || layout[j].bye:
				w[i][j] = ow[2]
			case layout[i].division == layout[j].division:
				w[i][j] = ow[0]
			case layout[i].league == layout[j].league:
				w[i][j] = ow[1]
			default:
				w[i][j] = ow[2]
			}
		}
	}
	return w
}

// ideal scales w into a symmetric matrix of real numbers whose every row sums
// to degree: x[i][j] = d[i]·d[j]·w[i][j]. Scaling rows alone would make
// x[i][j] and x[j][i] differ whenever the rows' weights differ; this
// symmetric scaling (Sinkhorn) keeps one number per pair.
func ideal(w [][]float64, degree int) [][]float64 {
	n := len(w)
	d := make([]float64, n)
	for i := range d {
		d[i] = 1
	}
	for range 500 {
		worst := 0.0
		for i := range n {
			var sum float64
			for j := range n {
				sum += d[j] * w[i][j]
			}
			worst = math.Max(worst, math.Abs(d[i]*sum-float64(degree)))
			d[i] = math.Sqrt(d[i] * float64(degree) / sum)
		}
		if worst < 1e-9 {
			break
		}
	}
	x := make([][]float64, n)
	for i := range x {
		x[i] = make([]float64, n)
		for j := range x[i] {
			x[i][j] = d[i] * d[j] * w[i][j]
		}
	}
	return x
}

// allocate turns the ideal real numbers into whole counts a[i][j] = a[j][i]
// with every row summing to degree: round down, then hand out the missing
// units one pair at a time to the pair furthest below its ideal. Ties are
// broken by r, so a different seed gives a different (equally fair) layout.
func allocate(x [][]float64, degree int, r *rand.Rand) ([][]int, error) {
	n := len(x)
	a := make([][]int, n)
	need := make([]int, n) // units team i still needs
	for i := range a {
		a[i] = make([]int, n)
		need[i] = degree
	}
	for i := range n {
		for j := i + 1; j < n; j++ {
			f := int(math.Floor(x[i][j] + 1e-9))
			a[i][j], a[j][i] = f, f
			need[i] -= f
			need[j] -= f
		}
	}
	order := r.Perm(n) // the scan order breaks ties
	// pick is the pair, of two teams who both need units, furthest below its
	// ideal. With capped, a pair never goes above its ideal rounded up.
	pick := func(capped bool) (int, int) {
		bi, bj, best := -1, -1, math.Inf(-1)
		for _, i := range order {
			for _, j := range order {
				if i >= j || need[i] <= 0 || need[j] <= 0 {
					continue
				}
				if capped && float64(a[i][j]) >= math.Ceil(x[i][j]-1e-9) {
					continue
				}
				if gap := x[i][j] - float64(a[i][j]); gap > best {
					bi, bj, best = i, j, gap
				}
			}
		}
		return bi, bj
	}
	for {
		bi, bj := pick(true)
		if bi < 0 {
			bi, bj = pick(false)
		}
		if bi >= 0 {
			a[bi][bj]++
			a[bj][bi]++
			need[bi]--
			need[bj]--
			continue
		}
		// Nobody pairs up: one team still needs two or more (the total is
		// even, so never exactly one). Take a unit from the pair (j, k)
		// that is furthest above its ideal and give both of them to i.
		i := -1
		for t := range n {
			if need[t] > 0 {
				i = t
			}
		}
		if i < 0 {
			return a, nil
		}
		bj, bk, worst := -1, -1, math.Inf(-1)
		for _, j := range order {
			for _, k := range order {
				if j < k && j != i && k != i && a[j][k] > 0 {
					if over := float64(a[j][k]) - x[j][k]; over > worst {
						bj, bk, worst = j, k, over
					}
				}
			}
		}
		if bj < 0 {
			return nil, errors.New("schedule: cannot balance the matchup counts")
		}
		a[bj][bk]--
		a[bk][bj]--
		a[i][bj]++
		a[bj][i]++
		a[i][bk]++
		a[bk][i]++
		need[i] -= 2
	}
}
