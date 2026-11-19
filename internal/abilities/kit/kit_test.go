package kit_test

import (
	"math/rand/v2"
	"testing"

	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
)

// Proc draws only when the chance is strictly between 0 and 1.
func TestProc(t *testing.T) {
	for _, tc := range []struct {
		p     float64
		draws bool
	}{{0, false}, {-1, false}, {1, false}, {2, false}, {0.5, true}} {
		a, b := rand.New(rand.NewPCG(1, 2)), rand.New(rand.NewPCG(1, 2))
		kit.Proc(&hooks.Context{RNG: a}, tc.p)
		if drew := a.Uint64() != b.Uint64(); drew != tc.draws {
			t.Errorf("p %v: drew %v", tc.p, drew)
		}
	}
	if !kit.Proc(&hooks.Context{}, 1) || kit.Proc(&hooks.Context{}, 0) {
		t.Error("certain outcomes")
	}
}

func TestOwnerIsAndSideOf(t *testing.T) {
	var s state.GameState
	s.Half = state.Top // away bats
	s.Lineups[state.Away][0], s.Lineups[state.Home][0] = "bat", "pit"
	s.Defense[state.Home][domain.PosP] = "pit"
	s.Defense[state.Home][domain.PosSS] = "ss"
	s.Bases[0] = state.RunnerRef{PlayerID: "run"}
	hc := &hooks.Context{State: s, Actors: hooks.Actors{Batter: "bat", Pitcher: "pit"}}
	for _, tc := range []struct {
		owner domain.PlayerID
		role  string
		want  bool
	}{
		{"bat", kit.RoleBatter, true}, {"pit", kit.RoleBatter, false},
		{"pit", kit.RolePitcher, true}, {"bat", kit.RolePitcher, false},
		{"run", kit.RoleRunner, true}, {"bat", kit.RoleRunner, false},
		{"ss", kit.RoleFielder, true}, {"bat", kit.RoleFielder, false},
		{"run", kit.RoleAny, true}, {"ss", kit.RoleAny, false}, {"bat", "coach", false},
	} {
		if got := kit.OwnerIs(hc, tc.owner, tc.role); got != tc.want {
			t.Errorf("OwnerIs(%s, %s) = %v", tc.owner, tc.role, got)
		}
	}
	// With a fielder on the play, only that fielder counts.
	hc.Actors.Fielder = "pit"
	if kit.OwnerIs(hc, "ss", kit.RoleFielder) || !kit.OwnerIs(hc, "pit", kit.RoleFielder) {
		t.Error("fielder of the play")
	}
	if kit.SideOf(hc, "bat") != 0 || kit.SideOf(hc, "pit") != 1 || kit.SideOf(hc, "nobody") != -1 {
		t.Error("SideOf")
	}
}
