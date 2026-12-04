package pitch

import (
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
)

// BatterEff (E24.1): Contact, Power and Eye get the ClutchShift on top of
// Eff; every other attribute is Eff, and a zero shift is Eff.
func TestBatterEff(t *testing.T) {
	v := view(players(), 0, 0)
	for _, a := range domain.AllAttrs() {
		if got := v.BatterEff(a.ID); got != v.Players.Eff("b", a.ID) {
			t.Errorf("no pressure: %s %v", a.Key, got)
		}
	}
	prev := map[domain.AttrID]float64{}
	for clutch := 1; clutch <= 100; clutch++ {
		v.Pressure, v.ClutchShift = true, engine.ClutchShift(float64(clutch), 0.30)
		for _, a := range domain.AllAttrs() {
			got := v.BatterEff(a.ID)
			switch a.ID {
			case domain.Contact, domain.Power, domain.Eye:
				if clutch > 1 && got < prev[a.ID] {
					t.Fatalf("%s fell from %v to %v at Clutch %d", a.Key, prev[a.ID], got, clutch)
				}
				prev[a.ID] = got
			default:
				if got != v.Players.Eff("b", a.ID) {
					t.Fatalf("%s moved with Clutch: %v", a.Key, got)
				}
			}
		}
	}
	// A Clutch modifier of +10 moves the shift by 10 × clutchK (3.0 at 0.30).
	if d := engine.ClutchShift(70, 0.30) - engine.ClutchShift(60, 0.30); !near(d, 3.0) {
		t.Errorf("+10 Clutch moved the shift by %v", d)
	}
	// The worked example: effective Clutch 83 gives +9.9.
	if s := engine.ClutchShift(83, 0.30); !near(s, 9.9) {
		t.Errorf("shift %v, want 9.9", s)
	}
}

// What the resolver feeds the shift into moves the right way: contact on a
// swing up, chases (swings outside the zone) down.
func TestClutchShiftDirections(t *testing.T) {
	c := constants().Pitch
	for shift := -15.0; shift < 15; shift++ {
		eye, eye2 := 50+shift, 50+shift+1
		if SwingProb(c, false, eye2, 50, 50, 1, 1, 0.5) > SwingProb(c, false, eye, 50, 50, 1, 1, 0.5) {
			t.Fatalf("more Eye chased more at shift %v", shift)
		}
		con, con2 := 50+shift, 50+shift+1
		if ContactProb(c, true, con2, 50, 50, 50, 0) < ContactProb(c, true, con, 50, 50, 50, 0) {
			t.Fatalf("more Contact made less contact at shift %v", shift)
		}
	}
}
