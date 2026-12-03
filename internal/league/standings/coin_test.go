package standings

import (
	"slices"
	"testing"
)

// The worked example's coin flip (E18.2): season seed 42.
func TestCoinFlipWorkedExample(t *testing.T) {
	flip := CoinFlip(42)
	for _, ids := range [][]string{
		{"sanitron-scrubbers", "petronix-robo-hounds"},
		{"petronix-robo-hounds", "sanitron-scrubbers"},
	} {
		if got := flip(ids); !slices.Equal(got, []string{"sanitron-scrubbers", "petronix-robo-hounds"}) {
			t.Errorf("%v: %v", ids, got)
		}
	}
}

// A team's place in a flip doesn't depend on the input order or on who
// else is in the group: the relative order of any two teams is fixed.
func TestCoinFlipIsAFixedOrder(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e", "f", "g"}
	for seed := range uint64(50) {
		flip := CoinFlip(seed)
		all := flip(ids)
		rev := slices.Clone(ids)
		slices.Reverse(rev)
		if !slices.Equal(flip(rev), all) {
			t.Fatalf("seed %d: depends on input order", seed)
		}
		sub := flip([]string{"g", "c", "a"})
		var want []string
		for _, id := range all {
			if id == "a" || id == "c" || id == "g" {
				want = append(want, id)
			}
		}
		if !slices.Equal(sub, want) {
			t.Fatalf("seed %d: subgroup %v, want %v", seed, sub, want)
		}
	}
	if slices.Equal(CoinFlip(1)(ids), CoinFlip(2)(ids)) && slices.Equal(CoinFlip(1)(ids), CoinFlip(3)(ids)) {
		t.Error("the seed doesn't change the flip")
	}
}
