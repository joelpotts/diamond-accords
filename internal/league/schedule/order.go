package schedule

import "math/rand/v2"

// block is a stretch of length game-days in which every team is in one
// series: partner[i] is the opponent of team i (the bye slot of an
// odd-sized league counts as an opponent: its partner has an off stretch).
type block struct {
	length  int
	partner []int
}

// repeats counts the teams that meet the same opponent in two blocks in a
// row. Two such series would run together into one longer than allowed.
func repeats(a, b block) int {
	n := 0
	for i, p := range a.partner {
		if b.partner[i] == p {
			n++
		}
	}
	return n
}

// order puts the blocks in a random sequence in which no pair of teams meets
// in two blocks in a row: shuffle, then move one block of the first bad
// neighbour pair to a random place, until none is left. When that doesn't
// settle (a small league, where few different matchings exist), it builds
// the sequence greedily instead (greedyOrder).
func order(blocks []block, r *rand.Rand) ([]block, bool) {
	if seq, ok := shuffleOrder(blocks, r); ok {
		return seq, true
	}
	for range 50 {
		if seq, ok := greedyOrder(blocks, r, false); ok {
			return seq, true
		}
	}
	// Some leagues can't avoid it: a team in a two-team division meets its
	// one rival in more than half its blocks. Then take the fewest repeats
	// (the report counts them as back-to-back series, a soft limit).
	return greedyOrder(blocks, r, true)
}

// greedyOrder builds the sequence block by block: of the blocks that don't
// repeat a pair of the last one, it takes the hardest to place (the one
// that repeats a pair with the most blocks still left), ties at random.
// Placing the awkward blocks while there is still room is what makes it
// work where shuffling doesn't.
// With relaxed, a block that repeats pairs may follow when nothing else can:
// the one repeating the fewest.
func greedyOrder(blocks []block, r *rand.Rand, relaxed bool) ([]block, bool) {
	left := make([]int, len(blocks))
	for i, k := range r.Perm(len(blocks)) {
		left[i] = k
	}
	var out []block
	for len(left) > 0 {
		best, bestClash, bestRep := -1, -1, 1<<30
		for at, k := range left {
			rep := 0
			if len(out) > 0 {
				rep = repeats(out[len(out)-1], blocks[k])
			}
			if rep > 0 && !relaxed || rep > bestRep {
				continue
			}
			clash := 0
			for _, o := range left {
				if o != k && repeats(blocks[k], blocks[o]) > 0 {
					clash++
				}
			}
			if rep < bestRep || clash > bestClash {
				best, bestClash, bestRep = at, clash, rep
			}
		}
		if best < 0 {
			return nil, false
		}
		out = append(out, blocks[left[best]])
		left = append(left[:best], left[best+1:]...)
	}
	return out, true
}

func shuffleOrder(blocks []block, r *rand.Rand) ([]block, bool) {
	r.Shuffle(len(blocks), func(i, j int) { blocks[i], blocks[j] = blocks[j], blocks[i] })
	for range 20000 {
		bad := -1
		for i := 0; i+1 < len(blocks); i++ {
			if repeats(blocks[i], blocks[i+1]) > 0 {
				bad = i + 1
				break
			}
		}
		if bad < 0 {
			return blocks, true
		}
		other := r.IntN(len(blocks))
		blocks[bad], blocks[other] = blocks[other], blocks[bad]
	}
	return nil, false
}
