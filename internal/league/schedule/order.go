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
// neighbour pair to a random place, until none is left.
func order(blocks []block, r *rand.Rand) ([]block, bool) {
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
