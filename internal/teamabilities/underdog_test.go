package teamabilities_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	engmods "baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/teamabilities"
)

func underdogGrants(gs []teamabilities.Grant) []teamabilities.Grant {
	var out []teamabilities.Grant
	for _, g := range gs {
		if slices.Contains(teamabilities.UnderdogIDs, g.AbilityID) {
			out = append(out, g)
		}
	}
	return out
}

// Last place gets exactly one Underdog ability, from the awarder's
// stream: the same seed, the same one; over 1,000 seeds each of the four
// 20-30% of the time. No last place, nothing.
func TestUnderdogAward(t *testing.T) {
	in := teamabilities.AwardInput{Closed: 3, Champion: "C", RunnerUp: "R", Last: "L"}
	counts := map[string]int{}
	for seed := range uint64(1000) {
		gs := underdogGrants(teamabilities.Award(in, seed))
		if len(gs) != 1 || gs[0].TeamID != "L" || gs[0].Source != "last_place" || len(gs[0].Params) != 0 {
			t.Fatalf("seed %d: %+v", seed, gs)
		}
		if again := underdogGrants(teamabilities.Award(in, seed)); again[0].AbilityID != gs[0].AbilityID {
			t.Fatalf("seed %d: %s then %s", seed, gs[0].AbilityID, again[0].AbilityID)
		}
		counts[gs[0].AbilityID]++
	}
	for _, id := range teamabilities.UnderdogIDs {
		if n := counts[id]; n < 200 || n > 300 {
			t.Errorf("%s drawn %d times in 1,000", id, n)
		}
	}
	if gs := underdogGrants(teamabilities.Award(teamabilities.AwardInput{Champion: "C"}, 1)); len(gs) != 0 {
		t.Errorf("no last place: %+v", gs)
	}
	for _, id := range teamabilities.UnderdogIDs {
		m, ok := teamabilities.Lookup(id)
		if !ok || m.Family != "Underdog" || m.Announce != teamabilities.AnnounceFirstTrigger || m.AppliesTo != nil || m.NarrationKey != "team_ability."+id+".active" {
			t.Errorf("%s: %+v", id, m)
		}
	}
}

// scripted is a game state: away a1..a9 (a9 pitches), home h1..h9 (h9
// pitches), the away batter a1, at the start of the inning.
func scripted(inning int, half events.Half, away, home int) state.GameState {
	s := state.GameState{Inning: inning, Half: half, Score: [2]int{away, home}}
	for i := range domain.LineupSize {
		s.Lineups[state.Away][i] = domain.PlayerID(fmt.Sprintf("a%d", i+1))
		s.Lineups[state.Home][i] = domain.PlayerID(fmt.Sprintf("h%d", i+1))
	}
	s.Pitcher[state.Away].ID, s.Pitcher[state.Home].ID = "a9", "h9"
	return s
}

// underdogHook builds one Underdog ability for the home team.
func underdogHook(t *testing.T, id string) hooks.Hook {
	t.Helper()
	hs, err := teamabilities.BuildHooks([]teamabilities.Grant{{AbilityID: id, TeamID: "L", Source: "last_place"}}, "X", "L")
	if err != nil || len(hs) != 1 {
		t.Fatalf("%s: %v %v", id, hs, err)
	}
	return hs[0]
}

// Each applies its modifiers only while its condition holds: the
// modifiers from the top of the 1st go into the engine's modifier table,
// read in scripted states. The home team is L.
func TestUnderdogConditions(t *testing.T) {
	type read struct {
		who  domain.PlayerID
		attr domain.AttrID
		want float64 // the change from 50
	}
	tests := []struct {
		id    string
		state state.GameState
		reads []read
	}{
		// Nothing to Lose: batters, down 3 or more.
		{"nothing_to_lose", scripted(4, events.Bottom, 5, 1), []read{{"h1", domain.Eye, 12}, {"h1", domain.Contact, 8}, {"h9", domain.Eye, 0}, {"a1", domain.Eye, 0}}},
		{"nothing_to_lose", scripted(4, events.Bottom, 5, 3), []read{{"h1", domain.Eye, 0}, {"h1", domain.Contact, 0}}},
		{"nothing_to_lose", scripted(4, events.Top, 5, 1), []read{{"h1", domain.Eye, 0}}}, // fielding: nobody bats
		// Rally Caps: batters, the 7th on, trailing.
		{"rally_caps", scripted(7, events.Bottom, 2, 1), []read{{"h1", domain.Contact, 6}, {"h1", domain.Clutch, 10}}},
		{"rally_caps", scripted(6, events.Bottom, 2, 1), []read{{"h1", domain.Contact, 0}, {"h1", domain.Clutch, 0}}},
		{"rally_caps", scripted(9, events.Bottom, 2, 2), []read{{"h1", domain.Contact, 0}}},
		// Scrappy: everyone, trailing.
		{"scrappy", scripted(2, events.Bottom, 1, 0), []read{{"h1", domain.Speed, 12}, {"h5", domain.Stealing, 12}, {"h9", domain.Speed, 12}, {"a1", domain.Speed, 0}}},
		{"scrappy", scripted(2, events.Bottom, 1, 1), []read{{"h1", domain.Speed, 0}, {"h5", domain.Stealing, 0}}},
		// Chip on the Shoulder: the pitcher, trailing.
		{"chip_on_the_shoulder", scripted(3, events.Top, 2, 0), []read{{"h9", domain.Control, 10}, {"h9", domain.Movement, 10}, {"h1", domain.Control, 0}, {"a9", domain.Control, 0}}},
		{"chip_on_the_shoulder", scripted(3, events.Top, 0, 2), []read{{"h9", domain.Control, 0}}},
	}
	for i, tt := range tests {
		t.Run(fmt.Sprintf("%d_%s", i, tt.id), func(t *testing.T) {
			_, ms := modifiersOf(t, underdogHook(t, tt.id))
			st := tt.state
			table := engmods.NewTable(nil, func(actor domain.PlayerID) engmods.CondEnv { return engmods.NewCondEnv(&st, actor) }, nil)
			for j, m := range ms {
				if err := table.Add(m, "team:"+tt.id, int64(j)); err != nil {
					t.Fatal(err)
				}
			}
			for _, r := range tt.reads {
				side := state.Away
				if r.who[0] == 'h' {
					side = state.Home
				}
				if got := table.Attr(engmods.Ref{ID: r.who, Side: side, Slot: -1}, r.attr, 50) - 50; got != r.want {
					t.Errorf("%s %s: %+v, want %+v", r.who, r.attr, got, r.want)
				}
			}
		})
	}
}

// modifiersOf runs a hook at the top of the 1st and returns its
// announcements and modifiers.
func modifiersOf(t *testing.T, h hooks.Hook) ([]hooks.CustomEvent, []engmods.Modifier) {
	t.Helper()
	hc := &hooks.Context{Phase: hooks.PhaseInningStart, State: scripted(1, events.Top, 0, 0)}
	if err := h.Handle(hc); err != nil {
		t.Fatal(err)
	}
	var em []hooks.CustomEvent
	var ms []engmods.Modifier
	for _, r := range hc.Requests() {
		switch r.Kind {
		case hooks.RequestEmit:
			em = append(em, r.Emit)
		case hooks.RequestModifier:
			ms = append(ms, r.Modifier)
		}
	}
	return em, ms
}

// The announcement: not at the start, not while it doesn't hold, once at
// the first BeforePitch where it holds, never again. The worked example
// for Nothing to Lose; Chip on the Shoulder names the pitcher.
func TestUnderdogAnnouncesOnce(t *testing.T) {
	scrappyOn := scripted(5, events.Bottom, 3, 1)
	scrappyOn.Bases[0] = state.RunnerRef{PlayerID: "h2"}
	for _, tt := range []struct {
		id         string
		not, holds state.GameState
		player     string
	}{
		{"nothing_to_lose", scripted(4, events.Bottom, 5, 3), scripted(4, events.Bottom, 5, 1), ""}, // the Sanitron Scrubbers, down 1-5
		{"rally_caps", scripted(6, events.Bottom, 3, 1), scripted(7, events.Bottom, 3, 1), ""},
		{"scrappy", scripted(5, events.Bottom, 3, 1), scrappyOn, ""}, // trailing, but nobody on
		{"chip_on_the_shoulder", scripted(3, events.Bottom, 2, 0), scripted(3, events.Top, 2, 0), "h9"},
	} {
		t.Run(tt.id, func(t *testing.T) {
			h := underdogHook(t, tt.id)
			if em, ms := modifiersOf(t, h); len(em) != 0 || len(ms) != 2 {
				t.Fatalf("at the start: %d announcements, %d modifiers", len(em), len(ms))
			}
			before := func(s state.GameState) []hooks.CustomEvent {
				em, _ := run(t, h, hooks.PhaseBeforePitch, s)
				return em
			}
			if em := before(tt.not); len(em) != 0 {
				t.Fatalf("announced while it doesn't hold: %+v", em)
			}
			em := before(tt.holds)
			if len(em) != 1 || em[0].Subtype != "team_ability_active" || em[0].NarrationKey != "team_ability."+tt.id+".active" ||
				em[0].Payload["trigger"] != "first_trigger" || em[0].Payload["teamId"] != "L" || len(em[0].Payload["effects"].([]any)) != 2 {
				t.Fatalf("announcement %+v", em)
			}
			if p, _ := em[0].Payload["playerId"].(string); p != tt.player {
				t.Errorf("playerId %q, want %q", p, tt.player)
			}
			if em := before(tt.not); len(em) != 0 {
				t.Error("announced after it stopped holding")
			}
			if em := before(tt.holds); len(em) != 0 {
				t.Error("announced twice")
			}
		})
	}
}

// In real games: each ability announces at most once, before a pitch, in a
// state where it holds; and a game where L never trails has exactly the
// same events as without the grant (no announcement).
func TestUnderdogInGames(t *testing.T) {
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	neverTrailed, announced := 0, map[string]int{}
	for _, id := range teamabilities.UnderdogIDs {
		for seed := uint64(1); seed <= 60; seed++ {
			base := enginetest.RandomSetup(seed, c)
			plain := enginetest.RunGame(t, base)
			s := enginetest.RandomSetup(seed, c)
			hs, err := teamabilities.BuildHooks([]teamabilities.Grant{{AbilityID: id, TeamID: s.Home.Team.ID, Source: "last_place"}}, s.Away.Team.ID, s.Home.Team.ID)
			if err != nil {
				t.Fatal(err)
			}
			s.Hooks = append(s.Hooks, hs...)
			evs := enginetest.RunGame(t, s)

			trailed := false
			for _, ev := range plain {
				trailed = trailed || ev.State.Score.Home < ev.State.Score.Away
			}
			n := 0
			for i, ev := range evs {
				cu, ok := ev.Payload.(events.Custom)
				if !ok || cu.Subtype != "team_ability_active" {
					continue
				}
				n++
				if cu.NarrationKey != "team_ability."+id+".active" {
					t.Errorf("%s seed %d: key %s", id, seed, cu.NarrationKey)
				}
				// Before a pitch: the next engine event is a pitch, a
				// pickoff or a steal's pitch, in a state where it holds.
				j := i + 1
				for j < len(evs) && evs[j].Type == events.TypeCustom {
					j++
				}
				if j == len(evs) || (evs[j].Type != events.TypePitch && evs[j].Type != events.TypePickoffAttempt) {
					t.Errorf("%s seed %d: announced before %s", id, seed, evs[j].Type)
				}
				if st := ev.State; st.Score.Home >= st.Score.Away {
					t.Errorf("%s seed %d: announced while not trailing (%+v)", id, seed, st.Score)
				}
			}
			if n > 1 {
				t.Errorf("%s seed %d: announced %d times", id, seed, n)
			}
			announced[id] += n
			if !trailed {
				neverTrailed++
				if !reflect.DeepEqual(plain, evs) {
					t.Errorf("%s seed %d: the home team never trailed, but the events changed", id, seed)
				}
			}
		}
	}
	for _, id := range teamabilities.UnderdogIDs {
		if announced[id] == 0 {
			t.Errorf("%s never announced in 60 games", id)
		}
	}
	if neverTrailed == 0 {
		t.Error("no game where the home team never trailed")
	}
}
