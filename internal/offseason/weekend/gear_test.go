package weekend

import (
	"context"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/league"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

var gearItems = []string{"equipment_grant", "sponsor_prototype", "the_workshop", "custom_fitting", "lost_and_found_claim", "the_heist", "repossession", "hand_me_down"}

// A Reveal whose candidates are all gear items (E20.2), with gear in the
// database: the moves are saved (one piece per slot holds), every logged
// event lands in gear_events with change_id naming its own gear ledger
// row, and a second run changes nothing.
func TestRevealSavesGear(t *testing.T) {
	ctx := context.Background()
	var cat *gear.Catalog
	var reg *abilities.Registry
	e, r := newRevealEnv(t, func(e *env) {
		cat, reg = setupGear(t, e)
		e.a.Gear, e.a.GearWeights, e.a.Abilities = cat, gear.DefaultConfig().RarityWeights, reg
	})
	if n := e.count(t, "offseason_candidates"); n == 0 {
		t.Fatal("the Audit with gear picked no candidates")
	}
	issued := e.count(t, "gear_events")

	// Every candidate becomes a gear item.
	for i, team := range e.teams {
		for slot := 1; slot <= 3; slot++ {
			if _, err := e.st.WriteDB().Exec(`UPDATE offseason_candidates SET item_id = ?, targets = '{}' WHERE season_id = ? AND team_id = ? AND slot = ?`,
				gearItems[(i*3+slot-1)%len(gearItems)], revealSeason, team, slot); err != nil {
				t.Fatal(err)
			}
		}
	}

	r.Gear, r.GearWeights, r.Abilities = cat, gear.DefaultConfig().RarityWeights, reg
	if err := r.Run(ctx, revealSeason); err != nil {
		t.Fatal(err)
	}
	ledger := e.rows(t, `SELECT seq || '|' || targets FROM offseason_changes WHERE season_id = ? AND kind = 'gear' ORDER BY seq`, revealSeason)
	events := e.rows(t, `SELECT change_id || '|' || serial || '|' || kind || '|' || source FROM gear_events WHERE change_id IS NOT NULL ORDER BY change_id`)
	if len(ledger) == 0 || len(ledger) != len(events) || e.count(t, "gear_events") != issued+len(events) {
		t.Fatalf("%d gear ledger rows, %d linked events (%d events in all, %d issued)", len(ledger), len(events), e.count(t, "gear_events"), issued)
	}
	for i, ev := range events {
		parts := strings.Split(ev, "|")
		seq, targets := strings.SplitN(ledger[i], "|", 2)[0], strings.SplitN(ledger[i], "|", 2)[1]
		if parts[0] != seq || !strings.Contains(targets, `"`+parts[1]+`"`) || !strings.Contains(strings.Join(gearItems, ","), parts[3]) {
			t.Errorf("event %s doesn't match ledger row %s", ev, ledger[i])
		}
	}
	// A moved or made piece names the item as its source and season 1.
	for _, s := range e.rows(t, `SELECT serial || '|' || source || '|' || acquired_season FROM gear WHERE source != 'starting'`) {
		if p := strings.Split(s, "|"); !strings.Contains(strings.Join(gearItems, ","), p[1]) || p[2] != "1" {
			t.Errorf("piece %s", s)
		}
	}
	// Melted pieces are never held.
	if n := e.rows(t, `SELECT serial FROM gear WHERE retired_into IS NOT NULL AND holder_player_id IS NOT NULL`); len(n) > 0 {
		t.Errorf("melted and held: %v", n)
	}
	before := e.rows(t, `SELECT serial || COALESCE(holder_player_id, '-') || rarity || bonuses FROM gear ORDER BY serial`)
	if err := r.Run(ctx, revealSeason); err != nil {
		t.Fatal(err)
	}
	if after := e.rows(t, `SELECT serial || COALESCE(holder_player_id, '-') || rarity || bonuses FROM gear ORDER BY serial`); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Error("a second Reveal changed the gear")
	}
	t.Logf("%d gear changes saved", len(events))
}

// setupGear stores the repo's abilities and gear types and gives each
// team a Standard bat on its leadoff hitter and a Custom glove on its
// second, with two pieces in the Lost & Found.
func setupGear(t *testing.T, e *env) (*gear.Catalog, *abilities.Registry) {
	t.Helper()
	ctx := context.Background()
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
	rows, err := league.AbilityRows(acat, reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.UpsertAbilities(ctx, rows); err != nil {
		t.Fatal(err)
	}
	if err := e.st.UpsertGearTypes(ctx, cat.Types()); err != nil {
		t.Fatal(err)
	}

	// Each team: a Standard bat on its leadoff hitter, a Custom glove on
	// its second; two pieces in the Lost & Found.
	err = e.st.WriteTx(ctx, func(q *db.Queries) error {
		n := 1
		for _, team := range e.teams {
			tm, _, err := e.st.LoadTeam(ctx, domain.TeamID(team), storetest.Season)
			if err != nil {
				return err
			}
			for _, pc := range []struct {
				typeID string
				holder domain.PlayerID
			}{{"gavel_bat", tm.Lineup[0].PlayerID}, {"living_glove", tm.Lineup[1].PlayerID}} {
				ty, _ := cat.Type(pc.typeID)
				p, err := gear.Make(cat, pc.typeID, ty.Rarity, domain.Player{ID: pc.holder, LastName: "Ash"}, n, rand.New(rand.NewPCG(1, uint64(n))))
				if err != nil {
					return err
				}
				p.Holder, p.Source = pc.holder, gear.SourceStarting
				if err := store.InsertGear(ctx, q, p, gear.Event{Kind: gear.EventIssued, ToPlayer: pc.holder, Source: gear.SourceStarting}); err != nil {
					return err
				}
			}
			n++
		}
		for _, id := range []string{"cloud_catcher", "mag_lev_spikes"} {
			p, _ := gear.Make(cat, id, gear.Standard, domain.Player{}, 50, nil)
			p.Source = gear.SourceStarting
			if err := store.InsertGear(ctx, q, p, gear.Event{Kind: gear.EventIssued, Source: gear.SourceStarting}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return cat, reg
}
