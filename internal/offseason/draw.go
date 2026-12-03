package offseason

import (
	"fmt"
	"slices"

	"baseball-sim/internal/engine/rng"
)

// The weekly draw (M5 plan §6.2 step 1).
const (
	DrawSize    = 8
	DrawSerious = 4 // and DrawSize - DrawSerious goofy
	// KnownForSize is how many categories each team is known for (E18.4):
	// a draw smaller than this is an error.
	KnownForSize = 3
)

// DrawCategories draws the week's categories: DrawSerious serious and the
// rest goofy, none of them in last (last week's IDs; nil for a league's
// first season), none degenerate. The result is in draw order (serious,
// goofy, serious, goofy, ...). If a kind runs short (tiny test leagues),
// the other kind fills in; fewer than KnownForSize usable is an error.
func DrawCategories(p *CategoryPool, s *SeasonStats, last []string, seed uint64) ([]Category, error) {
	r := rng.New(seed).Stream("offseason.categories")
	var serious, goofy []Category
	for _, id := range p.ids {
		if slices.Contains(last, id) {
			continue
		}
		c := p.byID[id]
		if c.Kind == KindSerious {
			serious = append(serious, c)
		} else {
			goofy = append(goofy, c)
		}
	}
	// Always both shuffles, in this order, so one list's length moves the
	// other's draws as little as it can.
	r.Shuffle(len(serious), func(i, j int) { serious[i], serious[j] = serious[j], serious[i] })
	r.Shuffle(len(goofy), func(i, j int) { goofy[i], goofy[j] = goofy[j], goofy[i] })

	usable := func(cs []Category) []Category {
		var out []Category
		for _, c := range cs {
			if !Degenerate(c, s) {
				out = append(out, c)
			}
		}
		return out
	}
	serious, goofy = usable(serious), usable(goofy)
	nGoofy := DrawSize - DrawSerious
	takeS, takeG := min(DrawSerious, len(serious)), min(nGoofy, len(goofy))
	// Fill a short kind from the other's leftovers, in shuffled order.
	if short := DrawSerious - takeS; short > 0 {
		takeG = min(len(goofy), takeG+short)
	}
	if short := nGoofy - takeG; short > 0 {
		takeS = min(len(serious), takeS+short)
	}
	if takeS+takeG < KnownForSize {
		return nil, fmt.Errorf("offseason: season %s: only %d usable categories, want at least %d", s.SeasonID, takeS+takeG, KnownForSize)
	}
	out := make([]Category, 0, takeS+takeG)
	for i := 0; i < max(takeS, takeG); i++ {
		if i < takeS {
			out = append(out, serious[i])
		}
		if i < takeG {
			out = append(out, goofy[i])
		}
	}
	return out, nil
}
