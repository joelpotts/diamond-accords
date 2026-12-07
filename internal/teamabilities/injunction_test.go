package teamabilities_test

import (
	"testing"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/teamabilities"
)

func TestInjunctionMeta(t *testing.T) {
	m, ok := teamabilities.Lookup(teamabilities.InjunctionID)
	if !ok || m.NarrationKey != "team_ability.injunction.active" || m.Family != "Injunction" || m.Announce != teamabilities.AnnouncePregame || m.Importance != 1 {
		t.Errorf("meta %+v", m)
	}
	// Never awarded: only a Settlement grants it.
	if gs := teamabilities.Award(teamabilities.AwardInput{Closed: 1, Champion: "C", RunnerUp: "R", Last: "L"}, 7); len(gs) > 0 {
		for _, g := range gs {
			if g.AbilityID == teamabilities.InjunctionID {
				t.Errorf("awarded %+v", g)
			}
		}
	}
	// Plan: only the plaintiff's games against the defendant.
	grants := []teamabilities.Grant{{AbilityID: "injunction", TeamID: "P", Params: map[string]any{"against": "D"}, Source: "settlement"}}
	for _, tt := range []struct {
		away, home domain.TeamID
		want       int
	}{{"P", "D", 1}, {"D", "P", 1}, {"P", "X", 0}, {"D", "X", 0}} {
		specs, err := teamabilities.Plan(grants, tt.away, tt.home)
		if err != nil || len(specs) != tt.want {
			t.Errorf("%s at %s: %+v %v", tt.away, tt.home, specs, err)
		}
	}
}

// In the plaintiff's games against the defendant, the plaintiff's pitcher
// reads Composure +6 on every pitch and the defendant's 0; nobody's
// Contact or Clutch moves; the announcement comes before the first
// inning_start, about the plaintiff's pitcher.
func TestInjunctionInGames(t *testing.T) {
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c.Form.MaxSD = 0 // the probe compares with the setup's values: no daily form (E24.3)
	for seed := uint64(1); seed <= 10; seed++ {
		s := enginetest.RandomSetup(seed, c, enginetest.WithMode(gen.ModeAllAverage))
		plaintiffSide := int(seed % 2)
		teams := [2]domain.TeamID{s.Away.Team.ID, s.Home.Team.ID}
		plaintiff, def := teams[plaintiffSide], teams[1-plaintiffSide]
		hs, err := teamabilities.BuildHooks([]teamabilities.Grant{{AbilityID: "injunction", TeamID: plaintiff,
			Params: map[string]any{"against": string(def)}, Source: "settlement"}}, teams[0], teams[1])
		if err != nil || len(hs) != 1 {
			t.Fatalf("hooks %v %v", hs, err)
		}
		// Against anyone but the defendant: no hook, so nothing changes.
		if other, err := teamabilities.BuildHooks([]teamabilities.Grant{{AbilityID: "injunction", TeamID: plaintiff,
			Params: map[string]any{"against": string(def)}, Source: "settlement"}}, plaintiff, "T_OTHER"); err != nil || len(other) != 0 {
			t.Fatalf("seed %d: against another team: hooks %v %v", seed, other, err)
		}
		s.Hooks = append(s.Hooks, hs...)
		seen := [2]map[string]map[float64]int{{}, {}}
		s.Pitch = effProbe{PitchResolver: s.Pitch, seen: &seen}
		evs := enginetest.RunGame(t, s)
		pitcher := [2]domain.PlayerID{}
		for i, lineup := range [2][domain.LineupSize]domain.LineupSlot{s.Away.Lineup(), s.Home.Lineup()} {
			for _, sl := range lineup {
				if sl.Position == domain.PosP {
					pitcher[i] = sl.PlayerID
				}
			}
		}
		// The batting side's opponent pitches: the plaintiff pitches when
		// the defendant bats.
		for battingSide := range 2 {
			want := 0.0
			if battingSide != plaintiffSide {
				want = 6
			}
			for attr, d := range map[string]float64{"pitcher Composure": want, "batter Contact": 0, "batter Clutch": 0} {
				if got := seen[battingSide][attr]; len(got) != 1 || got[d] == 0 {
					t.Fatalf("seed %d, batting side %d: %s moved by %v, want %v", seed, battingSide, attr, got, d)
				}
			}
		}
		announced := false
		for _, ev := range evs {
			if ev.Type == events.TypeInningStart && !announced {
				t.Fatalf("seed %d: first inning_start before the announcement", seed)
			}
			if cu, ok := ev.Payload.(events.Custom); ok && cu.Subtype == "team_ability_active" {
				announced = true
				if cu.NarrationKey != "team_ability.injunction.active" || cu.Fields["teamId"] != string(plaintiff) ||
					cu.Fields["playerId"] != string(pitcher[plaintiffSide]) {
					t.Errorf("seed %d: announcement %+v", seed, cu.Fields)
				}
			}
		}
		if !announced {
			t.Fatalf("seed %d: no announcement", seed)
		}
	}
}
