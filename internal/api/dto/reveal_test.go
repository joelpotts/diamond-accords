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
