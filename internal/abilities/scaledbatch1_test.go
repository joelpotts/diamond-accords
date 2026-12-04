package abilities_test

import (
	"os"
	"testing"

	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/narration"
)

// The scaled abilities, batch 1 (E24.5): twelve data abilities.
var scaledBatch1 = []string{"rally_cry", "field_general", "victory_lap", "team_first", "diesel", "bottomless_refill",
	"full_tank", "overtime", "thick_skin", "short_memory", "dust_off", "back_up_again"}

// Each has a polarity, scales with its attribute and has at least 4
// narration lines.
func TestScaledBatch1Load(t *testing.T) {
	r := starters(t)
	lib, _, err := narration.Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range scaledBatch1 {
		info, ok := r.Info(id)
		if !ok || info.Polarity != "positive" {
			t.Errorf("%s: %+v", id, info)
			continue
		}
		if len(r.ScalesWith(id)) != 1 {
			t.Errorf("%s scales with %v", id, r.ScalesWith(id))
		}
		n := 0
		for _, e := range lib.Entries("ability." + id + ".trigger") {
			n += len(e.Lines)
		}
		if n < 4 {
			t.Errorf("%s: %d narration lines, want at least 4", id, n)
		}
	}
}

// at is the scene with the away batter at slot i (0-based) and changes.
func at(slot int, f func(s *state.GameState)) state.GameState {
	s := scene()
	s.BatterIdx[state.Away] = slot
	if f != nil {
		f(&s)
	}
	return s
}

// batch1Case is one ability: its owner, the owner's attribute value, the
// calls that set it up (arming events), the call where it fires with what
// it adds, and calls where it doesn't.
type batch1Case struct {
	id     string
	owner  domain.PlayerID
	scaled kit.Scaled
	setup  []call
	fire   call
	want   []want
	not    []call
}

func batch1Cases() []batch1Case {
	pa, bp, ev := hooks.PhasePlateAppearanceStart, hooks.PhaseBeforePitch, hooks.PhaseOnEvent
	away, home := mods.Side(state.Away), mods.Side(state.Home)
	a3 := func(attr string, amt float64, d mods.Duration) want { return want{mods.Player("a3"), attr, amt, d} }
	h1 := func(attr string, amt float64, d mods.Duration) want { return want{mods.Player("h1"), attr, amt, d} }
	h4 := func(attr string, amt float64, d mods.Duration) want { return want{mods.Player("h4"), attr, amt, d} }
	late := func(s *state.GameState) { s.Inning, s.Score[state.Home] = 7, 1 } // a3's team trails in the 7th
	risp := func(s *state.GameState) { s.Bases[1] = runner("a5") }
	return []batch1Case{
		{id: "rally_cry", owner: "a3", scaled: kit.Scaled{Leadership: 90},
			fire: call{phase: pa, state: at(2, late)}, want: []want{{away, "Contact", 8, mods.ThisInning}},
			not: []call{
				{phase: pa, state: at(2, func(s *state.GameState) { s.Inning = 7 })},                         // tied
				{phase: pa, state: at(2, func(s *state.GameState) { s.Inning, s.Score[state.Home] = 6, 1 })}, // the 6th
				{phase: pa, state: at(3, late)}, // someone else bats
			}},
		{id: "field_general", owner: "h4", scaled: kit.Scaled{Leadership: 90},
			fire: call{phase: bp, state: at(2, risp)}, want: []want{{home, "Control", 8, mods.ThisPitch}},
			not: []call{
				{phase: bp, state: at(2, func(s *state.GameState) { s.Bases[0] = runner("a5") })},      // only on first
				{phase: bp, state: at(2, func(s *state.GameState) { risp(s); s.Half = state.Bottom })}, // batting
			}},
		{id: "victory_lap", owner: "a3", scaled: kit.Scaled{Leadership: 90},
			fire: call{phase: ev, state: at(2, nil), event: events.HomeRun{BatterID: "a3", RBI: 1}}, want: []want{{away, "Power", 4, mods.ThisInning}},
			not: []call{{phase: ev, state: at(3, nil), event: events.HomeRun{BatterID: "a4", RBI: 1}}}},
		{id: "team_first", owner: "a3", scaled: kit.Scaled{Leadership: 50},
			fire: call{phase: pa, state: at(2, func(s *state.GameState) { s.Score[state.Home] = 1 })},
			want: []want{a3("Contact", 4, mods.ThisPA), a3("Clutch", 10, mods.ThisPA), a3("Composure", 8, mods.ThisPA)},
			not: []call{
				{phase: pa, state: at(2, nil)}, // tied
				{phase: pa, state: at(3, func(s *state.GameState) { s.Score[state.Home] = 1 })}, // not at the plate
			}},
		{id: "team_first", owner: "h1", scaled: kit.Scaled{Leadership: 50}, // on the mound
			fire: call{phase: pa, state: at(2, func(s *state.GameState) { s.Score[state.Away] = 1 })},
			want: []want{h1("Contact", 4, mods.ThisPA), h1("Clutch", 10, mods.ThisPA), h1("Composure", 8, mods.ThisPA)},
			not:  []call{{phase: pa, state: at(2, func(s *state.GameState) { s.Score[state.Home] = 1 })}}}, // ahead
		{id: "diesel", owner: "h1", scaled: kit.Scaled{Stamina: 50},
			fire: call{phase: pa, state: at(2, func(s *state.GameState) { s.Inning = 7 })}, want: []want{h1("Velocity", 8, mods.ThisPA)},
			not: []call{
				{phase: pa, state: at(2, func(s *state.GameState) { s.Inning = 6 })},
				{phase: pa, state: at(2, func(s *state.GameState) { s.Inning, s.Half = 7, state.Bottom })}, // h1 bats
			}},
		{id: "bottomless_refill", owner: "a3", scaled: kit.Scaled{Stamina: 50},
			fire: call{phase: bp, state: at(2, func(s *state.GameState) { s.Strikes = 2 })}, want: []want{a3("Contact", 8, mods.ThisPitch)},
			not: []call{
				{phase: bp, state: at(2, func(s *state.GameState) { s.Strikes = 1 })},
				{phase: bp, state: at(3, func(s *state.GameState) { s.Strikes = 2 })},
			}},
		{id: "full_tank", owner: "a3", scaled: kit.Scaled{Stamina: 50},
			fire: call{phase: pa, state: at(3, func(s *state.GameState) { s.Bases[0] = runner("a3") })},
			want: []want{a3("Speed", 10, mods.ThisPA), a3("BaseRunning", 5, mods.ThisPA)},
			not:  []call{{phase: pa, state: at(3, nil)}}}, // not on base
		{id: "overtime", owner: "a3", scaled: kit.Scaled{Stamina: 50},
			fire: call{phase: pa, state: at(2, func(s *state.GameState) { s.Inning = 10 })},
			want: []want{a3("Contact", 8, mods.ThisPA), a3("Control", 8, mods.ThisPA)},
			not:  []call{{phase: pa, state: at(2, func(s *state.GameState) { s.Inning = 9 })}}},
		{id: "thick_skin", owner: "h1", scaled: kit.Scaled{Durability: 50},
			setup: []call{{phase: ev, state: at(2, nil), event: events.HomeRun{BatterID: "a3", RBI: 1}}},
			fire:  call{phase: pa, state: at(3, nil)}, want: []want{h1("Movement", 8, mods.ThisPA), h1("Control", 4, mods.ThisPA)},
			not: []call{{phase: pa, state: at(3, nil)}}}, // not armed (or fired: disarmed)
		{id: "short_memory", owner: "h4", scaled: kit.Scaled{Durability: 50},
			fire: call{phase: ev, state: at(2, nil), event: events.Error{FielderID: "h4"}, fielder: "h4"},
			want: []want{h4("Hands", 10, mods.ThisInning), h4("Reaction", 5, mods.ThisInning)},
			not:  []call{{phase: ev, state: at(2, nil), event: events.Error{FielderID: "h5"}, fielder: "h5"}}},
		{id: "dust_off", owner: "a3", scaled: kit.Scaled{Durability: 50},
			setup: []call{{phase: ev, state: at(2, nil), event: events.Out{BatterID: "a3", Kind: events.OutDP, OutsOnPlay: 2}}},
			fire:  call{phase: pa, state: at(2, nil)}, want: []want{a3("Power", 8, mods.ThisPA), a3("Contact", 4, mods.ThisPA)},
			not: []call{{phase: pa, state: at(2, nil)}}},
		{id: "back_up_again", owner: "a3", scaled: kit.Scaled{Durability: 50},
			setup: []call{{phase: ev, state: at(2, nil), event: events.HitByPitch{BatterID: "a3", PitcherID: "h1"}}},
			fire:  call{phase: pa, state: at(2, nil)}, want: []want{a3("Contact", 10, mods.ThisPA)},
			not: []call{{phase: pa, state: at(2, nil)}}},
	}
}

// Each fires in its situation with the amounts its attribute gives, and
// not outside it (negatives run on a fresh copy; for the armed ones, a
// fresh copy is unarmed).
func TestScaledBatch1Scenarios(t *testing.T) {
	r := starters(t)
	for _, tc := range batch1Cases() {
		t.Run(tc.id+"_"+string(tc.owner), func(t *testing.T) {
			h := scaledHook(t, r, tc.id, tc.owner, tc.scaled)
			for _, c := range tc.setup {
				c.run(t, h)
			}
			checkMods(t, tc.id, tc.fire.run(t, h), tc.want...)
			for i, c := range tc.not {
				fresh := scaledHook(t, r, tc.id, tc.owner, tc.scaled)
				if reqs := c.run(t, fresh); len(reqs) > 0 {
					t.Errorf("negative %d: %+v", i, reqs)
				}
			}
		})
	}
	// The armed ones arm only on the owner's event.
	for _, tc := range []struct {
		id    string
		owner domain.PlayerID
		arm   call
	}{
		{"thick_skin", "h1", call{phase: hooks.PhaseOnEvent, state: at(2, func(s *state.GameState) { s.Half = state.Bottom }), event: events.HomeRun{BatterID: "h3", RBI: 1}}}, // off a1
		{"dust_off", "a3", call{phase: hooks.PhaseOnEvent, state: at(2, nil), event: events.Out{BatterID: "a3", Kind: events.OutGround, OutsOnPlay: 1}}},                       // not a DP
		{"dust_off", "a3", call{phase: hooks.PhaseOnEvent, state: at(3, nil), event: events.Out{BatterID: "a4", Kind: events.OutDP, OutsOnPlay: 2}}},                           // someone else's
		{"back_up_again", "a3", call{phase: hooks.PhaseOnEvent, state: at(3, nil), event: events.HitByPitch{BatterID: "a4", PitcherID: "h1"}}},                                 // someone else hit
	} {
		h := scaledHook(t, r, tc.id, tc.owner, kit.Scaled{Durability: 100})
		tc.arm.run(t, h)
		next := at(2, nil)
		if tc.owner == "h1" {
			next = at(3, nil)
		}
		if reqs := (call{phase: hooks.PhasePlateAppearanceStart, state: next}).run(t, h); len(reqs) > 0 {
			t.Errorf("%s armed by %T: %+v", tc.id, tc.arm.event, reqs)
		}
	}
}

// The amounts scale: Leadership 10, 50 and 90.
func TestScaledBatch1Amounts(t *testing.T) {
	r := starters(t)
	cases := map[string]batch1Case{}
	for _, tc := range batch1Cases() {
		if _, ok := cases[tc.id]; !ok {
			cases[tc.id] = tc
		}
	}
	for id, want := range map[string][3]float64{"rally_cry": {3, 3, 8}, "field_general": {2, 2, 8}, "victory_lap": {2, 2, 4}} {
		tc := cases[id]
		for i, lead := range []int{10, 50, 90} {
			h := scaledHook(t, r, id, tc.owner, kit.Scaled{Leadership: lead})
			reqs := tc.fire.run(t, h)
			if len(reqs) == 0 || reqs[0].Modifier.Amount != want[i] {
				t.Errorf("%s at Leadership %d: %+v, want +%v", id, lead, reqs, want[i])
			}
		}
	}
}

// Each limit holds: with the owner's attribute at 10, 50 and 90, the
// ability fires exactly limit_from's count (Rally Cry once) out of 15
// chances, re-armed before each for the armed ones.
func TestScaledBatch1Limits(t *testing.T) {
	r := starters(t)
	limits := map[string][3]int{
		"rally_cry": {1, 1, 1}, "team_first": {2, 2, 4}, "diesel": {1, 2, 3}, "bottomless_refill": {2, 5, 9},
		"full_tank": {1, 2, 4}, "overtime": {1, 2, 4}, "thick_skin": {1, 2, 3}, "short_memory": {1, 1, 2},
		"dust_off": {1, 2, 3}, "back_up_again": {1, 2, 3},
	}
	seen := map[string]bool{}
	for _, tc := range batch1Cases() {
		want, ok := limits[tc.id]
		if !ok || seen[tc.id] {
			continue
		}
		seen[tc.id] = true
		for i, v := range []int{10, 50, 90} {
			h := scaledHook(t, r, tc.id, tc.owner, kit.Scaled{Leadership: v, Stamina: v, Durability: v})
			fires := 0
			for range 15 {
				for _, c := range tc.setup {
					c.run(t, h)
				}
				for _, q := range tc.fire.run(t, h) {
					if q.Kind == hooks.RequestModifier {
						fires++
						break
					}
				}
			}
			if fires != want[i] {
				t.Errorf("%s at %d: %d fires in 15 chances, want %d", tc.id, v, fires, want[i])
			}
		}
	}
	if len(seen) != len(limits) {
		t.Errorf("checked %d limits, want %d", len(seen), len(limits))
	}
}
