package hopper_test

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/league/hopper"
)

// fakeGen makes a placeholder new player at the slot's position.
func fakeGen(seed uint64, slot hopper.Slot) (domain.Player, error) {
	return domain.Player{FirstName: "New", LastName: fmt.Sprint(seed % 1000), Attrs: domain.DefaultAttributes(),
		Positions: []domain.PositionRating{{Position: slot.Position, Proficiency: 50}}}, nil
}

var lineup = []domain.Position{domain.Pos2B, domain.PosP, domain.PosCF, domain.PosSS, domain.PosC, domain.Pos1B, domain.Pos3B, domain.PosLF, domain.PosRF}

func slots(team domain.TeamID) []hopper.Slot {
	out := make([]hopper.Slot, len(lineup))
	for i, p := range lineup {
		out[i] = hopper.Slot{TeamID: team, Order: i + 1, Position: p}
	}
	return out
}

func entry(id string, pos domain.Position, season int) hopper.PoolEntry {
	return hopper.PoolEntry{
		Player: domain.Player{ID: domain.PlayerID(id), LastName: id, Attrs: domain.DefaultAttributes(),
			Positions: []domain.PositionRating{{Position: pos, Proficiency: 61}}},
		LeftTeamID: "omnidyne-ironclads", Position: pos, EnteredSeason: season,
	}
}

// randomPool is n pool players of random positions and seasons 1..season.
func randomPool(seed uint64, n, season int) []hopper.PoolEntry {
	r := rng.New(seed).Stream("test.pool")
	all := append([]domain.Position{domain.PosP}, lineup...)
	var out []hopper.PoolEntry
	for i := range n {
		out = append(out, entry(fmt.Sprintf("p_%03d", i), all[r.IntN(len(all))], 1+r.IntN(season)))
	}
	return out
}

// The draw over 2,000 seeds and random pools: the pitcher slot only gets
// a former pitcher or a new player, field slots never a former pitcher,
// nobody who entered this season, nobody twice; an empty pool or no
// eligible player generates. Arrivals play their slot's position.
func TestDrawProperties(t *testing.T) {
	for seed := range uint64(2000) {
		season := 3 + int(seed%5)
		pool := randomPool(seed, int(seed%25), season)
		arrivals, err := hopper.Draw(seed, season, 0.5, slots("dreamdeck-snoozers"), pool, fakeGen)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[domain.PlayerID]bool{}
		for _, a := range arrivals {
			if seen[a.Player.ID] {
				t.Fatalf("seed %d: %s drawn twice", seed, a.Player.ID)
			}
			seen[a.Player.ID] = true
			if len(a.Player.Positions) != 1 || a.Player.Positions[0].Position != a.Slot.Position {
				t.Fatalf("seed %d: slot %d (%s) arrival plays %v", seed, a.Slot.Order, a.Slot.Position, a.Player.Positions)
			}
			e := a.FromPool
			if e == nil {
				if a.Player.ID != hopper.IDFor(seed, a.Slot) {
					t.Fatalf("seed %d: generated id %s", seed, a.Player.ID)
				}
				continue
			}
			if e.EnteredSeason >= season {
				t.Fatalf("seed %d: %s entered in season %d, drawn in %d", seed, e.Player.ID, e.EnteredSeason, season)
			}
			if (e.Position == domain.PosP) != (a.Slot.Position == domain.PosP) {
				t.Fatalf("seed %d: %s (left as %s) drawn for %s", seed, e.Player.ID, e.Position, a.Slot.Position)
			}
			if a.Player.Positions[0].Proficiency != 61 {
				t.Fatalf("seed %d: proficiency %d, want the old 61", seed, a.Player.Positions[0].Proficiency)
			}
		}
	}
}

func TestDrawEdgeCases(t *testing.T) {
	cases := []struct {
		name    string
		pool    []hopper.PoolEntry
		chance  float64
		returns int
	}{
		{"empty pool", nil, 1, 0},
		{"chance 0", randomPool(1, 20, 2), 0, 0},
		{"same season only", []hopper.PoolEntry{entry("p_a", domain.PosLF, 5), entry("p_b", domain.PosP, 5)}, 1, 0},
		{"only pitchers: one return, at P", []hopper.PoolEntry{entry("p_a", domain.PosP, 1), entry("p_b", domain.PosP, 2)}, 1, 1},
		{"chance 1: every slot with an eligible player", []hopper.PoolEntry{entry("p_a", domain.PosLF, 1), entry("p_b", domain.PosC, 1), entry("p_c", domain.PosP, 1)}, 1, 3},
	}
	for _, c := range cases {
		arrivals, err := hopper.Draw(7, 5, c.chance, slots("t"), c.pool, fakeGen)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, a := range arrivals {
			if a.FromPool != nil {
				n++
				if c.name == "only pitchers: one return, at P" && a.Slot.Position != domain.PosP {
					t.Errorf("%s: a pitcher returned at %s", c.name, a.Slot.Position)
				}
			}
		}
		if n != c.returns || len(arrivals) != 9 {
			t.Errorf("%s: %d returns (%d arrivals), want %d", c.name, n, len(arrivals), c.returns)
		}
	}
}

// Over 100,000 slot draws with an eligible pool, the return share is
// 0.05 ± 0.003.
func TestReturnShare(t *testing.T) {
	n := 100_000
	if testing.Short() {
		n = 20_000
	}
	pool := []hopper.PoolEntry{entry("p_a", domain.PosP, 1)}
	for i := range 40 {
		pool = append(pool, entry(fmt.Sprintf("p_f%02d", i), domain.PosLF, 1))
	}
	returns, draws := 0, 0
	for seed := uint64(0); draws < n; seed++ {
		arrivals, err := hopper.Draw(seed, 2, 0.05, slots(domain.TeamID(fmt.Sprint("t", seed%7))), pool, fakeGen)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range arrivals {
			draws++
			if a.FromPool != nil {
				returns++
			}
		}
	}
	tol := 0.003
	if testing.Short() {
		tol = 0.006
	}
	if share := float64(returns) / float64(draws); math.Abs(share-0.05) > tol {
		t.Errorf("return share %.4f over %d draws, want 0.05 ± %v", share, draws, tol)
	}
}

func TestDrawIsDeterministic(t *testing.T) {
	pool := randomPool(3, 30, 4)
	a, _ := hopper.Draw(99, 5, 0.3, slots("t"), pool, fakeGen)
	b, _ := hopper.Draw(99, 5, 0.3, slots("t"), slices.Clone(pool), fakeGen)
	slices.Reverse(pool) // pool order never matters
	c, _ := hopper.Draw(99, 5, 0.3, slots("t"), pool, fakeGen)
	if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(a, c) {
		t.Error("the same inputs gave different arrivals")
	}
}
