package teamabilities_test

import (
	"slices"
	"testing"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/teamabilities"
)

func grudgeGrants(gs []teamabilities.Grant) []teamabilities.Grant {
	var out []teamabilities.Grant
	for _, g := range gs {
		if g.AbilityID == teamabilities.GrudgeID {
			out = append(out, g)
		}
	}
	return out
}

// The awarder: one Grudge for the runner-up against the champion, none
// without a distinct champion.
func TestGrudgeAward(t *testing.T) {
	gs := grudgeGrants(teamabilities.Award(teamabilities.AwardInput{Closed: 1, Champion: "C", RunnerUp: "R", Last: "L"}, 7))
	if len(gs) != 1 || gs[0].TeamID != "R" || gs[0].Params["against"] != "C" || gs[0].Source != "runner_up" {
		t.Fatalf("grants %+v", gs)
	}
	for _, in := range []teamabilities.AwardInput{{RunnerUp: "R"}, {Champion: "C"}, {Champion: "R", RunnerUp: "R"}} {
		if gs := grudgeGrants(teamabilities.Award(in, 7)); len(gs) != 0 {
			t.Errorf("%+v: grants %+v", in, gs)
		}
	}
	if m, ok := teamabilities.Lookup("grudge"); !ok || m.NarrationKey != "team_ability.grudge.active" || m.Importance != 2 || m.Family != "Grudge" {
		t.Errorf("meta %+v", m)
	}
}

// R's games against C (home and away) get team:grudge:R; R's other games
// and C's games against anyone else don't.
func TestGrudgePlan(t *testing.T) {
	grants := []teamabilities.Grant{{AbilityID: "grudge", TeamID: "R", Params: map[string]any{"against": "C"}, Source: "runner_up"}}
	for _, tt := range []struct {
		away, home domain.TeamID
		side       int // -1: no hook
	}{{"C", "R", 1}, {"R", "C", 0}, {"R", "X", -1}, {"X", "R", -1}, {"C", "X", -1}, {"X", "C", -1}} {
		specs, err := teamabilities.Plan(grants, tt.away, tt.home)
		if err != nil {
			t.Fatal(err)
		}
		if tt.side < 0 {
			if len(specs) != 0 {
				t.Errorf("%s at %s: %+v", tt.away, tt.home, specs)
			}
			continue
		}
		if len(specs) != 1 || specs[0].ID != "team:grudge:R" || specs[0].Params["side"] != tt.side {
			t.Errorf("%s at %s: %+v", tt.away, tt.home, specs)
		}
	}
}

// effProbe wraps the pitch model and records, per pitch, how far the
// engine's modifier table moves the batter's Contact and Clutch and the
// pitcher's Composure from their base values, by the batting side.
type effProbe struct {
	engine.PitchResolver
	seen *[2]map[string]map[float64]int // batting side -> attr -> delta -> pitches
}

func (p effProbe) ResolvePitch(v engine.PitchView, s engine.Streams) engine.PitchOutcome {
	side := 0
	if v.Half == events.Bottom {
		side = 1
	}
	note := func(attr string, id domain.PlayerID, a domain.AttrID) {
		base := float64(v.Players.Player(id).Attrs.Get(a))
		if p.seen[side][attr] == nil {
			p.seen[side][attr] = map[float64]int{}
		}
		p.seen[side][attr][v.Players.Eff(id, a)-base]++
	}
	note("batter Contact", v.BatterID, domain.Contact)
	note("batter Clutch", v.BatterID, domain.Clutch)
	note("pitcher Composure", v.PitcherID, domain.Composure)
	return p.PitchResolver.ResolvePitch(v, s)
}

// In R's games against C, R's batters read Contact and Clutch +6 and R's
// pitcher Composure +6 on every pitch, nobody on C does, the events those
// modifiers changed carry team_active:grudge, and the announcement comes
// before the first inning_start with the grudge narration key. After C is
// Hoppered (new players, same team ID) it all still applies.
func TestGrudgeInGames(t *testing.T) {
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c.Form.MaxSD = 0 // the probe compares with the setup's values: no daily form (E24.3)
	for _, tt := range []struct {
		name     string
		hoppered bool
	}{{"champion as it was", false}, {"champion Hoppered", true}} {
		t.Run(tt.name, func(t *testing.T) {
			for seed := uint64(1); seed <= 10; seed++ {
				s := enginetest.RandomSetup(seed, c, enginetest.WithMode(gen.ModeAllAverage))
				if tt.hoppered { // a new roster under the champion's team ID
					other := enginetest.RandomSetup(seed+1000, c, enginetest.WithMode(gen.ModeAllAverage))
					team := s.Away.Team
					s.Away = other.Away
					s.Away.Team = team
				}
				champ, runnerUp := s.Away.Team.ID, s.Home.Team.ID
				hs, err := teamabilities.BuildHooks([]teamabilities.Grant{{AbilityID: "grudge", TeamID: runnerUp,
					Params: map[string]any{"against": string(champ)}, Source: "runner_up"}}, champ, runnerUp)
				if err != nil || len(hs) != 1 {
					t.Fatalf("hooks %v %v", hs, err)
				}
				s.Hooks = append(s.Hooks, hs...)
				seen := [2]map[string]map[float64]int{{}, {}}
				s.Pitch = effProbe{PitchResolver: s.Pitch, seen: &seen}
				evs := enginetest.RunGame(t, s)

				// Home (R) batting: its batters +6; away (C) pitching: 0.
				// Away batting: C's batters 0; R's pitcher +6.
				for side, want := range [2]map[string]float64{
					{"batter Contact": 0, "batter Clutch": 0, "pitcher Composure": 6},
					{"batter Contact": 6, "batter Clutch": 6, "pitcher Composure": 0},
				} {
					for attr, d := range want {
						if got := seen[side][attr]; len(got) != 1 || got[d] == 0 {
							t.Fatalf("seed %d, batting side %d: %s moved by %v, want %v on every pitch", seed, side, attr, got, d)
						}
					}
				}

				tagged, announced := 0, false
				for _, ev := range evs {
					if slices.Contains(ev.Tags, "team_active:grudge") {
						tagged++
					}
					if ev.Type == events.TypeInningStart && !announced {
						t.Fatalf("seed %d: first inning_start before the announcement", seed)
					}
					if cu, ok := ev.Payload.(events.Custom); ok && cu.Subtype == "team_ability_active" {
						announced = true
						fx, _ := cu.Fields["effects"].([]any)
						if cu.NarrationKey != "team_ability.grudge.active" || cu.Fields["teamId"] != string(runnerUp) || ev.Importance != 2 || len(fx) != 3 {
							t.Errorf("seed %d: announcement %+v", seed, cu)
						}
					}
				}
				if !announced || tagged == 0 {
					t.Fatalf("seed %d: announced %v, %d events tagged team_active:grudge", seed, announced, tagged)
				}
			}
		})
	}
}
