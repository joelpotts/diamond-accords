package dto

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
)

// Every ledger kind's public form, with exact keys.
func TestOffseasonChanges(t *testing.T) {
	teams := map[string]store.TeamRef{"B": {ID: "B", Name: "Bees"}}
	names := map[string]store.PlayerName{"p1": {FirstName: "Ada", LastName: "Ash"}, "p9": {FirstName: "Bo", LastName: "Birch"}}
	slider := domain.PitchType{Kind: domain.PitchSlider, Grade: 52}
	changes := []offseason.Change{
		{Kind: offseason.ChangeAttributes, PlayerID: "p1", OtherTeamID: "B", Targets: offseason.Targets{Others: []domain.PlayerID{"p9"}},
			Before: offseason.Snapshot{Attrs: map[string]int{"Contact": 50, "Speed": 61, "Eye": 40}},
			After:  offseason.Snapshot{Attrs: map[string]int{"Contact": 55, "Speed": 58, "Eye": 40}}},
		{Kind: offseason.ChangeAbility, PlayerID: "p1", Targets: offseason.Targets{Ability: "moonshot", Params: map[string]any{"forgot": "night_owl"}}},
		{Kind: offseason.ChangePitch, PlayerID: "p1", Targets: offseason.Targets{Pitch: "Slider"}, After: offseason.Snapshot{Pitches: []domain.PitchType{slider}}},
		{Kind: offseason.ChangeBats, PlayerID: "p1", Before: offseason.Snapshot{Bats: "R"}, After: offseason.Snapshot{Bats: "S"}},
		{Kind: offseason.ChangePositions, PlayerID: "p1",
			Before: offseason.Snapshot{Positions: []domain.PositionRating{{Position: domain.PosLF, Proficiency: 60}}},
			After:  offseason.Snapshot{Positions: []domain.PositionRating{{Position: domain.PosLF, Proficiency: 60}, {Position: domain.PosCF, Proficiency: 50}}}},
		{Kind: offseason.ChangeLineup},
		{Kind: offseason.ChangeNone},
		{Kind: "gear_granted"}, // a later kind: its own field, never here
	}
	got := OffseasonChanges(changes, teams, map[string]string{"moonshot": "Moonshot", "night_owl": "Night Owl"}, names)
	want := []struct{ kind, label, detail, keys string }{
		{"attribute", "Contact", "", "delta,from,kind,label,player"},
		{"attribute", "Speed", "", "delta,from,kind,label,player"},
		{"ability", "Moonshot", "", "kind,label,player"},
		{"forget", "Night Owl", "", "kind,label,player"},
		{"pitch", "Slider", "grade 52", "detail,kind,label,player"},
		{"bats", "Bats", "S", "detail,kind,label,player"},
		{"position", "CF", "from LF", "detail,kind,label,player"},
		{"lineup", "Batting order", "", "kind,label"},
		{"none", "No change", "", "kind,label"},
	}
	if len(got) != len(want) {
		t.Fatalf("%d changes, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		g := got[i]
		if g.Kind != w.kind || g.Label != w.label || g.Detail != w.detail {
			t.Errorf("%d: %+v, want %+v", i, g, w)
		}
		js, _ := json.Marshal(g)
		var m map[string]any
		_ = json.Unmarshal(js, &m)
		var ks []string
		for k := range m {
			ks = append(ks, k)
		}
		if k := strings.Join(slices.Sorted(slices.Values(ks)), ","); k != w.keys {
			t.Errorf("%d (%s): keys %s, want %s", i, w.kind, k, w.keys)
		}
	}
	if *got[0].Delta != 5 || *got[1].Delta != -3 {
		t.Errorf("deltas %d %d", *got[0].Delta, *got[1].Delta)
	}
	if got[0].From.Team.ID != "B" || got[0].From.Player.ID != "p9" || got[0].Player.DisplayName != "Ada Ash" {
		t.Errorf("from %+v", got[0])
	}
	js, _ := json.Marshal(got)
	for _, raw := range []string{"55", "58", "61"} { // the values, never the deltas
		if strings.Contains(string(js), raw) {
			t.Errorf("a raw value %s is in %s", raw, js)
		}
	}
}

// Gear changes (E20.2): public kinds, the piece's facts, from and to, the
// bonuses largest first, the ability's name; melted pieces left out.
func TestGearChanges(t *testing.T) {
	teams := map[string]store.TeamRef{"A": {ID: "A", Name: "Ants"}, "B": {ID: "B", Name: "Bees"}}
	names := map[string]store.PlayerName{"p1": {FirstName: "Ada", LastName: "Ash"}, "p9": {FirstName: "Bo", LastName: "Birch"}}
	piece := func(holder, team, event string) offseason.Snapshot {
		s := map[string]any{"serial": "piston-bat-0001", "name": "Piston Bat MK-II", "slot": "bat", "rarity": "prototype",
			"bonuses": map[string]any{"Gap": 2.0, "Power": 4.0}, "ability": "hydraulic_swing", "event": event}
		if holder != "" {
			s["holderPlayerId"], s["holderTeamId"] = holder, team
		}
		return offseason.Snapshot{Extra: s}
	}
	changes := []offseason.Change{
		{Kind: offseason.ChangeAttributes, PlayerID: "p1"},
		{Kind: offseason.ChangeGear, PlayerID: "p1", OtherTeamID: "B", Before: piece("p9", "B", ""), After: piece("p1", "A", "stolen")},
		{Kind: offseason.ChangeGear, PlayerID: "p1", After: piece("p1", "A", "made")},
		{Kind: offseason.ChangeGear, PlayerID: "p9", Before: piece("p9", "B", ""), After: piece("", "", "melted")},
		{Kind: offseason.ChangeGear, PlayerID: "p9", Before: piece("p9", "B", ""), After: piece("", "", "lost")},
	}
	got := GearChanges(changes, teams, map[string]string{"hydraulic_swing": "Hydraulic Swing"}, names)
	b, _ := json.Marshal(got)
	want := `[{"kind":"stolen","serial":"piston-bat-0001","name":"Piston Bat MK-II","rarity":"prototype","slot":"bat",` +
		`"to":{"team":` + ref(t, teams["A"]) + `,"player":` + pref(t, "p1", names) + `},"from":{"team":` + ref(t, teams["B"]) + `,"player":` + pref(t, "p9", names) + `},` +
		`"bonuses":[{"label":"Power","delta":4},{"label":"Gap","delta":2}],"ability":{"id":"hydraulic_swing","name":"Hydraulic Swing"}},` +
		`{"kind":"granted","serial":"piston-bat-0001","name":"Piston Bat MK-II","rarity":"prototype","slot":"bat",` +
		`"to":{"team":` + ref(t, teams["A"]) + `,"player":` + pref(t, "p1", names) + `},` +
		`"bonuses":[{"label":"Power","delta":4},{"label":"Gap","delta":2}],"ability":{"id":"hydraulic_swing","name":"Hydraulic Swing"}},` +
		`{"kind":"lost","serial":"piston-bat-0001","name":"Piston Bat MK-II","rarity":"prototype","slot":"bat",` +
		`"from":{"team":` + ref(t, teams["B"]) + `,"player":` + pref(t, "p9", names) + `},` +
		`"bonuses":[{"label":"Power","delta":4},{"label":"Gap","delta":2}],"ability":{"id":"hydraulic_swing","name":"Hydraulic Swing"}}]`
	if string(b) != want {
		t.Errorf("got\n%s\nwant\n%s", b, want)
	}
	if s := strings.ToLower(string(b)); strings.Contains(s, "faction") || strings.Contains(s, "origin") {
		t.Error("design data leaked")
	}
	if len(OffseasonChanges(changes[1:], teams, nil, names)) != 0 {
		t.Error("gear rows appear in the item's changes")
	}
}

func ref(t *testing.T, r store.TeamRef) string {
	t.Helper()
	b, _ := json.Marshal(NewTeamRef(r))
	return string(b)
}

func pref(t *testing.T, id string, names map[string]store.PlayerName) string {
	t.Helper()
	b, _ := json.Marshal(NewPlayerRef(id, names))
	return string(b)
}

// reveal.hopper (E22.1): the team, crowns before, the departed and the
// arrived in batting order, a return with its last team and season.
func TestRevealHopper(t *testing.T) {
	ants, bees := store.TeamRef{ID: "A", Name: "Ants"}, store.TeamRef{ID: "B", Name: "Bees"}
	v := &store.RevealView{PublishedAt: "2026-02-01T12:00:00Z", Hopper: &store.HopperResetView{
		Team: ants, CrownsBefore: 3,
		Departed: []store.HopperDeparture{{PlayerID: "p1", Order: 1, Position: "SS"}},
		Arrived: []store.HopperArrival{
			{PlayerID: "p9", Order: 1, Position: "SS", FromHopper: true, LastTeam: bees, LastSeasonNumber: 3},
			{PlayerID: "p_new", Order: 2, Position: "P"},
		},
	}}
	if ids := RevealPlayerIDs(v); !slices.Equal(ids, []string{"p1", "p9", "p_new"}) {
		t.Errorf("ids %v", ids)
	}
	b, _ := json.Marshal(NewRevealDTO(v, map[string]store.PlayerName{"p9": {ID: "p9", FirstName: "Rex", LastName: "Calloway", Nickname: "The Piston"}}).Hopper)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	keys := func(m map[string]any) string {
		ks := make([]string, 0, len(m))
		for k := range m {
			ks = append(ks, k)
		}
		slices.Sort(ks)
		return strings.Join(ks, ",")
	}
	if got := keys(m); got != "arrived,crownsBefore,departed,team" || m["crownsBefore"].(float64) != 3 {
		t.Errorf("hopper %s", b)
	}
	arr := m["arrived"].([]any)
	back, fresh := arr[0].(map[string]any), arr[1].(map[string]any)
	if got := keys(back); got != "fromHopper,lastSeasonNumber,lastTeam,order,player,position" || back["player"].(map[string]any)["displayName"] != `Rex "The Piston" Calloway` {
		t.Errorf("return %v", back)
	}
	if got := keys(fresh); got != "fromHopper,order,player,position" || fresh["fromHopper"] != false {
		t.Errorf("new player %v", fresh)
	}
	if got := keys(m["departed"].([]any)[0].(map[string]any)); got != "order,player,position" {
		t.Errorf("departed keys %s", got)
	}
	if NewRevealDTO(&store.RevealView{}, nil).Hopper != nil {
		t.Error("hopper without a reset")
	}
}
