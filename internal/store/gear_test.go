package store_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// Gear round trip (E20.1): types without faction or origin, pieces by
// holder in slot order, the Lost & Found, history, one piece per slot.
func TestGearRoundTrip(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	teams := storetest.League(t, st, 2)
	team, _, err := st.LoadTeam(ctx, domain.TeamID(teams[0]), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	a, b := team.Lineup[0].PlayerID, team.Lineup[1].PlayerID

	types := []gear.Type{
		{ID: "bat_t", Name: "Bat T", Noun: "Bat", Description: "A bat.", Slot: gear.SlotBat, Rarity: gear.Standard,
			Bonuses: map[string]int{"Power": 3}, For: gear.ForAny, Upgrade: gear.Upgrade{Attr: "Gap", Ability: "x"},
			Faction: "SecretCorp", Origin: "a secret origin"},
		{ID: "kit_t", Name: "Kit T", Noun: "Cap", Description: "A cap.", Slot: gear.SlotKit, Rarity: gear.Custom,
			Bonuses: map[string]int{"Speed": 4, "Stealing": 2}, For: gear.ForAny, Faction: "SecretCorp", Origin: "a secret origin"},
	}
	if err := st.UpsertGearTypes(ctx, types); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertGearTypes(ctx, types); err != nil { // idempotent
		t.Fatal(err)
	}
	rows, err := st.R.ListGearTypes(ctx)
	if err != nil || len(rows) != 2 {
		t.Fatalf("%d types %v", len(rows), err)
	}
	for _, r := range rows {
		if d := strings.ToLower(r.Definition); strings.Contains(d, "faction") || strings.Contains(d, "origin") || strings.Contains(d, "secret") {
			t.Errorf("gear_types.definition leaks design data: %s", r.Definition)
		}
	}

	piece := func(typeID string, n int, slot gear.Slot, holder domain.PlayerID, bonuses map[string]int) gear.Piece {
		s, err := gear.Serial(typeID, n)
		if err != nil {
			t.Fatal(err)
		}
		return gear.Piece{Serial: s, TypeID: typeID, Number: n, Name: s, Slot: slot, Rarity: gear.Standard, Bonuses: bonuses,
			Holder: holder, Source: gear.SourceStarting}
	}
	issued := gear.Event{Kind: gear.EventIssued, ToPlayer: a, ToTeam: domain.TeamID(teams[0]), Source: gear.SourceStarting}
	err = st.WriteTx(ctx, func(q *db.Queries) error {
		for _, p := range []gear.Piece{
			piece("kit_t", 1, gear.SlotKit, a, map[string]int{"Speed": 4, "Stealing": 2}),
			piece("bat_t", 1, gear.SlotBat, a, map[string]int{"Power": 3}),
			piece("bat_t", 2, gear.SlotBat, "", map[string]int{"Power": 3}),
			piece("bat_t", 3, gear.SlotBat, "", map[string]int{"Power": 3}),
		} {
			if err := store.InsertGear(ctx, q, p, issued); err != nil {
				return err
			}
		}
		if n, err := store.NextGearNumber(ctx, q, "bat_t"); err != nil || n != 4 {
			t.Errorf("next number %d %v", n, err)
		}
		if n, err := store.NextGearNumber(ctx, q, "kit_t_none"); err != nil || n != 1 {
			t.Errorf("next number of an unused type %d %v", n, err)
		}
		return q.InsertGearEvent(ctx, db.InsertGearEventParams{Serial: "bat-t-0001", SeasonNumber: 1, Kind: gear.EventUpgraded, Source: "custom_fitting"})
	})
	if err != nil {
		t.Fatal(err)
	}

	held, err := st.PlayerGear(ctx, []domain.PlayerID{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if len(held) != 1 || len(held[a]) != 2 || held[a][0].Serial != "bat-t-0001" || held[a][1].Serial != "kit-t-0001" ||
		!maps.Equal(held[a][1].Bonuses, map[string]int{"Speed": 4, "Stealing": 2}) {
		t.Errorf("player gear %+v", held)
	}
	if none, err := st.PlayerGear(ctx, nil); err != nil || len(none) != 0 {
		t.Errorf("no players: %v %v", none, err)
	}
	lf, err := st.LostAndFound(ctx)
	if err != nil || len(lf) != 2 || lf[0].Serial != "bat-t-0002" || lf[0].Holder != "" {
		t.Errorf("lost and found %+v %v", lf, err)
	}
	p, err := st.GearBySerial(ctx, "kit-t-0001")
	if err != nil || p.Holder != a || p.Source != gear.SourceStarting || p.Name != "kit-t-0001" {
		t.Errorf("by serial %+v %v", p, err)
	}
	if _, err := st.GearBySerial(ctx, "nope-0001"); err == nil || !strings.Contains(err.Error(), store.ErrNotFound.Error()) {
		t.Errorf("missing serial: %v", err)
	}
	evs, err := st.GearEvents(ctx, "bat-t-0001")
	if err != nil || len(evs) != 2 || evs[0].Seq != 1 || evs[0].Kind != gear.EventIssued || evs[0].ToPlayer != a || evs[1].Seq != 2 || evs[1].SeasonNumber != 1 {
		t.Errorf("events %+v %v", evs, err)
	}

	// A second bat for the same player breaks UNIQUE (holder, slot).
	err = st.WriteTx(ctx, func(q *db.Queries) error {
		return store.InsertGear(ctx, q, piece("bat_t", 4, gear.SlotBat, a, map[string]int{"Power": 3}), issued)
	})
	if err == nil {
		t.Error("a player holds two bats")
	}
}
