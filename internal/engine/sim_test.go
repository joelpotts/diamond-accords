package engine_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/bip"
	"baseball-sim/internal/engine/chaos"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/engine/pitch"
	"baseball-sim/internal/hooks"
)

// realSetup builds a game with the real pitch and ball-in-play models.
// noChaos drops the running game (E2b.5, E2b.6), for tests that measure
// the ball-in-play races alone.
func noChaos(s *engine.Setup) { s.Chaos = nil }

func realSetup(seed uint64, away, home engine.TeamSnapshot, opts ...func(*engine.Setup)) engine.Setup {
	c := engine.TestConstants()
	rules := engine.DefaultRules()
	rules.MaxInnings = 50
	setup := engine.Setup{
		GameID: fmt.Sprintf("sim-%d", seed), Seed: seed, Away: away, Home: home, Rules: rules,
		Version: engine.Version(c), Constants: c,
		Pitch: pitch.NewResolver(c.Pitch).WithBunts(c.Chaos.Bunt), BIP: bip.NewTableResolver(c.BIP).WithBunts(c.Chaos.Bunt),
		Chaos: chaos.NewResolver(c.Chaos),
	}
	for _, o := range opts {
		o(&setup)
	}
	return setup
}

// averageLeague is the calibration league: every player average, neutral
// parks, hands and names random (E1.4 ModeAllAverage).
var averageLeague = sync.OnceValues(func() ([]engine.TeamSnapshot, error) {
	names, err := gen.LoadNames("../../content/names")
	if err != nil {
		return nil, err
	}
	gl, err := gen.GenerateLeague(gen.LeagueOptions{Seed: 1, Teams: 8, Leagues: 1, DivisionsPerLeague: 1,
		Mode: gen.ModeAllAverage, NeutralParks: true}, gen.DefaultConfig(names))
	if err != nil {
		return nil, err
	}
	byID := map[domain.PlayerID]domain.Player{}
	for _, p := range gl.Players {
		byID[p.ID] = p
	}
	var teams []engine.TeamSnapshot
	for _, t := range gl.Teams {
		var ps []domain.Player
		for _, id := range t.Roster {
			ps = append(ps, byID[id])
		}
		ts, err := engine.NewTeamSnapshot(t, ps)
		if err != nil {
			return nil, err
		}
		teams = append(teams, ts)
	}
	return teams, nil
})

// simulate plays n games (round robin over teams) with the invariant
// checker on, and returns the totals.
func simulate(t *testing.T, n int, teams []engine.TeamSnapshot) *enginetest.Stats {
	t.Helper()
	stats := &enginetest.Stats{}
	for i := range n {
		away, home := teams[i%len(teams)], teams[(i+1+i/len(teams))%len(teams)]
		if away.Team.ID == home.Team.ID {
			home = teams[(i+2)%len(teams)]
		}
		setup := realSetup(uint64(i), away, home)
		g, err := engine.New(setup)
		if err != nil {
			t.Fatal(err)
		}
		chk := enginetest.NewChecker(setup)
		for {
			evs, err := g.Next()
			if errors.Is(err, engine.ErrGameOver) {
				break
			}
			if err != nil {
				t.Fatalf("game %d: %v", i, err)
			}
			for _, ev := range evs {
				if err := chk.Check(ev); err != nil {
					t.Fatalf("game %d: %v", i, err)
				}
				stats.Observe(ev)
			}
		}
	}
	return stats
}

// Calibration smoke run: an average league against the §17 targets with
// the tolerances proposed in E2.3 and E2.4. E13.1 runs the full 20k games.
func TestCalibrationSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates 2,000 games")
	}
	teams, err := averageLeague()
	if err != nil {
		t.Fatal(err)
	}
	s := simulate(t, 2000, teams)
	t.Logf("average league:\n%s", s)
	within := func(name string, got, lo, hi float64) {
		if got < lo || got > hi {
			t.Errorf("%s = %.4f, want %.4f..%.4f", name, got, lo, hi)
		}
	}
	within("K%", s.KPct(), 0.20, 0.24)
	within("BB%", s.BBPct(), 0.065, 0.105)
	within("pitches/PA", s.PitchesPerPA(), 3.6, 4.2)
	within("pitches/game", s.PitchesPerGame(), 270, 320)
	within("BA", s.BA(), 0.235, 0.255)
	within("SLG", s.SLG(), 0.385, 0.425)
	within("OBP", s.OBP(), 0.303, 0.327)
	within("HR/PA", s.HRPct(), 0.025, 0.035)
	within("BABIP", s.BABIP(), 0.278, 0.302)
	within("runs/team/game", s.RunsPerTeamGame(), 4.2, 4.9)
	within("errors/game", s.ErrorsPerGame(), 0.40, 0.70)
	within("GIDP rate", s.GIDPRate(), 0.08, 0.14)
}

// withAttr returns a copy of ts where f changes the chosen players.
func withAttr(t *testing.T, ts engine.TeamSnapshot, pick func(domain.LineupSlot) bool, f func(*domain.Player)) engine.TeamSnapshot {
	t.Helper()
	var ps []domain.Player
	for _, slot := range ts.Lineup() {
		p := ts.Players[slot.PlayerID].Clone()
		if pick(slot) {
			f(&p)
		}
		ps = append(ps, p)
	}
	out, err := engine.NewTeamSnapshot(ts.Team, ps)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func everyone(domain.LineupSlot) bool      { return true }
func pitcherOnly(s domain.LineupSlot) bool { return s.Position == domain.PosP }

func set(a domain.AttrID, v int) func(*domain.Player) {
	return func(p *domain.Player) { p.Attrs.Set(a, v) }
}

// awayBatting plays games and totals only the away team's plate
// appearances (top halves): the away lineup against the home pitcher.
func awayBatting(t *testing.T, games int, away, home engine.TeamSnapshot, opts ...func(*engine.Setup)) *enginetest.Stats {
	t.Helper()
	s := &enginetest.Stats{}
	for i := range games {
		g, err := engine.New(realSetup(uint64(1000+i), away, home, opts...))
		if err != nil {
			t.Fatal(err)
		}
		for {
			evs, err := g.Next()
			if errors.Is(err, engine.ErrGameOver) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, ev := range evs {
				if ev.State.Half == events.Top || ev.Type == events.TypeGameEnd {
					s.Observe(ev)
				}
			}
		}
	}
	if s.PA < 5000 {
		t.Fatalf("only %d PA", s.PA)
	}
	return s
}

// Ratings matter: extreme batters and pitchers against average opponents,
// over at least 5,000 PA each.
func TestRatingSpread(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates ~1,000 games")
	}
	teams, err := averageLeague()
	if err != nil {
		t.Fatal(err)
	}
	away, home := teams[0], teams[1]
	const games = 150

	contact90 := awayBatting(t, games, withAttr(t, away, everyone, set(domain.Contact, 90)), home)
	contact30 := awayBatting(t, games, withAttr(t, away, everyone, set(domain.Contact, 30)), home)
	t.Logf("Contact 90: BA %.3f K%% %.1f | Contact 30: BA %.3f K%% %.1f",
		contact90.BA(), 100*contact90.KPct(), contact30.BA(), 100*contact30.KPct())
	if d := contact30.KPct() - contact90.KPct(); d < 0.08 {
		t.Errorf("K%% spread between 30 and 90 Contact = %.1f points, want >= 8", 100*d)
	}
	if contact90.BA() < 0.290 || contact30.BA() > 0.210 {
		t.Errorf("BA: 90 Contact %.3f (want >= .290), 30 Contact %.3f (want <= .210)", contact90.BA(), contact30.BA())
	}

	power90 := awayBatting(t, games, withAttr(t, away, everyone, set(domain.Power, 90)), home)
	power30 := awayBatting(t, games, withAttr(t, away, everyone, set(domain.Power, 30)), home)
	t.Logf("HR/PA: Power 90 %.2f%%, Power 30 %.2f%%", 100*power90.HRPct(), 100*power30.HRPct())
	if power90.HRPct() < 2.5*power30.HRPct() {
		t.Errorf("Power 90 HR/PA %.2f%% isn't 2.5x Power 30's %.2f%%", 100*power90.HRPct(), 100*power30.HRPct())
	}

	control90 := awayBatting(t, games, away, withAttr(t, home, pitcherOnly, set(domain.Control, 90)))
	control30 := awayBatting(t, games, away, withAttr(t, home, pitcherOnly, set(domain.Control, 30)))
	t.Logf("BB%%: vs Control 90 %.1f, vs Control 30 %.1f", 100*control90.BBPct(), 100*control30.BBPct())
	if d := control30.BBPct() - control90.BBPct(); d < 0.04 {
		t.Errorf("BB%% spread between 30 and 90 Control = %.1f points, want >= 4", 100*d)
	}
}

// Same seed and setup, same game, with the real models too.
func TestRealModelsAreDeterministic(t *testing.T) {
	teams, err := averageLeague()
	if err != nil {
		t.Fatal(err)
	}
	run := func(seed uint64) string {
		g, err := engine.New(realSetup(seed, teams[2], teams[5]))
		if err != nil {
			t.Fatal(err)
		}
		var all []events.Event
		for {
			evs, err := g.Next()
			if errors.Is(err, engine.ErrGameOver) {
				break
			}
			all = append(all, evs...)
		}
		b, _ := json.Marshal(all)
		return string(b)
	}
	if first := run(9); first != run(9) {
		t.Fatal("same seed, different games")
	}
	if run(9) == run(10) {
		t.Fatal("different seeds, same game")
	}
}

// homeRuns counts the home runs in games, with the home team's park
// changed by park and the hooks.
func homeRuns(t *testing.T, games int, park func(*domain.Park), hs ...func() hooks.Hook) int {
	t.Helper()
	teams, err := averageLeague()
	if err != nil {
		t.Fatal(err)
	}
	away, home := teams[0], teams[1]
	home.Team = home.Team.Clone()
	park(&home.Team.Park)
	n := 0
	for i := range games {
		s := realSetup(uint64(5000+i), away, home)
		for _, h := range hs { // a new hook each game: adder fires once
			s.Hooks = append(s.Hooks, h())
		}
		for _, ev := range enginetest.RunGame(t, s) {
			if ev.Type == events.TypeHomeRun {
				n++
			}
		}
	}
	return n
}

// The trajectory and the fences decide home runs (E2b.2, physics mode):
// a park with HRFactor 1.2 sees more than one with 0.8, and 20 ft of wind
// carry (a scripted bip.carry_ft modifier, E10.3's path) adds more.
func TestParksAndCarryMoveHomeRuns(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates ~1,200 games")
	}
	const games = 300
	factor := func(f float64) func(*domain.Park) { return func(p *domain.Park) { p.HRFactor = f } }
	hitters, pitchers := homeRuns(t, games, factor(1.2)), homeRuns(t, games, factor(0.8))
	t.Logf("home runs in %d games: HRFactor 1.2 %d, 0.8 %d", games, hitters, pitchers)
	if float64(hitters) < 1.2*float64(pitchers) {
		t.Errorf("HRFactor 1.2: %d home runs, 0.8: %d", hitters, pitchers)
	}
	carry := func(ft float64) func() hooks.Hook {
		return func() hooks.Hook {
			return adder("wind", hooks.PhaseGameStart, func(*hooks.Context) mods.Modifier {
				return mods.Modifier{ID: "wind", Target: mods.Target{Who: mods.All(), Attr: "bip.carry_ft"}, Op: mods.OpAdd,
					Amount: ft, Duration: mods.ThisGame}
			})
		}
	}
	base, windy := homeRuns(t, games, factor(1)), homeRuns(t, games, factor(1), carry(20))
	t.Logf("neutral park: %d home runs, %d with 20 ft of carry", base, windy)
	if float64(windy) < 1.2*float64(base) {
		t.Errorf("20 ft of carry: %d home runs, without: %d", windy, base)
	}
}

func fielders(s domain.LineupSlot) bool { return s.Position != domain.PosP }
func infielders(s domain.LineupSlot) bool {
	return s.Position == domain.Pos1B || s.Position == domain.Pos2B || s.Position == domain.Pos3B || s.Position == domain.PosSS
}

// The fielder race (E2b.3): rangy fielders take hits away, and bad hands
// make errors. Both against average hitters, over at least 10,000 PA.
func TestFieldingSpread(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates ~1,200 games")
	}
	teams, err := averageLeague()
	if err != nil {
		t.Fatal(err)
	}
	away, home := teams[0], teams[1]
	// 300 a side: E24.2's pitching changes left 150 at 1.47x against a
	// true ratio near 1.6 (1.60 over 1,500 games): too few errors to tell.
	const games = 300
	range80 := awayBatting(t, games, away, withAttr(t, home, fielders, set(domain.Range, 80)), noChaos)
	range20 := awayBatting(t, games, away, withAttr(t, home, fielders, set(domain.Range, 20)), noChaos)
	t.Logf("BABIP: against Range 80 %.3f, Range 20 %.3f", range80.BABIP(), range20.BABIP())
	if d := range20.BABIP() - range80.BABIP(); d < 0.015 {
		t.Errorf("BABIP spread between Range 20 and 80 fielders = %.3f, want >= .015", d)
	}
	hands20 := awayBatting(t, games, away, withAttr(t, home, infielders, set(domain.Hands, 20)), noChaos)
	hands80 := awayBatting(t, games, away, withAttr(t, home, infielders, set(domain.Hands, 80)), noChaos)
	t.Logf("errors: Hands-20 infield %d, Hands-80 %d", hands20.Errors, hands80.Errors)
	if float64(hands20.Errors) < 1.5*float64(hands80.Errors) {
		t.Errorf("a Hands-20 infield made %d errors, a Hands-80 one %d: want at least 1.5x", hands20.Errors, hands80.Errors)
	}
}

// Every ball in play names exactly one fielder from the defense (none
// only for a home run), dives
// are 1-4% of balls in play, and a catch or a fielded only follows its
// own ball in play.
func TestFieldingInvariants(t *testing.T) {
	teams, err := averageLeague()
	if err != nil {
		t.Fatal(err)
	}
	bips, dives := 0, 0
	for i := range 300 {
		s := realSetup(uint64(7000+i), teams[i%len(teams)], teams[(i+1)%len(teams)])
		var defense map[domain.PlayerID]bool
		gone := false
		for _, ev := range enginetest.RunGame(t, s) {
			switch p := ev.Payload.(type) {
			case events.InningStart:
				fielding := s.Home
				if p.Half == events.Bottom {
					fielding = s.Away
				}
				defense = map[domain.PlayerID]bool{}
				for _, slot := range fielding.Lineup() {
					defense[slot.PlayerID] = true
				}
			case events.BallInPlay:
				bips++
				gone = p.FielderID == "" // only a home run has nobody on it
				if !gone && !defense[p.FielderID] {
					t.Fatalf("seed %d seq %d: fielder %q isn't in the field", s.Seed, ev.Seq, p.FielderID)
				}
			case events.Hit, events.Out, events.Error, events.Sacrifice:
				if gone {
					t.Fatalf("seed %d seq %d: a %s on a ball with no fielder", s.Seed, ev.Seq, ev.Type)
				}
			case events.HomeRun:
				gone = false
			case events.DivingPlay:
				dives++
				if !defense[p.FielderID] {
					t.Fatalf("seed %d seq %d: diver %q isn't in the field", s.Seed, ev.Seq, p.FielderID)
				}
			case events.Catch:
				if !defense[p.FielderID] {
					t.Fatalf("seed %d seq %d: catcher %q isn't in the field", s.Seed, ev.Seq, p.FielderID)
				}
			}
		}
	}
	if rate := float64(dives) / float64(bips); rate < 0.01 || rate > 0.04 {
		t.Errorf("dives on %.1f%% of balls in play, want 1-4%%", 100*rate)
	}
}

// running is what the away team's runners did against the home defense.
type running struct {
	games, singlesFirst, firstToThird int
	assists, dps, dpChances           int
}

// awayRunning plays games and counts, in the top halves: singles with a
// runner on first and third open, and how often he reached third; the
// home outfield's assists; double plays and their chances.
func awayRunning(t *testing.T, games int, away, home engine.TeamSnapshot) running {
	// The runner race alone: steals would change who's on base.
	t.Helper()
	var r running
	for i := range games {
		var bases events.Bases
		single := false
		for _, ev := range enginetest.RunGame(t, realSetup(uint64(3000+i), away, home, noChaos)) {
			if ev.State.Half != events.Top && ev.Type != events.TypeGameEnd {
				continue
			}
			switch p := ev.Payload.(type) {
			case events.GameEnd:
				r.games++
			case events.PlateAppearanceStart:
				single = false
				if ev.State.Bases[0] != "" && ev.State.Outs < 2 {
					r.dpChances++
				}
			case events.BallInPlay:
				bases = ev.State.Bases
			case events.Hit:
				single = p.Kind == events.Single && bases[0] != "" && bases[2] == ""
				if single {
					r.singlesFirst++
				}
			case events.RunnerAdvance:
				if single && p.RunnerID == bases[0] && p.To == 3 && !p.Out {
					r.firstToThird++
				}
			case events.Throw:
				if p.Assist {
					r.assists++
				}
			case events.Out:
				if p.Kind == events.OutDP {
					r.dps++
				}
			}
		}
	}
	return r
}

func outfielders(s domain.LineupSlot) bool {
	return s.Position == domain.PosLF || s.Position == domain.PosCF || s.Position == domain.PosRF
}

// The runner race (E2b.4): fast, smart runners take the extra base, strong
// arms cut them down, and double plays and assists come at about the real
// rates.
func TestRunningSpread(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates ~1,600 games")
	}
	teams, err := averageLeague()
	if err != nil {
		t.Fatal(err)
	}
	away, home := teams[0], teams[1]
	const games = 400
	both := func(v int) func(*domain.Player) {
		return func(p *domain.Player) { p.Attrs.Set(domain.Speed, v); p.Attrs.Set(domain.BaseRunning, v) }
	}
	fast := awayRunning(t, games, withAttr(t, away, everyone, both(90)), home)
	slow := awayRunning(t, games, withAttr(t, away, everyone, both(30)), home)
	rf, rs := float64(fast.firstToThird)/float64(fast.singlesFirst), float64(slow.firstToThird)/float64(slow.singlesFirst)
	t.Logf("first to third on a single: Speed/BaseRunning 90 %.3f (%d), 30 %.3f (%d)", rf, fast.singlesFirst, rs, slow.singlesFirst)
	if rf < 2*rs {
		t.Errorf("fast runners take third %.3f of the time, slow ones %.3f: want at least 2x", rf, rs)
	}

	cannon := awayRunning(t, games, away, withAttr(t, home, outfielders, set(domain.ArmStrength, 90)))
	noodle := awayRunning(t, games, away, withAttr(t, home, outfielders, set(domain.ArmStrength, 30)))
	rc, rn := float64(cannon.firstToThird)/float64(cannon.singlesFirst), float64(noodle.firstToThird)/float64(noodle.singlesFirst)
	t.Logf("ArmStrength 90 outfield: %d assists, first to third %.3f; 30: %d assists, %.3f", cannon.assists, rc, noodle.assists, rn)
	if float64(cannon.assists) < 1.2*float64(noodle.assists) || rc > rn-0.01 {
		t.Errorf("a strong outfield should throw out more runners and give up fewer extra bases")
	}

	avg := awayRunning(t, games, away, home)
	dp, assists := float64(avg.dps)/float64(avg.games), float64(avg.assists)/float64(avg.games)
	t.Logf("per team-game: %.2f double plays (%.1f%% of chances), %.3f outfield assists", dp, 100*float64(avg.dps)/float64(avg.dpChances), assists)
	if dp < 0.6 || dp > 1.0 || assists < 0.07 || assists > 0.25 {
		t.Errorf("double plays %.2f a team-game (want about 0.7-0.9), outfield assists %.3f (about 0.1-0.2)", dp, assists)
	}
}

// The running game and bunts (E2b.5, E2b.6) at their loose bands, per
// team-game over an average league: chaos, not realism.
func TestChaosRates(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates 1,000 games")
	}
	teams, err := averageLeague()
	if err != nil {
		t.Fatal(err)
	}
	var sb, cs, pickoffs, wppb, buntPitches, bunts, buntHits, buntPops int
	const games = 1000
	for i := range games {
		for _, ev := range enginetest.RunGame(t, realSetup(uint64(9000+i), teams[i%len(teams)], teams[(i+1)%len(teams)])) {
			switch p := ev.Payload.(type) {
			case events.StolenBase:
				sb++
			case events.CaughtStealing:
				cs++
			case events.PickoffAttempt:
				if p.Result == events.PickoffOut {
					pickoffs++
				}
			case events.WildPitch, events.PassedBall:
				wppb++
			case events.Pitch:
				if p.Bunt {
					buntPitches++
				}
			case events.BallInPlay:
				if p.Bunt {
					bunts++
					if p.HitType == events.PopUp {
						buntPops++
					}
				}
			case events.Hit:
				if p.Bunt {
					buntHits++
				}
			}
		}
	}
	tg := float64(2 * games)
	att, succ := float64(sb+cs)/tg, float64(sb)/float64(sb+cs)
	t.Logf("per team-game: %.2f steal attempts (%.0f%% safe), %.3f pickoffs, %.2f WP+PB, %.2f bunt attempts (pitches); bunts in play: %.0f%% hits, %.0f%% popped",
		att, 100*succ, float64(pickoffs)/tg, float64(wppb)/tg, float64(buntPitches)/tg, 100*float64(buntHits)/float64(bunts), 100*float64(buntPops)/float64(bunts))
	within := func(name string, v, lo, hi float64) {
		if v < lo || v > hi {
			t.Errorf("%s %.3f, want %v-%v", name, v, lo, hi)
		}
	}
	within("steal attempts", att, 0.4, 1.2)
	within("steal success", succ, 0.60, 0.85)
	within("pickoffs", float64(pickoffs)/tg, 0.05, 0.15)
	within("WP+PB", float64(wppb)/tg, 0.35, 0.55)
	within("bunt attempts", float64(buntPitches)/tg, 0.3, 1.5)
	within("bunt hits", float64(buntHits)/float64(bunts), 0.10, 0.35)
	within("bunts popped", float64(buntPops)/float64(bunts), 0.05, 0.20)
}
