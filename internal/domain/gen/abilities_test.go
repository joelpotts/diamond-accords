package gen

import (
	"math"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
)

var testPool = AbilityPool{
	Position: []string{"bat_a", "bat_b", "run_a", "field_a"},
	Pitcher:  []string{"bat_a", "bat_b", "pitch_a"},
}

func withPool(t *testing.T) Config {
	cfg := testConfig(t)
	cfg.Abilities.Pool = testPool
	return cfg
}

// About One of players get one ability and Two get two different ones,
// each from their own kind's pool, drawn about uniformly.
func TestAbilityShares(t *testing.T) {
	cfg := withPool(t)
	g, err := NewPlayerGenerator(5, cfg)
	if err != nil {
		t.Fatal(err)
	}
	const n = 6000
	for _, pos := range []domain.Position{domain.PosUnknown, domain.PosP} {
		pool := testPool.Position
		if pos == domain.PosP {
			pool = testPool.Pitcher
		}
		counts, perID := [3]int{}, map[string]int{}
		for range n {
			p := g.Player(Options{Position: pos})
			if len(p.Abilities) > 2 {
				t.Fatalf("%s: %d abilities", p.ID, len(p.Abilities))
			}
			counts[len(p.Abilities)]++
			if len(p.Abilities) == 2 && p.Abilities[0].ID == p.Abilities[1].ID {
				t.Fatalf("%s: %s twice", p.ID, p.Abilities[0].ID)
			}
			for _, a := range p.Abilities {
				if !slices.Contains(pool, a.ID) {
					t.Fatalf("%s (%v): %s isn't in its pool %v", p.ID, pos, a.ID, pool)
				}
				perID[a.ID]++
			}
		}
		one, two := float64(counts[1])/n, float64(counts[2])/n
		if math.Abs(one-cfg.Abilities.One) > 0.03 || math.Abs(two-cfg.Abilities.Two) > 0.03 {
			t.Errorf("%v: one %.3f two %.3f, want %.2f and %.2f ± 0.03", pos, one, two, cfg.Abilities.One, cfg.Abilities.Two)
		}
		total := counts[1] + 2*counts[2]
		for _, id := range pool {
			if share := float64(perID[id]) / float64(total); math.Abs(share-1/float64(len(pool))) > 0.05 {
				t.Errorf("%v: %s drawn %.3f of the time, want about 1/%d", pos, id, share, len(pool))
			}
		}
	}
}

// Abilities have their own stream: everything else about a player is the
// same with or without a pool. Without one, or in all-average mode,
// nobody gets an ability.
func TestAbilitiesChangeNothingElse(t *testing.T) {
	plain := generate(t, 9, 300, Options{})
	g, err := NewPlayerGenerator(9, withPool(t))
	if err != nil {
		t.Fatal(err)
	}
	got := 0
	for i, want := range plain {
		p := g.Player(Options{})
		if want.Abilities != nil {
			t.Fatalf("%s has abilities without a pool", want.ID)
		}
		got += len(p.Abilities)
		p.Abilities = nil
		if string(mustJSON(t, p)) != string(mustJSON(t, want)) {
			t.Fatalf("player %d differs beyond its abilities", i)
		}
	}
	if got == 0 {
		t.Error("no abilities drawn")
	}
	avg, err := NewPlayerGenerator(9, withPool(t))
	if err != nil {
		t.Fatal(err)
	}
	for range 300 {
		if p := avg.Player(Options{Mode: ModeAllAverage}); len(p.Abilities) > 0 {
			t.Fatalf("all-average %s got %v", p.ID, p.Abilities)
		}
	}
}

// A pool smaller than two still works: one ability at most.
func TestAbilitiesTinyPool(t *testing.T) {
	cfg := testConfig(t)
	cfg.Abilities = AbilityConfig{Two: 1, Pool: AbilityPool{Position: []string{"only"}}}
	g, err := NewPlayerGenerator(1, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if p := g.Player(Options{}); len(p.Abilities) != 1 || p.Abilities[0].ID != "only" {
		t.Errorf("abilities %v", p.Abilities)
	}
	if p := g.Player(Options{Position: domain.PosP}); len(p.Abilities) != 0 {
		t.Errorf("pitcher with an empty pool got %v", p.Abilities)
	}
}

func TestAbilityConfigValidate(t *testing.T) {
	for name, a := range map[string]AbilityConfig{
		"negative share": {One: -0.1},
		"shares over 1":  {One: 0.8, Two: 0.3},
		"repeated id":    {Pool: AbilityPool{Pitcher: []string{"x", "x"}}},
		"empty id":       {Pool: AbilityPool{Position: []string{""}}},
	} {
		cfg := testConfig(t)
		cfg.Abilities = a
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "abilities") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
