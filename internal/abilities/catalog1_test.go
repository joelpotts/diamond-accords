package abilities_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/narration"
)

// The first catalog batch (E9.6): twelve data abilities.
var (
	catalog1 = []string{"code_of_honor", "high_voltage", "home_cooking", "hydraulic_swing", "overclocked", "pack_mentality",
		"seventh_heaven", "sewer_rat", "showboat", "sugar_rush", "third_eye", "two_way_threat"}
	// announce policy of each: once_per_game, always, or none.
	catalog1Announce = map[string]string{
		"hydraulic_swing": "once_per_game", "third_eye": "once_per_game", "sewer_rat": "once_per_game",
		"high_voltage": "once_per_game", "overclocked": "once_per_game",
		"two_way_threat": "none", "home_cooking": "none",
		"showboat": "always", "pack_mentality": "always", "code_of_honor": "always", "sugar_rush": "always", "seventh_heaven": "always",
	}
)

func TestCatalog1Load(t *testing.T) {
	c := repoCatalog(t)
	r := starters(t)
	all := c.IDs()
	for _, id := range catalog1 {
		if !slices.Contains(all, id) {
			t.Errorf("%s isn't loaded", id)
			continue
		}
		info, ok := r.Info(id)
		if !ok || info.Polarity != "positive" {
			t.Errorf("%s: %+v", id, info)
		}
	}
	if n := len(onlyStarters(all)) + len(catalog1) + len(scaledIDs) + len(scaledBatch1); len(all) != n {
		t.Errorf("%d data abilities, want %d (starters, the batch, E24.4's scaled four and E24.5's twelve)", len(all), n)
	}
	// Narration: at least 3 lines for each key that announces.
	lib, _, err := narration.Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range catalog1 {
		key := "ability." + id + ".trigger"
		n := 0
		for _, e := range lib.Entries(key) {
			n += len(e.Lines)
		}
		switch {
		case catalog1Announce[id] == "none" && n > 0:
			t.Errorf("%s doesn't announce but has %d lines", id, n)
		case catalog1Announce[id] != "none" && n < 3:
			t.Errorf("%s: %d lines, want at least 3", key, n)
		}
	}
}

// Who may draw what: Two-Way Threat is held by pitchers only; the other
// batter abilities go to both, the pitcher ones to pitchers.
func TestCatalog1Drawable(t *testing.T) {
	r := starters(t)
	pitchers, position := r.Drawable(abilities.DrawPitcher), r.Drawable(abilities.DrawPosition)
	for _, id := range catalog1 {
		inP, inPos := slices.Contains(pitchers, id), slices.Contains(position, id)
		switch id {
		case "two_way_threat", "high_voltage", "overclocked":
			if !inP || inPos {
				t.Errorf("%s: pitchers %v, position players %v", id, inP, inPos)
			}
		default:
			if !inP || !inPos {
				t.Errorf("%s: pitchers %v, position players %v", id, inP, inPos)
			}
		}
	}
}

// bat is the state with the away team batting in the given spot.
func batting(f func(s *state.GameState)) state.GameState {
	s := scene()
	f(&s)
	return s
}

func TestCatalog1Scenarios(t *testing.T) {
	r := starters(t)
	pa, bp := hooks.PhasePlateAppearanceStart, hooks.PhaseBeforePitch
	// a1 (pitcher) bats first for away; h1 pitches.
	type step struct {
		name  string
		phase hooks.Phase
		state state.GameState
		want  []want // nil: nothing happens
	}
	pl := func(attr string, amt float64, d mods.Duration) want { return want{mods.Player("a1"), attr, amt, d} }
	hp := func(attr string, amt float64, d mods.Duration) want { return want{mods.Player("h1"), attr, amt, d} }
	runnersOn := func(n int) func(s *state.GameState) {
		return func(s *state.GameState) {
			for i := range n {
				s.Bases[i] = runner(domain.PlayerID("a" + string(rune('5'+i))))
			}
		}
	}
	cases := []struct {
		id    string
		owner domain.PlayerID
		pos   step
		neg   []step
	}{
		{"hydraulic_swing", "a1", step{"0-0", bp, scene(), []want{pl("Power", 12, mods.ThisPitch)}}, []step{
			{"1-0", bp, batting(func(s *state.GameState) { s.Balls = 1 }), nil},
			{"0-1", bp, batting(func(s *state.GameState) { s.Strikes = 1 }), nil},
			{"wrong phase", pa, scene(), nil},
		}},
		{"third_eye", "a1", step{"2-1", bp, batting(func(s *state.GameState) { s.Balls, s.Strikes = 2, 1 }), []want{pl("Eye", 12, mods.ThisPitch)}}, []step{
			{"1-1", bp, batting(func(s *state.GameState) { s.Balls, s.Strikes = 1, 1 }), nil},
			{"0-2", bp, batting(func(s *state.GameState) { s.Strikes = 2 }), nil},
		}},
		{"sewer_rat", "a1", step{"0-2", bp, batting(func(s *state.GameState) { s.Strikes = 2 }), []want{pl("AvoidK", 12, mods.ThisPitch), pl("Contact", 5, mods.ThisPitch)}}, []step{
			{"0-1", bp, batting(func(s *state.GameState) { s.Strikes = 1 }), nil},
			{"3-1", bp, batting(func(s *state.GameState) { s.Balls, s.Strikes = 3, 1 }), nil},
		}},
		{"showboat", "a1", step{"one on", pa, batting(runnersOn(1)), []want{pl("Power", 8, mods.ThisPA)}}, []step{
			{"nobody on", pa, scene(), nil},
			{"not the batter", pa, batting(func(s *state.GameState) { runnersOn(1)(s); s.BatterIdx[state.Away] = 1 }), nil},
		}},
		{"pack_mentality", "a1", step{"two on", pa, batting(runnersOn(2)), []want{pl("Contact", 8, mods.ThisPA), pl("Power", 8, mods.ThisPA)}}, []step{
			{"one on", pa, batting(runnersOn(1)), nil},
			{"nobody on", pa, scene(), nil},
		}},
		{"code_of_honor", "a1", step{"down 3", pa, batting(func(s *state.GameState) { s.Score[state.Home] = 3 }), []want{pl("Contact", 8, mods.ThisPA), pl("Eye", 5, mods.ThisPA)}}, []step{
			{"down 2", pa, batting(func(s *state.GameState) { s.Score[state.Home] = 2 }), nil},
			{"tied", pa, scene(), nil},
			{"ahead by 3", pa, batting(func(s *state.GameState) { s.Score[state.Away] = 3 }), nil},
		}},
		{"two_way_threat", "a1", step{"the pitcher bats", pa, scene(), []want{pl("Contact", 10, mods.ThisPA), pl("Power", 10, mods.ThisPA)}}, []step{
			{"another batter's turn", pa, batting(func(s *state.GameState) { s.BatterIdx[state.Away] = 1 }), nil},
		}},
		{"home_cooking", "h1", step{"at home", pa, batting(func(s *state.GameState) { s.Half = state.Bottom }), []want{hp("Contact", 5, mods.ThisPA)}}, []step{
			{"on the road", pa, scene(), nil},
		}},
		{"sugar_rush", "a1", step{"3rd", pa, batting(func(s *state.GameState) { s.Inning = 3 }), []want{pl("Contact", 10, mods.ThisPA), pl("Speed", 5, mods.ThisPA)}}, []step{
			{"4th", pa, batting(func(s *state.GameState) { s.Inning = 4 }), nil},
		}},
		{"high_voltage", "h1", step{"two outs", bp, batting(func(s *state.GameState) { s.Outs = 2 }), []want{hp("Velocity", 10, mods.ThisPitch)}}, []step{
			{"one out", bp, batting(func(s *state.GameState) { s.Outs = 1 }), nil},
		}},
		{"overclocked", "h1", step{"3rd", bp, batting(func(s *state.GameState) { s.Inning = 3 }), []want{hp("Velocity", 10, mods.ThisPitch), hp("Movement", 5, mods.ThisPitch)}}, []step{
			{"4th", bp, batting(func(s *state.GameState) { s.Inning = 4 }), nil},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			h := hook(t, r, tc.id, tc.owner)
			reqs := call{phase: tc.pos.phase, state: tc.pos.state}.run(t, h)
			checkMods(t, tc.id, reqs, tc.pos.want...)
			key := "ability." + tc.id + ".trigger"
			switch catalog1Announce[tc.id] {
			case "none":
				checkAnnounced(t, tc.id, reqs, 0)
			case "always":
				checkAnnounced(t, tc.id, reqs, 1)
				if a := announcements(reqs); len(a) == 1 && (a[0].NarrationKey != key || a[0].Importance != 1) {
					t.Errorf("announcement %+v", a[0])
				}
				checkAnnounced(t, tc.id+" again", call{phase: tc.pos.phase, state: tc.pos.state}.run(t, h), 1)
			case "once_per_game":
				checkAnnounced(t, tc.id, reqs, 1)
				again := call{phase: tc.pos.phase, state: tc.pos.state}.run(t, h)
				checkMods(t, tc.id, again, tc.pos.want...)
				checkAnnounced(t, tc.id+" again", again, 0)
			}
			for _, n := range tc.neg {
				if reqs := (call{phase: n.phase, state: n.state}).run(t, h); len(reqs) > 0 {
					t.Errorf("%s, %s: %+v", tc.id, n.name, reqs)
				}
			}
		})
	}
}

// Two-Way Threat belongs to the pitcher: a position player who somehow has
// it gets nothing, and a pitcher gets it only when batting.
func TestTwoWayThreatNeedsAPitcher(t *testing.T) {
	r := starters(t)
	h := hook(t, r, "two_way_threat", "a2")
	if reqs := (call{phase: hooks.PhasePlateAppearanceStart, state: batting(func(s *state.GameState) { s.BatterIdx[state.Away] = 1 })}).run(t, h); len(reqs) > 0 {
		t.Errorf("a position player got %+v", reqs)
	}
}

// Seventh Heaven: both effects are requested in the 7th for the batter or
// the pitcher; which one counts is each effect's own condition.
func TestSeventhHeaven(t *testing.T) {
	r := starters(t)
	seventh := func(s *state.GameState) { s.Inning = 7 }
	h := hook(t, r, "seventh_heaven", "a1")
	reqs := call{phase: hooks.PhasePlateAppearanceStart, state: batting(seventh)}.run(t, h)
	checkMods(t, "seventh_heaven", reqs, want{mods.Player("a1"), "Contact", 8, mods.ThisPA}, want{mods.Player("a1"), "Control", 8, mods.ThisPA})
	for _, in := range []int{6, 8} {
		if reqs := (call{phase: hooks.PhasePlateAppearanceStart, state: batting(func(s *state.GameState) { s.Inning = in })}).run(t, h); len(reqs) > 0 {
			t.Errorf("inning %d: %+v", in, reqs)
		}
	}
	// Neither batting nor pitching: nothing.
	if reqs := (call{phase: hooks.PhasePlateAppearanceStart, state: batting(func(s *state.GameState) { seventh(s); s.BatterIdx[state.Away] = 1 })}).run(t, hook(t, r, "seventh_heaven", "a5")); len(reqs) > 0 {
		t.Errorf("a bystander got %+v", reqs)
	}
}

// ---------------------------------------------------------------- in games

// allCatalog gives every starter and every batch-1 ability to one player a
// side, like allNine: position players rotate with the seed, the pitcher
// takes the pitcher-only ones and Seventh Heaven (so both its halves count).
func allCatalog(t testing.TB, r *abilities.Registry, seed uint64, debug bool) (engine.Setup, map[string][]domain.PlayerID, []string) {
	t.Helper()
	ids := slices.Concat(starterIDs, catalog1)
	s := enginetest.RandomSetup(seed, constants(t))
	s.Rules.DebugModifiers = debug
	position := r.Drawable(abilities.DrawPosition)
	owners := map[string][]domain.PlayerID{}
	for _, ts := range []*engine.TeamSnapshot{&s.Away, &s.Home} {
		var fielders []domain.PlayerID
		for _, slot := range ts.Lineup() {
			if slot.Position != domain.PosP {
				fielders = append(fielders, slot.PlayerID)
			}
		}
		k := 0
		for _, id := range ids {
			owner := ts.Pitcher()
			if slices.Contains(position, id) && id != "seventh_heaven" {
				owner = fielders[(int(seed)+k)%len(fielders)]
				k++
			}
			*ts = withAbility(*ts, owner, id)
			owners[id] = append(owners[id], owner)
		}
	}
	hs, err := r.BuildRoster(s.Away, s.Home)
	if err != nil {
		t.Fatal(err)
	}
	s.Hooks = hs
	return s, owners, ids
}

// Over 1,000 games every ability of the batch changes some rolls, none
// announces more than 6 times a game per owner on average, those that
// announce once do, and Two-Way Threat only counts in its owner's own plate
// appearances.
func TestCatalog1InGames(t *testing.T) {
	if testing.Short() {
		t.Skip("1,000 games")
	}
	r := starters(t)
	const games = 1000
	announced, active := map[string]int{}, map[string]int{}
	for seed := uint64(1); seed <= games; seed++ {
		s, owners, _ := allCatalog(t, r, seed, true)
		once := map[string]int{}
		for _, ev := range enginetest.RunGame(t, s) {
			for _, tag := range ev.Tags {
				if id, ok := strings.CutPrefix(tag, "ability_active:"); ok {
					active[id]++
				}
			}
			if ev.Debug != nil {
				for _, m := range ev.Debug.Modifiers {
					switch m.Source {
					case "ability:two_way_threat":
						if !slices.Contains(owners["two_way_threat"], ev.State.BatterID) {
							t.Fatalf("seed %d, event %d: two_way_threat counted for %s", seed, ev.Seq, ev.State.BatterID)
						}
					case "ability:seventh_heaven":
						if ev.State.Inning != 7 {
							t.Fatalf("seed %d: seventh_heaven in the %d, event %d %s %+v", seed, ev.State.Inning, ev.Seq, ev.Type, ev.State)
						}
						batter := slices.Contains(owners["seventh_heaven"], ev.State.BatterID)
						pitcher := slices.Contains(owners["seventh_heaven"], ev.State.PitcherID)
						if m.Attr == "Contact" && !batter || m.Attr == "Control" && !pitcher {
							t.Fatalf("seed %d, event %d: seventh_heaven %s with batter %s, pitcher %s", seed, ev.Seq, m.Attr, ev.State.BatterID, ev.State.PitcherID)
						}
					}
				}
			}
			c, ok := ev.Payload.(events.Custom)
			if !ok || c.Subtype != "ability_triggered" {
				continue
			}
			at, err := events.ParseAbilityTriggered(c)
			if err != nil {
				t.Fatal(err)
			}
			announced[at.AbilityID]++
			if catalog1Announce[at.AbilityID] == "once_per_game" {
				once[at.AbilityID+":"+string(at.PlayerID)]++
			}
			if catalog1Announce[at.AbilityID] == "none" {
				t.Fatalf("seed %d: %s announced", seed, at.AbilityID)
			}
		}
		for key, n := range once {
			if n > 1 {
				t.Fatalf("seed %d: %s announced %d times", seed, key, n)
			}
		}
	}
	for _, id := range catalog1 {
		if active[id] == 0 {
			t.Errorf("%s never changed a roll in %d games", id, games)
		}
		rate := float64(announced[id]) / (2 * games)
		if rate > 6 {
			t.Errorf("%s: %.2f announcements per owner per game, want at most 6", id, rate)
		}
		t.Logf("%-16s %5.2f announcements, %7.2f active events per owner per game", id, rate, float64(active[id])/(2*games))
	}
}

// A game with all 21 abilities is byte-identical across runs.
func TestCatalog1Determinism(t *testing.T) {
	r := starters(t)
	n := 100
	if testing.Short() {
		n = 10
	}
	for seed := uint64(1); seed <= uint64(n); seed++ {
		a, _, _ := allCatalog(t, r, seed, false)
		b, _, _ := allCatalog(t, r, seed, false)
		if enginetest.Hash(enginetest.RunGame(t, a)) != enginetest.Hash(enginetest.RunGame(t, b)) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
	}
}

// Generated leagues with the whole pool: Two-Way Threat only on pitchers,
// the batch is drawn, and the shares of players with abilities are the
// configured ones.
func TestCatalog1Generated(t *testing.T) {
	r := starters(t)
	names, err := gen.LoadNames("../../content/names")
	if err != nil {
		t.Fatal(err)
	}
	cfg := gen.DefaultConfig(names)
	cfg.Abilities.Pool = gen.AbilityPool{
		Position: slices.DeleteFunc(slices.Clone(r.Drawable(abilities.DrawPosition)), notRepo(t)),
		Pitcher:  slices.DeleteFunc(slices.Clone(r.Drawable(abilities.DrawPitcher)), notRepo(t)),
	}
	held := map[string]int{}
	with, total := 0, 0
	for seed := uint64(1); seed <= 40; seed++ {
		gl, err := gen.GenerateLeague(gen.LeagueOptions{Seed: seed, Teams: 30, Leagues: 2, DivisionsPerLeague: 3}, cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range gl.Players {
			total++
			if len(p.Abilities) > 0 {
				with++
			}
			for _, a := range p.Abilities {
				held[a.ID]++
				if a.ID == "two_way_threat" && !p.CanPitch() {
					t.Fatalf("%s holds two_way_threat but can't pitch", p.ID)
				}
			}
		}
	}
	for _, id := range catalog1 {
		if held[id] == 0 {
			t.Errorf("%s is never drawn", id)
		}
	}
	if share := float64(with) / float64(total); share < 0.15 || share > 0.25 {
		t.Errorf("%.3f of players have an ability, want about 0.20", share)
	}
}

// notRepo drops test fixtures (registry_test.go): keeps the repo's data and
// code abilities.
func notRepo(t testing.TB) func(string) bool {
	repo := repoCatalog(t).IDs()
	return func(id string) bool {
		return !slices.Contains(repo, id) && !slices.Contains(starterIDs, id)
	}
}
