package items_test

import (
	"slices"
	"sync"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/offseason"
)

var e202 = []string{"equipment_grant", "sponsor_prototype", "the_workshop", "custom_fitting", "lost_and_found_claim", "the_heist", "repossession", "hand_me_down"}

var (
	gearOnce sync.Once
	gearCat  *gear.Catalog
	gearErr  error
)

// repoGear is content/gear, validated with the repo's abilities.
func repoGear(t testing.TB) *gear.Catalog {
	t.Helper()
	gearOnce.Do(func() {
		gearCat, gearErr = gear.LoadDir("../../../content/gear", gear.Options{Abilities: fullAbilities(t.(*testing.T))})
	})
	if gearErr != nil {
		t.Fatal(gearErr)
	}
	return gearCat
}

// emptyGear gives c the repo catalog and no pieces.
func emptyGear(t testing.TB, c *offseason.Context) *offseason.GearState {
	t.Helper()
	c.League.Gear = &offseason.GearState{Catalog: repoGear(t), Weights: gear.DefaultConfig().RarityWeights,
		Pieces: map[string]*gear.Piece{}, Next: map[string]int{}}
	return c.League.Gear
}

// put makes a piece of typeID at rarity for holder ("" : the Lost & Found)
// and stores it as loaded (not fresh), as if an earlier offseason made it.
func put(t testing.TB, c *offseason.Context, typeID string, rarity gear.Rarity, holder domain.PlayerID) *gear.Piece {
	t.Helper()
	g := c.League.Gear
	n := max(g.Next[typeID], 1)
	pl := domain.Player{ID: holder, LastName: "Ash"}
	if p := c.League.Player(holder); p != nil {
		pl = p.Player
	}
	p, err := gear.Make(g.Catalog, typeID, rarity, pl, n, rng.New(uint64(n)).Stream("put"))
	if err != nil {
		t.Fatal(err)
	}
	g.Next[typeID] = n + 1
	p.Holder, p.Source = holder, gear.SourceStarting
	g.Pieces[p.Serial] = &p
	return &p
}

// withGear gives c random gear: each player has a 40% chance of one piece
// of a rarity rolled 60/30/10 that they can be handed (their slot free),
// and six pieces lie in the Lost & Found.
func withGear(t testing.TB, c *offseason.Context, seed uint64) {
	t.Helper()
	g := emptyGear(t, c)
	r := rng.New(seed).Stream("test.gear")
	w := gear.Weights{Standard: 60, Custom: 30, Prototype: 10}
	for _, team := range c.League.Teams {
		for _, s := range team.Lineup {
			for range 2 {
				if r.Float64() >= 0.4 {
					continue
				}
				rarity := gear.RollRarity(r, w)
				var ok []gear.Type
				for _, ty := range c.TypesOf(rarity, "") {
					if c.CanHand(s.PlayerID, ty) && g.InSlot(s.PlayerID, ty.Slot) == nil {
						ok = append(ok, ty)
					}
				}
				if len(ok) > 0 {
					put(t, c, ok[r.IntN(len(ok))].ID, rarity, s.PlayerID)
				}
			}
		}
	}
	types := g.Catalog.IDs()
	for range 6 {
		id := types[r.IntN(len(types))]
		ty, _ := g.Catalog.Type(id)
		put(t, c, id, ty.Rarity, "")
	}
}

// checkGear is the gear invariants: one piece per slot, every holder a
// league player, melted pieces never held and melted into a live piece.
func checkGear(t testing.TB, c *offseason.Context) {
	t.Helper()
	g := c.League.Gear
	seen := map[string]bool{}
	for _, s := range slicesSorted(g.Pieces) {
		p := g.Pieces[s]
		if p.RetiredInto != "" {
			if p.Holder != "" {
				t.Fatalf("melted %s is held by %s", p.Serial, p.Holder)
			}
			if into := g.Pieces[p.RetiredInto]; into == nil || into.RetiredInto != "" {
				t.Fatalf("%s melted into %q, not a live piece", p.Serial, p.RetiredInto)
			}
			continue
		}
		if p.Holder == "" {
			continue
		}
		if c.League.Player(p.Holder) == nil {
			t.Fatalf("%s held by unknown %s", p.Serial, p.Holder)
		}
		key := string(p.Holder) + "/" + string(p.Slot)
		if seen[key] {
			t.Fatalf("%s holds two %s pieces", p.Holder, p.Slot)
		}
		seen[key] = true
	}
}

func slicesSorted(m map[string]*gear.Piece) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
