package schedule

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// thirtyTeams is the default league's layout: 2 leagues × 3 divisions × 5.
func thirtyTeams() []slot {
	var out []slot
	for l := range 2 {
		for d := range 3 {
			for range 5 {
				out = append(out, slot{league: fmt.Sprint(l), division: fmt.Sprint(l, "-", d)})
			}
		}
	}
	return out
}

func TestPlanLengths(t *testing.T) {
	tests := []struct {
		name          string
		total, lo, hi int
		want          map[int]int // nil: an error
	}{
		{"all threes", 162, 2, 4, map[int]int{3: 54}},
		{"a two to fill", 20, 2, 4, map[int]int{3: 6, 2: 1}},
		{"threes and fours", 7, 3, 4, map[int]int{3: 1, 4: 1}},
		{"nothing fits", 5, 3, 4, nil},
		{"prefer is clamped into the range", 12, 4, 6, map[int]int{4: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := planLengths(tt.total, tt.lo, tt.hi, 3)
			if tt.want == nil {
				if err == nil {
					t.Fatalf("got %v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			sum := 0
			for l, n := range got {
				sum += l * n
			}
			if sum != tt.total || fmt.Sprint(got) != fmt.Sprint(tt.want) {
				t.Errorf("got %v (%d days), want %v (%d days)", got, sum, tt.want, tt.total)
			}
		})
	}
}

func TestAllocate(t *testing.T) {
	layout := thirtyTeams()
	w := weights(layout, [3]float64{4, 2, 1})
	x := ideal(w, 54)
	for i := range x {
		var sum float64
		for _, v := range x[i] {
			sum += v
		}
		if sum < 53.999 || sum > 54.001 {
			t.Fatalf("ideal row %d sums to %v, want 54", i, sum)
		}
	}
	for seed := uint64(1); seed <= 20; seed++ {
		a, err := allocate(x, 54, rand.New(rand.NewPCG(seed, 0)))
		if err != nil {
			t.Fatal(err)
		}
		for i := range a {
			sum := 0
			for j := range a[i] {
				sum += a[i][j]
				if a[i][j] != a[j][i] {
					t.Fatalf("seed %d: a[%d][%d] = %d but a[%d][%d] = %d", seed, i, j, a[i][j], j, i, a[j][i])
				}
			}
			if sum != 54 || a[i][i] != 0 {
				t.Fatalf("seed %d: row %d sums to %d (diagonal %d), want 54", seed, i, sum, a[i][i])
			}
		}
		// team 0's rivals are 1-4, its league 5-14, the other league 15-29
		if lo, hi := slices.Min(a[0][1:5]), slices.Max(a[0][5:15]); lo < hi {
			t.Errorf("seed %d: a division rival met %d times, a league team %d", seed, lo, hi)
		}
		if lo, hi := slices.Min(a[0][5:15]), slices.Max(a[0][15:]); lo < hi {
			t.Errorf("seed %d: a league team met %d times, an interleague team %d", seed, lo, hi)
		}
	}
}

func TestDecompose(t *testing.T) {
	layout := thirtyTeams()
	x := ideal(weights(layout, [3]float64{4, 2, 1}), 54)
	for seed := uint64(1); seed <= 20; seed++ {
		r := rand.New(rand.NewPCG(seed, 1))
		a, err := allocate(x, 54, r)
		if err != nil {
			t.Fatal(err)
		}
		ms, err := decompose(a, 54, r)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if len(ms) != 54 {
			t.Fatalf("seed %d: %d matchings, want 54", seed, len(ms))
		}
		meet := make([][]int, len(a))
		for i := range meet {
			meet[i] = make([]int, len(a))
		}
		for k, m := range ms {
			for i, j := range m {
				if j < 0 || j == i || m[j] != i {
					t.Fatalf("seed %d: matching %d is not a perfect matching at team %d", seed, k, i)
				}
				meet[i][j]++
			}
		}
		if fmt.Sprint(meet) != fmt.Sprint(a) {
			t.Fatalf("seed %d: the matchings do not add up to the allocation", seed)
		}
	}
}

func TestDecomposeGivesUpOnAnOddCycle(t *testing.T) {
	// A triangle of teams plus a fourth that meets nobody cannot be matched.
	a := [][]int{{0, 1, 1, 0}, {1, 0, 1, 0}, {1, 1, 0, 0}, {0, 0, 0, 0}}
	if _, err := decompose(a, 2, rand.New(rand.NewPCG(1, 1))); err == nil {
		t.Fatal("want an error")
	}
}
