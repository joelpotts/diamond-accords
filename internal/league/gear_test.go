package league

import (
	"context"
	"path/filepath"
	"testing"

	"baseball-sim/internal/abilities"
	_ "baseball-sim/internal/abilities/code" // cannon_arm (E9.2)
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

func repoGearCatalog(t *testing.T) *gear.Catalog {
	t.Helper()
	root := storetest.Root(t)
	c, err := simcfg.Load(filepath.Join(root, "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	acat, err := abilities.LoadDir(filepath.Join(root, "content", "abilities"), abilities.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := abilities.NewRegistry(acat)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := gear.LoadDir(filepath.Join(root, "content", "gear"), gear.Options{Abilities: reg})
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// Starting gear (E20.1) through E16.2's hook point: the first boot stores
// gear.Starting's pieces, each with one "issued" event; a reseed with
// Reset replaces them.
func TestBootStartingGear(t *testing.T) {
	fx := loadBootFixture(t)
	st := storetest.New(t)
	ctx := context.Background()
	f := leagueFile(t, "league.yaml")
	cat := repoGearCatalog(t)
	cfg := gear.DefaultConfig()
	if err := st.UpsertGearTypes(ctx, cat.Types()); err != nil {
		t.Fatal(err)
	}
	_, err := Boot(ctx, BootDeps{Store: st, File: f, FileHash: "h", Gen: fx.cfg, Weights: fx.weights,
		StartingGear: StartingGear(cat, cfg, f.Seed)})
	if err != nil {
		t.Fatal(err)
	}
	gl, err := gen.GenerateFromFile(f, fx.cfg)
	if err != nil {
		t.Fatal(err)
	}
	want, err := gear.Starting(cat, cfg, f.Seed, gl.Teams)
	if err != nil {
		t.Fatal(err)
	}
	stored := func() (pieces, events int) {
		t.Helper()
		for table, n := range map[string]*int{"gear": &pieces, "gear_events": &events} {
			if err := st.ReadDB().QueryRow("SELECT count(*) FROM " + table).Scan(n); err != nil {
				t.Fatal(err)
			}
		}
		return pieces, events
	}
	if p, e := stored(); p != len(want) || e != len(want) || p < 8 {
		t.Fatalf("%d pieces and %d events stored, want %d each", p, e, len(want))
	}
	got, err := st.GearBySerial(ctx, want[0].Serial)
	if err != nil || got.Holder != want[0].Holder || got.Name != want[0].Name || got.Source != gear.SourceStarting {
		t.Errorf("%+v %v, want %+v", got, err, want[0].Piece)
	}
	evs, err := st.GearEvents(ctx, want[0].Serial)
	if err != nil || len(evs) != 1 || evs[0].Kind != gear.EventIssued || evs[0].ToTeam != want[0].TeamID || evs[0].SeasonNumber != 0 {
		t.Errorf("events %+v %v", evs, err)
	}

	// cmd/seed --league --reset: the old gear goes with the old players.
	after := StartingGear(cat, cfg, f.Seed)
	_, err = st.SeedFileLeague(ctx, store.FileSeedRequest{League: gl, Seed: f.Seed, ConfigHash: "h", Weights: fx.weights, Reset: true,
		After: func(ctx context.Context, q *db.Queries) error { return after(ctx, q, gl) }})
	if err != nil {
		t.Fatal(err)
	}
	if p, e := stored(); p != len(want) || e != len(want) {
		t.Errorf("after reset: %d pieces, %d events", p, e)
	}
}
