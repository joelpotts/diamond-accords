package mods_test

import (
	"strings"
	"testing"

	"baseball-sim/internal/engine/mods"
)

// Leadership, Stamina and Durability are read only by abilities, at game
// start (E24.4): a modifier on them would do nothing, so it's an error.
func TestNoModifiersOnAbilityOnlyAttributes(t *testing.T) {
	tb := mods.NewTable(nil, nil, nil)
	for _, attr := range []string{"Leadership", "Stamina", "Durability"} {
		err := tb.Add(mods.Modifier{ID: "x", Target: mods.Target{Who: mods.Player("p1"), Attr: attr}, Op: mods.OpAdd, Amount: 5, Duration: mods.ThisPA}, "o", 1)
		if err == nil || !strings.Contains(err.Error(), attr+" is read only by abilities, at game start (E24.4): a modifier on it would do nothing") {
			t.Errorf("%s: %v", attr, err)
		}
	}
	if err := tb.Add(mods.Modifier{ID: "y", Target: mods.Target{Who: mods.Player("p1"), Attr: "Contact"}, Op: mods.OpAdd, Amount: 5, Duration: mods.ThisPA}, "o", 1); err != nil {
		t.Errorf("Contact: %v", err)
	}
}

// Consistency sets the spread of daily form, drawn once at game start
// (E24.3): a modifier on it is an error.
func TestNoModifiersOnConsistency(t *testing.T) {
	tb := mods.NewTable(nil, nil, nil)
	err := tb.Add(mods.Modifier{ID: "x", Target: mods.Target{Who: mods.Player("p1"), Attr: "Consistency"}, Op: mods.OpAdd, Amount: 5, Duration: mods.ThisGame}, "o", 1)
	if err == nil || !strings.Contains(err.Error(), "Consistency is read once at game start (daily form, E24.3): a modifier on it would do nothing") {
		t.Errorf("Consistency: %v", err)
	}
}
