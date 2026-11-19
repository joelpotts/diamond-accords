package narration

import (
	"baseball-sim/internal/engine/prob"
)

// ColorKey is the key of colour-commentary entries.
const ColorKey = "color"

// candidate is one line that could be chosen, with its entry's weight.
type candidate struct {
	line   *Line
	weight float64
}

// candidates returns the lines of the most specific matching tier: among
// the entries whose filter matches tags and that have at least minSpec
// filter keys, those with the most keys (specificity). nil when none match.
//
// Entries come in file, entry, line order, so the result is in a stable
// order: what WeightedIndex needs to be deterministic. The slice is the
// narrator's scratch space, valid until the next call.
func (n *Narrator) candidates(entries []*Entry, tags Tags, minSpec int) []candidate {
	best := -1
	for _, e := range entries {
		if s := len(e.When); s >= minSpec && s > best && e.Matches(tags) {
			best = s
		}
	}
	n.cands = n.cands[:0]
	if best < 0 {
		return nil
	}
	for _, e := range entries {
		if len(e.When) != best || !e.Matches(tags) {
			continue
		}
		for i := range e.Lines {
			n.cands = append(n.cands, candidate{line: &e.Lines[i], weight: e.Weight})
		}
	}
	return n.cands
}

// pick chooses a line. Recent lines have their weight multiplied by the
// repeat penalty. With two or more lines still weighted it draws exactly
// once from the narration stream; with one it takes it; with none (every
// line recent and the penalty 0) it takes the least recently used line.
// The last two draw nothing. reused reports the least-recently-used case.
func (n *Narrator) pick(cands []candidate) (line *Line, reused bool) {
	n.weights = n.weights[:0]
	positive, only := 0, -1
	for i, c := range cands {
		w := c.weight
		if n.recent.contains(c.line.ID) {
			w *= n.opts.RepeatPenalty
		}
		n.weights = append(n.weights, w)
		if w > 0 {
			positive++
			only = i
		}
	}
	switch positive {
	case 0:
		return n.recent.leastRecent(cands), true
	case 1:
		return cands[only].line, false
	}
	// WeightedIndex is what prob.WeightedChoice uses underneath; calling it
	// directly reuses n.weights instead of allocating per event.
	return cands[prob.WeightedIndex(n.r, n.weights)].line, false
}

// recentLines remembers which lines were used in the last `window`
// events of a game (main and colour lines alike). It is equivalent to a
// ring of recent line IDs, but stores each line's latest event number
// instead, which also gives the least recently used line directly. It holds
// at most one number per line in the library.
//
// The window counts events rather than selections so that colour lines,
// which add selections, don't shrink it: no line repeats within window
// events, whatever the colour rate.
type recentLines struct {
	window int
	now    int            // the current event's number, 1-based
	last   map[string]int // line ID -> number of the event it was last used on
}

func newRecentLines(window int) recentLines {
	return recentLines{window: window, last: map[string]int{}}
}

// tick starts the next event.
func (r *recentLines) tick() { r.now++ }

func (r *recentLines) use(id string) { r.last[id] = r.now }

// contains reports whether id was used on this event or the window before.
func (r *recentLines) contains(id string) bool {
	u, ok := r.last[id]
	return ok && r.window > 0 && r.now-u <= r.window
}

// leastRecent returns the candidate used longest ago (never-used lines
// first, then earliest use; ties keep candidate order).
func (r *recentLines) leastRecent(cands []candidate) *Line {
	best, bestUse := 0, r.last[cands[0].line.ID]
	for i, c := range cands[1:] {
		if u := r.last[c.line.ID]; u < bestUse {
			best, bestUse = i+1, u
		}
	}
	return cands[best].line
}
