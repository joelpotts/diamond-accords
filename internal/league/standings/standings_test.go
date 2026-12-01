package standings

import (
	"fmt"
	"slices"
	"testing"

	"baseball-sim/internal/engine/rng"
)

// h2hOf builds a HeadToHead from one row per team: row[x] is its record
// against x. Both directions must agree, as the store's do.
func h2hOf(t *testing.T, rows map[string]map[string]WL) HeadToHead {
	t.Helper()
	h := HeadToHead{}
	for a, row := range rows {
		for b, r := range row {
			if back := rows[b][a]; back.W != r.L || back.L != r.W {
				t.Fatalf("%s vs %s is %d-%d, %s vs %s is %d-%d", a, b, r.W, r.L, b, a, back.W, back.L)
			}
			h[[2]string{a, b}] = r
		}
	}
	return h
}

// workedExample is the story's division: A, B and C at 60-54, D at 58-56.
func workedExample(t *testing.T, aVsB WL) ([]Team, HeadToHead) {
	t.Helper()
	teams := []Team{{"A", 60, 54}, {"B", 60, 54}, {"C", 60, 54}, {"D", 58, 56}}
	return teams, h2hOf(t, map[string]map[string]WL{
		"A": {"B": aVsB, "C": {6, 6}, "D": {6, 7}},
		"B": {"A": {aVsB.L, aVsB.W}, "C": {8, 4}, "D": {7, 6}},
		"C": {"A": {6, 6}, "B": {4, 8}, "D": {6, 6}},
		"D": {"A": {7, 6}, "B": {6, 7}, "C": {6, 6}},
	})
}

func TestOrderWorkedExample(t *testing.T) {
	cases := []struct {
		name string
		aVsB WL
		want []Placed
	}{
		{"A beat B 7-5", WL{7, 5}, []Placed{{"A", ByHeadToHead}, {"B", ByHeadToHead}, {"C", ByHeadToHead}, {"D", ByRecord}}},
		// Changing only A-B to 6-6 changes the three-way records too: A
		// 12-12, B 14-10, C 10-14. The variant the story means (A and B
		// still ahead of C, but level with each other) is
		// TestOrderSplitPairFallsToTheTie.
		{"A and B split 6-6", WL{6, 6}, []Placed{{"B", ByHeadToHead}, {"A", ByHeadToHead}, {"C", ByHeadToHead}, {"D", ByRecord}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			teams, h2h := workedExample(t, tc.aVsB)
			if got := Order(teams, h2h, ByID); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestOrderSplitPairFallsToTheTie is the story's 6-6 variant: A and B are
// still 13-11 against the three-way group (C is 10-14) but split their own
// games, so C is 3rd by head-to-head and A and B go to the tie, by id.
func TestOrderSplitPairFallsToTheTie(t *testing.T) {
	teams := []Team{{"B", 60, 54}, {"A", 60, 54}, {"C", 60, 54}, {"D", 58, 56}}
	h2h := h2hOf(t, map[string]map[string]WL{
		"A": {"B": {6, 6}, "C": {7, 5}, "D": {6, 7}},
		"B": {"A": {6, 6}, "C": {7, 5}, "D": {7, 6}},
		"C": {"A": {5, 7}, "B": {5, 7}, "D": {6, 6}},
		"D": {"A": {7, 6}, "B": {6, 7}, "C": {6, 6}},
	})
	want := []Placed{{"A", ByTie}, {"B", ByTie}, {"C", ByHeadToHead}, {"D", ByRecord}}
	if got := Order(teams, h2h, ByID); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	// The tie function decides, not the id: reversed, B comes first.
	rev := func(ids []string) []string {
		out := ByID(ids)
		slices.Reverse(out)
		return out
	}
	want = []Placed{{"B", ByTie}, {"A", ByTie}, {"C", ByHeadToHead}, {"D", ByRecord}}
	if got := Order(teams, h2h, rev); !slices.Equal(got, want) {
		t.Errorf("reversed tie: got %v, want %v", got, want)
	}
}

// TestOrderNeverMetIsFiveHundred: X never played Y or Z, so it is .500 in
// the mini-league, between Y (3-1, .750) and Z (1-3, .250).
func TestOrderNeverMetIsFiveHundred(t *testing.T) {
	teams := []Team{{"X", 10, 10}, {"Y", 10, 10}, {"Z", 10, 10}}
	h2h := h2hOf(t, map[string]map[string]WL{
		"Y": {"Z": {3, 1}},
		"Z": {"Y": {1, 3}},
	})
	want := []Placed{{"Y", ByHeadToHead}, {"X", ByHeadToHead}, {"Z", ByHeadToHead}}
	if got := Order(teams, h2h, ByID); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestOrderByRecord(t *testing.T) {
	teams := []Team{{"a", 0, 0}, {"b", 3, 1}, {"c", 1, 0}, {"d", 0, 5}}
	// c 1.000, b .750; a with no games is .000 like d, and they never met.
	want := []Placed{{"c", ByRecord}, {"b", ByRecord}, {"a", ByTie}, {"d", ByTie}}
	if got := Order(teams, nil, ByID); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	// Exact comparison: 2-1 and 4-2 are the same percentage.
	teams = []Team{{"p", 4, 2}, {"q", 2, 1}}
	want = []Placed{{"p", ByTie}, {"q", ByTie}}
	if got := Order(teams, nil, ByID); !slices.Equal(got, want) {
		t.Errorf("2-1 vs 4-2: got %v, want %v", got, want)
	}
}

func TestOrderEmpty(t *testing.T) {
	if got := Order(nil, nil, ByID); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestOrderPanicsOnABadTieFunc(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	Order([]Team{{"a", 1, 1}, {"b", 1, 1}}, nil, func([]string) []string { return []string{"a", "a"} })
}

// randomLeague draws n teams with few distinct records (so ties are common)
// and a consistent head-to-head table.
func randomLeague(seed uint64, n int) ([]Team, HeadToHead) {
	r := rng.New(seed).Stream("league")
	teams := make([]Team, n)
	for i := range teams {
		w := 5 + r.IntN(3)
		teams[i] = Team{ID: fmt.Sprintf("t%02d", i), W: w, L: 10 - w}
	}
	h2h := HeadToHead{}
	for i := range teams {
		for j := i + 1; j < n; j++ {
			if r.IntN(4) == 0 {
				continue // never met
			}
			g := r.IntN(5)
			w := r.IntN(g + 1)
			a, b := teams[i].ID, teams[j].ID
			h2h[[2]string{a, b}] = WL{w, g - w}
			h2h[[2]string{b, a}] = WL{g - w, w}
		}
	}
	return teams, h2h
}

func TestOrderIgnoresInputOrder(t *testing.T) {
	leagues := 500
	if testing.Short() {
		leagues = 100
	}
	for seed := range uint64(leagues) {
		n := 1 + int(seed%12)
		teams, h2h := randomLeague(seed, n)
		want := Order(teams, h2h, ByID)
		seen := map[string]bool{}
		for _, p := range want {
			if seen[p.ID] {
				t.Fatalf("seed %d: %s placed twice in %v", seed, p.ID, want)
			}
			seen[p.ID] = true
		}
		if len(want) != n {
			t.Fatalf("seed %d: %d placed, want %d", seed, len(want), n)
		}
		// Better records always come first.
		for i := 1; i < len(want); i++ {
			a, b := teamOf(teams, want[i-1].ID), teamOf(teams, want[i].ID)
			if cmpFrac(record(a), record(b)) > 0 {
				t.Fatalf("seed %d: %v before %v", seed, a, b)
			}
		}
		r := rng.New(seed).Stream("shuffle")
		for range 5 {
			shuffled := slices.Clone(teams)
			r.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
			if got := Order(shuffled, h2h, ByID); !slices.Equal(got, want) {
				t.Fatalf("seed %d: shuffled input gave %v, want %v", seed, got, want)
			}
		}
	}
}

func teamOf(teams []Team, id string) Team {
	for _, t := range teams {
		if t.ID == id {
			return t
		}
	}
	panic(id)
}
