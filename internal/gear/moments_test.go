package gear_test

import (
	"testing"

	"baseball-sim/internal/gear"
	"baseball-sim/internal/hooks"
)

func TestMomentFor(t *testing.T) {
	cases := []struct {
		bonuses map[string]int
		catcher bool
		want    string
	}{
		{map[string]int{"Power": 4, "Gap": 2}, false, gear.MomentBatHit},
		{map[string]int{"Clutch": 4, "Contact": 2}, false, gear.MomentBatHit},
		{map[string]int{"Eye": 4}, false, gear.MomentEye},
		{map[string]int{"Speed": 4, "BaseRunning": 2}, false, gear.MomentRunning},
		{map[string]int{"Hands": 4, "Reaction": 2}, false, gear.MomentFielding},
		{map[string]int{"Framing": 4}, true, gear.MomentCatching},
		{map[string]int{"Framing": 4}, false, gear.MomentFielding},
		{map[string]int{"Velocity": 3, "Movement": 3}, false, gear.MomentPitching},
		{map[string]int{"Contact": 3, "Power": 3}, false, gear.MomentBatHit}, // tie: Contact first
	}
	for _, c := range cases {
		if got := gear.MomentFor(c.bonuses, c.catcher); got != c.want {
			t.Errorf("%v catcher=%v: %s, want %s", c.bonuses, c.catcher, got, c.want)
		}
	}
	if gear.Ref("Hover-Cleats MK-II", gear.Prototype) != "the Hover-Cleats MK-II" || gear.Ref("Hot Sauce's Thunderclap Bat", gear.Custom) != "Hot Sauce's Thunderclap Bat" {
		t.Error("ref")
	}
	if !gear.IsStolen("the_heist") || !gear.IsStolen("repossession") || !gear.IsStolen("seized_property") || gear.IsStolen("starting") {
		t.Error("stolen sources")
	}
}

// The spec builds a hook; a bad piece is refused.
func TestMomentsSpec(t *testing.T) {
	if _, ok := gear.MomentsSpec(nil); ok {
		t.Error("a spec without pieces")
	}
	piece := gear.MomentPiece{PlayerID: "p_1", Side: "away", Serial: "piston-bat-0001", Name: "Ash's Comet Bat", Ref: "Ash's Comet Bat",
		Rarity: gear.Custom, Slot: gear.SlotBat, Moment: gear.MomentBatHit}
	spec, ok := gear.MomentsSpec([]gear.MomentPiece{piece})
	if !ok || spec.Kind != hooks.KindGear || spec.ID != "gear" || spec.Factory != gear.MomentsFactory || spec.Priority != 200 {
		t.Fatalf("spec %+v", spec)
	}
	m, err := hooks.NewManifest([]hooks.Spec{spec})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hooks.BuildAll(m, hooks.BuildEnv{}); err != nil {
		t.Fatal(err)
	}
	piece.Moment = "dancing"
	bad, _ := gear.MomentsSpec([]gear.MomentPiece{piece})
	m, _ = hooks.NewManifest([]hooks.Spec{bad})
	if _, err := hooks.BuildAll(m, hooks.BuildEnv{}); err == nil {
		t.Error("an unknown moment was accepted")
	}
}
