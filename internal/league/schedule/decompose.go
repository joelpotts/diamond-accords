package schedule

import (
	"errors"
	"math/bits"
	"math/rand/v2"
	"slices"
)

// decompose splits a, a symmetric matrix of counts whose every row sums to
// degree, into degree perfect matchings: matchings[k][i] is the partner of
// team i in the k-th one, and pair (i, j) appears in exactly a[i][j] of them.
// It takes the matchings one at a time, each time preferring the pairs with
// the most meetings left, and gives up (errStuck) if the leftover cannot be
// matched; the caller retries with another seed.
func decompose(a [][]int, degree int, r *rand.Rand) ([][]int, error) {
	n := len(a)
	left := make([][]int, n)
	for i := range left {
		left[i] = slices.Clone(a[i])
	}
	var out [][]int
	for k := range degree {
		if degree-k <= finishDegree {
			rest, ok := colourEdges(left, degree-k, r)
			if !ok {
				return nil, errStuck
			}
			return append(out, rest...), nil
		}
		m, ok := perfectMatching(left, r)
		if !ok {
			return nil, errStuck
		}
		for i, j := range m {
			if i < j {
				left[i][j]--
				left[j][i]--
			}
		}
		out = append(out, m)
	}
	return out, nil
}

var errStuck = errors.New("schedule: no perfect matching in what is left")

// matchBudget bounds the search for one matching.
const matchBudget = 20000

// perfectMatching finds a perfect matching in the graph of pairs with
// left > 0 by depth-first search: always settle the team with the fewest
// options first, and try its partners with the most meetings left first
// (those pairs are the ones that could not be placed later).
func perfectMatching(left [][]int, r *rand.Rand) ([]int, bool) {
	n := len(left)
	partner := make([]int, n)
	for i := range partner {
		partner[i] = -1
	}
	budget := matchBudget
	var solve func() bool
	solve = func() bool {
		budget--
		if budget < 0 {
			return false
		}
		u, fewest := -1, n+1
		for i := range n {
			if partner[i] >= 0 {
				continue
			}
			options := 0
			for j := range n {
				if left[i][j] > 0 && partner[j] < 0 {
					options++
				}
			}
			if options < fewest {
				u, fewest = i, options
			}
		}
		if u < 0 {
			return true
		}
		cands := r.Perm(n)
		slices.SortStableFunc(cands, func(x, y int) int { return left[u][y] - left[u][x] })
		for _, v := range cands {
			if left[u][v] == 0 {
				break // sorted: only zeros follow
			}
			if partner[v] >= 0 {
				continue
			}
			partner[u], partner[v] = v, u
			if solve() {
				return true
			}
			partner[u], partner[v] = -1, -1
		}
		return false
	}
	return partner, solve()
}

// finishDegree is how many matchings are left when the search switches from
// taking them one at a time to colouring all the remaining edges at once.
// Taking matchings greedily is fine while the leftover is thick, but the
// last two are impossible if the leftover has an odd cycle, so the end is
// searched properly.
const finishDegree = 4

// colourEdges splits left, whose rows all sum to k, into k perfect matchings
// by giving every remaining meeting one of k colours so that no team sees a
// colour twice: depth first, always colouring the meeting with the fewest
// colours still available.
func colourEdges(left [][]int, k int, r *rand.Rand) ([][]int, bool) {
	n := len(left)
	type edge struct{ i, j int }
	var edges []edge
	for i := range n {
		for j := i + 1; j < n; j++ {
			for range left[i][j] {
				edges = append(edges, edge{i, j})
			}
		}
	}
	r.Shuffle(len(edges), func(a, b int) { edges[a], edges[b] = edges[b], edges[a] })
	used := make([]uint32, n) // colours team i already has
	colour := make([]int, len(edges))
	for e := range colour {
		colour[e] = -1
	}
	all := uint32(1)<<k - 1
	budget := 200000
	var solve func(done int) bool
	solve = func(done int) bool {
		budget--
		if budget < 0 {
			return false
		}
		if done == len(edges) {
			return true
		}
		pick, fewest := -1, k+1
		for e, ed := range edges {
			if colour[e] >= 0 {
				continue
			}
			if free := bits.OnesCount32(all &^ (used[ed.i] | used[ed.j])); free < fewest {
				pick, fewest = e, free
			}
		}
		if fewest == 0 {
			return false
		}
		ed := edges[pick]
		for c := range k {
			bit := uint32(1) << c
			if (used[ed.i]|used[ed.j])&bit != 0 {
				continue
			}
			colour[pick] = c
			used[ed.i] |= bit
			used[ed.j] |= bit
			if solve(done + 1) {
				return true
			}
			colour[pick] = -1
			used[ed.i] &^= bit
			used[ed.j] &^= bit
		}
		return false
	}
	if !solve(0) {
		return nil, false
	}
	out := make([][]int, k)
	for c := range out {
		out[c] = make([]int, n)
	}
	for e, ed := range edges {
		out[colour[e]][ed.i] = ed.j
		out[colour[e]][ed.j] = ed.i
	}
	return out, true
}
