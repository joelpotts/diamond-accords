package gear_test

import (
	"maps"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
)

// The story's worked example: Dash "Hot Sauce" Okafor with a Custom bat
// and a Standard visor; then with a Prototype bat; then at the cap.
func TestEquipWorkedExample(t *testing.T) {
	p := domain.Player{ID: "p_1042", FirstName: "Dash", LastName: "Okafor", Nickname: "Hot Sauce",
		Attrs: domain.DefaultAttributes(), Abilities: []domain.AbilityRef{{ID: "clutch_gene"}}}
	p.Attrs.Set(domain.Power, 71)
	p.Attrs.Set(domain.Gap, 48)
	p.Attrs.Set(domain.Eye, 55)
	p.Attrs.Set(domain.Contact, 98)
	before := p.Clone()
	bat := gear.Piece{Serial: "piston-bat-0001", Name: "Hot Sauce's Thunderclap Bat", TypeID: "piston_bat", Slot: gear.SlotBat,
		Rarity: gear.Custom, Bonuses: map[string]int{"Power": 4, "Gap": 2}, Source: "starting"}
	visor := gear.Piece{Serial: "instant-replay-visor-0003", Name: "Instant-Replay Visor #0003", TypeID: "instant_replay_visor",
		Slot: gear.SlotKit, Rarity: gear.Standard, Bonuses: map[string]int{"Eye": 4}, Source: "starting"}
	all := func(string, bool) bool { return true }

	got, inPlay := gear.Equip(p, false, []gear.Piece{visor, bat}, all)
	if got.Attrs.Get(domain.Power) != 75 || got.Attrs.Get(domain.Gap) != 50 || got.Attrs.Get(domain.Eye) != 59 || got.Attrs.Get(domain.Contact) != 98 {
		t.Errorf("attrs Power %d Gap %d Eye %d Contact %d", got.Attrs.Get(domain.Power), got.Attrs.Get(domain.Gap), got.Attrs.Get(domain.Eye), got.Attrs.Get(domain.Contact))
	}
	if len(got.Abilities) != 1 || len(inPlay) != 2 || inPlay[0].Serial != bat.Serial || inPlay[1].Serial != visor.Serial {
		t.Errorf("abilities %v, in play %+v (want slot order)", got.Abilities, inPlay)
	}
	if !slices.Equal(abilityIDs(p), abilityIDs(before)) || p.Attrs != before.Attrs {
		t.Error("Equip changed its argument")
	}

	chain := gear.Piece{Serial: "chain-wrapped-bat-0001", Name: "Chain-Wrapped Bat Pro", TypeID: "chain_wrapped_bat", Slot: gear.SlotBat,
		Rarity: gear.Prototype, Bonuses: map[string]int{"Power": 5}, Ability: "showboat"}
	got, inPlay = gear.Equip(p, false, []gear.Piece{chain}, all)
	if got.Attrs.Get(domain.Power) != 76 || len(got.Abilities) != 2 || got.Abilities[1].ID != "showboat" || inPlay[0].Ability != "showboat" || inPlay[0].DormantAbility != "" {
		t.Errorf("prototype: Power %d, abilities %v, %+v", got.Attrs.Get(domain.Power), got.Abilities, inPlay)
	}
	p.Attrs.Set(domain.Power, 98)
	if got, _ = gear.Equip(p, false, []gear.Piece{chain}, all); got.Attrs.Get(domain.Power) != 100 {
		t.Errorf("Power %d, want 100 (clamped)", got.Attrs.Get(domain.Power))
	}
}

func TestEquipDormantAndDuplicateAbilities(t *testing.T) {
	p := domain.Player{ID: "p_1", Attrs: domain.DefaultAttributes(), Abilities: []domain.AbilityRef{{ID: "showboat"}}}
	proto := func(serial string, slot gear.Slot, ability string) gear.Piece {
		return gear.Piece{Serial: serial, Slot: slot, Rarity: gear.Prototype, Bonuses: map[string]int{"Power": 1}, Ability: ability}
	}
	pieces := []gear.Piece{
		proto("k", gear.SlotKit, "overclocked"), // a pitcher's ability, held by a fielder
		proto("b", gear.SlotBat, "showboat"),    // already native
		proto("g", gear.SlotGlove, "cannon_arm"),
	}
	pitcherOnly := func(id string, pitcher bool) bool { return id != "overclocked" || pitcher }
	got, inPlay := gear.Equip(p, false, pieces, pitcherOnly)
	if ids := abilityIDs(got); !slices.Equal(ids, []string{"showboat", "cannon_arm"}) {
		t.Errorf("abilities %v", ids)
	}
	if inPlay[0].DormantAbility != "showboat" || inPlay[1].Ability != "cannon_arm" || inPlay[2].DormantAbility != "overclocked" {
		t.Errorf("in play %+v", inPlay)
	}
	if got.Attrs.Get(domain.Power) != 53 {
		t.Errorf("bonuses always apply: Power %d", got.Attrs.Get(domain.Power))
	}
	// Two pieces with the same ability: attached once.
	got, inPlay = gear.Equip(domain.Player{ID: "p_2"}, true, []gear.Piece{proto("k", gear.SlotKit, "cannon_arm"), proto("g", gear.SlotGlove, "cannon_arm")}, pitcherOnly)
	if ids := abilityIDs(got); !slices.Equal(ids, []string{"cannon_arm"}) || inPlay[0].Ability != "cannon_arm" || inPlay[1].DormantAbility != "cannon_arm" {
		t.Errorf("duplicate: %v %+v", ids, inPlay)
	}
}

func TestEquipNothing(t *testing.T) {
	p := domain.Player{ID: "p_1", Attrs: domain.DefaultAttributes()}
	got, inPlay := gear.Equip(p, false, nil, nil)
	if inPlay != nil || got.Attrs != p.Attrs || got.Abilities != nil {
		t.Errorf("%+v %+v", got, inPlay)
	}
	b := gear.Piece{Serial: "b", Slot: gear.SlotBat, Bonuses: map[string]int{"Power": 3}}
	_, inPlay = gear.Equip(p, false, []gear.Piece{b}, nil)
	inPlay[0].Bonuses["Power"] = 9
	if !maps.Equal(b.Bonuses, map[string]int{"Power": 3}) {
		t.Error("InPlay shares the piece's bonuses")
	}
}

func abilityIDs(p domain.Player) []string {
	var ids []string
	for _, a := range p.Abilities {
		ids = append(ids, a.ID)
	}
	return ids
}
