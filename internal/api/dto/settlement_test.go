package dto

import (
	"encoding/json"
	"testing"

	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
	"baseball-sim/internal/teamabilities"
)

// A Settlement's Reveal entry (E21.2): the Injunction's grant shows with
// it, and a plaintiff the Hopper takes shows the skip and no item.
func TestRevealSettlement(t *testing.T) {
	teams := map[string]store.TeamRef{"A": {ID: "A", City: "Gulp City", Name: "Snackhawks"}, "B": {ID: "B", City: "Helios", Name: "Blackout"}}
	params := func(extra map[string]any) map[string]any {
		p := map[string]any{offseason.ParamStakes: "the good stapler", offseason.ParamDefendant: "B"}
		for k, v := range extra {
			p[k] = v
		}
		return p
	}
	v := &store.RevealView{TeamsByID: teams, Items: map[string]store.ItemName{"injunction": {Name: "Injunction", Description: "Calmer."}},
		Teams: []store.RevealTeamView{
			{Team: teams["A"], Settlement: []offseason.Change{{Source: offseason.SourceSettlement, Kind: offseason.ChangeTeamAbility, TeamID: "A",
				ItemID: "injunction", Targets: offseason.Targets{Team: "B", Ability: "test_reveal_injunction", Params: params(map[string]any{"against": "B"})}}},
				TeamAbilities: []teamabilities.Grant{{AbilityID: "test_reveal_injunction", TeamID: "A", Source: "settlement", Params: map[string]any{"against": "B"}}}},
			{Team: teams["B"], Hoppered: true, Settlement: []offseason.Change{{Source: offseason.SourceSettlement, Kind: offseason.ChangeSettlementSkipped,
				TeamID: "B", Targets: offseason.Targets{Team: "A", Params: map[string]any{offseason.ParamStakes: "the parking space", offseason.ParamDefendant: "A", offseason.ParamReason: "hopper"}}}}},
		}}
	out := NewRevealDTO(v, nil)
	got, _ := json.Marshal(out.Teams[0].Settlement)
	want := `{"stakes":"the good stapler","defendant":{"id":"B","abbrev":"","city":"Helios","name":"Blackout","colors":["",""]},"itemId":"injunction","name":"Injunction","description":"Calmer.","changes":[],"teamAbility":{"id":"test_reveal_injunction","family":"Grudge","name":"test_reveal_injunction","description":"Against the Helios Blackout."}}`
	if string(got) != want {
		t.Errorf("injunction settlement\n got %s\nwant %s", got, want)
	}
	if out.Teams[0].TeamAbility != nil {
		t.Errorf("the Injunction also shows as the team's ability: %+v", out.Teams[0].TeamAbility)
	}
	got, _ = json.Marshal(out.Teams[1].Settlement)
	want = `{"stakes":"the parking space","defendant":{"id":"A","abbrev":"","city":"Gulp City","name":"Snackhawks","colors":["",""]},"skipped":"hopper","changes":[]}`
	if string(got) != want {
		t.Errorf("skipped settlement\n got %s\nwant %s", got, want)
	}
}
