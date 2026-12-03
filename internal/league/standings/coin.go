package standings

import (
	"cmp"
	"slices"

	"baseball-sim/internal/engine/rng"
)

// CoinFlip is the COMMISSIONER coin flip of a season's close (E18.2): it
// orders teams by rng.Hash64(seasonSeed, "commissioner-coin", teamID),
// lowest first, then by id (equal hashes never happen in practice). Each
// team's hash is its own, so the flip doesn't depend on the group's order
// or on any other group.
func CoinFlip(seasonSeed uint64) TieFunc {
	return func(ids []string) []string {
		out := slices.Clone(ids)
		slices.SortFunc(out, func(a, b string) int {
			return cmp.Or(cmp.Compare(rng.Hash64(seasonSeed, "commissioner-coin", a), rng.Hash64(seasonSeed, "commissioner-coin", b)),
				cmp.Compare(a, b))
		})
		return out
	}
}
