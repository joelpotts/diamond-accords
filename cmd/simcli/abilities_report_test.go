package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"baseball-sim/internal/abilities"
	balance "baseball-sim/internal/calibration/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

// reportEnv is the real environment plus the fixture abilities.
func reportEnv(t *testing.T) env {
	t.Helper()
	e, err := loadEnv("../../content", "../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	files, _ := filepath.Glob("../../content/abilities/*.yaml")
	files = append(files, "testdata/ability_fixtures.yaml")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		fsys[filepath.Base(f)] = &fstest.MapFile{Data: b}
	}
	cat, err := abilities.Load(fsys, abilities.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		t.Fatal(err)
	}
	if e.abilities, err = abilities.NewRegistry(cat); err != nil {
		t.Fatal(err)
	}
	e.flavor = nil
	return e
}

func TestFixturesLoad(t *testing.T) {
	e := reportEnv(t)
	for _, id := range []string{"noop_test", "negative_test"} {
		if _, ok := e.abilities.Info(id); !ok {
			t.Errorf("fixture %s not loaded", id)
		}
	}
}

func abReport(t *testing.T, e env, ids []string, n, workers int) balance.Report {
	t.Helper()
	cfg, err := balance.LoadConfig("../../config/ability_balance.yaml")
	if err != nil {
		t.Fatal(err)
	}
	we, err := balance.LoadWE("../../config/win_expectancy.json")
	if err != nil {
		t.Fatal(err)
	}
	r := balance.Report{Mode: balance.ModeAB, EngineVersion: e.version, Config: cfg}
	if err := e.abilityExperiments(context.Background(), &r, ids, n, 1, workers, 8, cfg, we, nil); err != nil {
		t.Fatal(err)
	}
	return r
}

func result(t *testing.T, r balance.Report, id string) balance.AbilityResult {
	t.Helper()
	for _, a := range r.Abilities {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("no result for %s", id)
	return balance.AbilityResult{}
}

// The sanity checks of E13.4: Strikeout Artist strikes batters out, a
// negative ability hurts its holder, an ability that does nothing shows
// nothing.
func TestAbilityReportSanity(t *testing.T) {
	e := reportEnv(t)
	n := 600
	if testing.Short() {
		n = 200
	}
	r := abReport(t, e, []string{"strikeout_artist", "noop_test", "negative_test"}, n, 0)

	t.Run("strikeout artist raises K%", func(t *testing.T) {
		a := result(t, r, "strikeout_artist")
		if a.RateDeltas["k_pct"].Delta <= 0 {
			t.Errorf("K%% delta = %+v, want positive", a.RateDeltas["k_pct"])
		}
		if a.Flag == balance.FlagUnexpectedSign {
			t.Errorf("flagged %s: %s", a.Flag, a.FlagReason)
		}
		if a.ProcsPerGame <= 0 {
			t.Errorf("procs per game = %v", a.ProcsPerGame)
		}
	})
	t.Run("a negative ability hurts its holder", func(t *testing.T) {
		a := result(t, r, "negative_test")
		if a.RateDeltas["ba"].Delta >= 0 || a.RateDeltas["slg"].Delta >= 0 {
			t.Errorf("BA %+v, SLG %+v: want both negative", a.RateDeltas["ba"], a.RateDeltas["slg"])
		}
		if a.WinPctDelta.Delta >= 0 {
			t.Errorf("win%% delta = %+v, want negative", *a.WinPctDelta)
		}
		if a.WPAPerGame >= 0 {
			t.Errorf("WPA per game = %v, want negative", a.WPAPerGame)
		}
		if a.Flag == balance.FlagUnexpectedSign {
			t.Errorf("a negative ability that hurts is flagged %s: %s", a.Flag, a.FlagReason)
		}
	})
	t.Run("a no-op ability shows nothing", func(t *testing.T) {
		a := result(t, r, "noop_test")
		for name, d := range a.RateDeltas {
			if d.Delta != 0 || !d.Contains(0) {
				t.Errorf("%s = %+v, want exactly 0", name, d)
			}
		}
		if !a.WinPctDelta.Contains(0) || !a.RunsPerGameDelta.Contains(0) {
			t.Errorf("win%% %+v, runs %+v: want CIs that include 0", *a.WinPctDelta, *a.RunsPerGameDelta)
		}
		if a.ProcsPerGame < 1 {
			t.Errorf("procs per game = %v: the no-op ability should fire every plate appearance", a.ProcsPerGame)
		}
		if a.WPAPerGame > 0.02 || a.WPAPerGame < -0.02 {
			t.Errorf("WPA per game = %v, want about 0", a.WPAPerGame)
		}
	})
}

// No shipped ability is a negative one, so none may come out as one
// that hurts its holder; and Grudge Holder's curse shows in the cursed
// batters' OPS.
func TestShippedAbilitiesAreBoons(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 2 x 600 games for each of 21 abilities")
	}
	e := reportEnv(t)
	var ids []string
	for _, id := range e.abilities.IDs() {
		if id != "noop_test" && id != "negative_test" {
			ids = append(ids, id)
		}
	}
	r := abReport(t, e, ids, 600, 0)
	for _, a := range r.Abilities {
		if a.Flag == balance.FlagUnexpectedSign {
			t.Errorf("%s: %s (%s)", a.ID, a.Flag, a.FlagReason)
		}
	}
	g := result(t, r, "grudge_holder")
	if d := g.RateDeltas["cursed_ops"]; d.Delta >= 0 {
		t.Errorf("cursed OPS after the curse minus before = %+v, want negative", d)
	}
	if len(r.Abilities) != len(ids) {
		t.Errorf("%d results for %d abilities", len(r.Abilities), len(ids))
	}
}

// The same seed and N give the same report, whatever the workers.
func TestAbilityReportIsDeterministic(t *testing.T) {
	e := reportEnv(t)
	ids := []string{"strikeout_artist", "grudge_holder"}
	a, err := json.Marshal(abReport(t, e, ids, 80, 1))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(abReport(t, e, ids, 80, 5))
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Errorf("1 and 5 workers disagree:\n%s\n%s", a, b)
	}
}

// On real games: the outs the extractor credits the two pitchers add up to
// three per half-inning, a ball hit toward a fielder never converts more
// than it counts, and the win probability changes of all the plate
// appearances add up to the game's whole swing.
func TestExtractOnRealGames(t *testing.T) {
	e := reportEnv(t)
	n := 150
	if testing.Short() {
		n = 40
	}
	we, err := balance.LoadWE("../../config/win_expectancy.json")
	if err != nil {
		t.Fatal(err)
	}
	league, err := e.league(1, 8, "average", false)
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		away, home := matchup(league, i)
		setup, err := e.setup(fmt.Sprintf("x-%d", i), rng.Hash64(7, strconv.Itoa(i)), away, home)
		if err != nil {
			t.Fatal(err)
		}
		var evs []events.Event
		if err := playGame(setup, func(ev events.Event) error { evs = append(evs, ev); return nil }); err != nil {
			t.Fatal(err)
		}
		halves, walkOff := 0, false
		for _, ev := range evs {
			if ev.Type == events.TypeInningEnd {
				halves++
			}
			if p, ok := ev.Payload.(events.GameEnd); ok {
				walkOff = p.WalkOff
			}
		}
		a := balance.Extract(evs, balance.Holder{ID: away.Pitcher()}, "x", nil)
		h := balance.Extract(evs, balance.Holder{ID: home.Pitcher(), Home: true}, "x", nil)
		// A walk-off ends mid-inning, so only complete halves are checked.
		if !walkOff && a.Outs+h.Outs != 3*halves {
			t.Errorf("game %d: pitchers recorded %d + %d outs in %d half-innings", i, a.Outs, h.Outs, halves)
		}
		// Every plate appearance ends in an outcome, except one cut short by
		// the inning's third out on a steal or a pickoff.
		pas, cut := 0, 0
		for _, ev := range evs {
			switch p := ev.Payload.(type) {
			case events.PlateAppearanceStart:
				pas++
			case events.CaughtStealing:
				cut++
			case events.PickoffAttempt:
				if p.Result == events.PickoffOut {
					cut++
				}
			}
		}
		if got := a.Opp.PA + h.Opp.PA; got > pas || pas-got > cut {
			t.Errorf("game %d: %d plate appearances against the two pitchers, %d started, %d runner outs that could end one early", i, got, pas, cut)
		}

		// Tag everything so every plate appearance is active.
		tagged := slices.Clone(evs)
		for j := range tagged {
			tagged[j].Tags = []string{balance.ActiveTag("x")}
		}
		w := balance.Extract(tagged, balance.Holder{ID: home.Pitcher(), Home: true}, "x", we)
		first := we.Lookup(evs[firstPA(evs)].State)
		final := 0.0
		if w.RunsFor > w.RunsAgainst {
			final = 1
		}
		if math.Abs(w.WPA-(final-first)) > 1e-9 {
			t.Errorf("game %d: WPA over every plate appearance = %v, want the swing from %.3f to %v", i, w.WPA, first, final)
		}
	}
}

func firstPA(evs []events.Event) int {
	for i, ev := range evs {
		if ev.Type == events.TypePlateAppearanceStart {
			return i
		}
	}
	return 0
}

func TestHolderFor(t *testing.T) {
	e := reportEnv(t)
	league, err := e.league(1, 2, "average", false)
	if err != nil {
		t.Fatal(err)
	}
	ts := league[0]
	posOf := func(id domain.PlayerID) domain.Position {
		for _, s := range ts.Lineup() {
			if s.PlayerID == id {
				return s.Position
			}
		}
		t.Fatalf("%s isn't in the lineup", id)
		return 0
	}
	if got := holderFor(ts, balance.RolePitcher, domain.PosRF, false); got != ts.Pitcher() {
		t.Errorf("pitcher ability went to %s", got)
	}
	if got := holderFor(ts, balance.RoleBatter, domain.PosRF, true); got != ts.Pitcher() {
		t.Errorf("a pitcher-only batting ability went to %s", got)
	}
	if got := holderFor(ts, balance.RoleFielder, domain.PosRF, false); posOf(got) != domain.PosRF {
		t.Errorf("fielder ability went to a %s", posOf(got))
	}
	if got := holderFor(ts, balance.RoleFielder, domain.PosSS, false); posOf(got) != domain.PosSS {
		t.Errorf("a shortstop's ability went to a %s", posOf(got))
	}
	if got := holderFor(ts, balance.RoleBatter, domain.PosRF, false); posOf(got) == domain.PosP || got != ts.Lineup()[2].PlayerID && posOf(got) != domain.PosP {
		// The third slot unless the pitcher bats there.
		if ts.Lineup()[2].Position != domain.PosP {
			t.Errorf("a batter's ability went to slot %v, not the third", got)
		}
	}
	if got := holderFor(ts, balance.RoleRunner, domain.PosRF, false); ts.Lineup()[0].Position != domain.PosP && got != ts.Lineup()[0].PlayerID {
		t.Errorf("a runner's ability went to %s, not the leadoff man %s", got, ts.Lineup()[0].PlayerID)
	}
}

func TestAbilitiesReportCommand(t *testing.T) {
	testEnv(t)
	dir := t.TempDir()
	we := filepath.Join(dir, "we.json")
	out, stderr, code := simcli(t, "abilities-report", "--build-we", "--we-games", "30", "--we", we, "--workers", "3")
	if code != 0 {
		t.Fatalf("--build-we exit %d: %s", code, stderr)
	}
	if !strings.Contains(out, "win expectancy: 30 games") {
		t.Errorf("--build-we printed %q", out)
	}
	table, err := balance.LoadWE(we)
	if err != nil || table.Games != 30 {
		t.Fatalf("the table: %v, %+v", err, table)
	}

	jsonPath := filepath.Join(dir, "report.json")
	base := []string{"abilities-report", "--games", "20", "--we", we, "--balance", "../../config/ability_balance.yaml", "--workers", "2"}
	out, stderr, code = simcli(t, append(base, "--abilities", "strikeout_artist,human_vacuum", "--json", jsonPath, "--seed", "5")...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"A/B, 20 games per ability", "seed 5", "strikeout_artist", "human_vacuum", "fielder"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	b, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var rep balance.Report
	if err := json.Unmarshal(b, &rep); err != nil {
		t.Fatal(err)
	}
	// The JSON carries what's needed to reproduce and interpret it.
	if rep.EngineVersion == "" || rep.Games != 20 || rep.Seed != 5 || rep.Config.WinPctStrong != 0.03 || rep.WinExpectancy.Games != 30 || rep.WinExpectancy.Stale {
		t.Errorf("report header = %+v", rep)
	}
	if len(rep.Abilities) != 2 || rep.Abilities[0].ID != "strikeout_artist" || rep.Abilities[0].WinPctDelta == nil {
		t.Errorf("abilities = %+v", rep.Abilities)
	}
	if !strings.Contains(string(b), `"thresholds"`) || !strings.Contains(string(b), `"engineVersion"`) {
		t.Error("the JSON lacks the thresholds or the engine version")
	}

	for name, args := range map[string][]string{
		"bad mode":         {"--mode", "nope"},
		"unknown ability":  append(slices.Clone(base[1:]), "--abilities", "no_such_ability"),
		"log without id":   append(slices.Clone(base[1:]), "--mode", "log"),
		"bad games":        {"--games", "0"},
		"missing we":       {"--we", filepath.Join(dir, "nope.json"), "--balance", "../../config/ability_balance.yaml"},
		"missing balance":  append(slices.Clone(base[1:]), "--balance", filepath.Join(dir, "nope.yaml")),
		"missing database": append(slices.Clone(base[1:]), "--mode", "log", "--season", "S1", "--db", filepath.Join(dir, "nope.db")),
	} {
		t.Run(name, func(t *testing.T) {
			_, stderr, code := simcli(t, append([]string{"abilities-report"}, args...)...)
			if code == 0 {
				t.Errorf("exit 0, want a failure (stderr %q)", stderr)
			}
			if stderr == "" {
				t.Error("failed without saying why")
			}
		})
	}
	if _, stderr, _ := simcli(t, "abilities-report", "--we", filepath.Join(dir, "nope.json"), "--balance", "../../config/ability_balance.yaml"); !strings.Contains(stderr, "--build-we") {
		t.Errorf("a missing table should say how to build it: %q", stderr)
	}
}

// --holder-attr takes only the ability-only attributes, in range.
func TestHolderAttrFlag(t *testing.T) {
	f := holderAttrFlag{}
	for _, bad := range []string{"Contact=60", "Stamina", "Stamina=x", "Stamina=0", "Leadership=101"} {
		if err := f.Set(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if err := f.Set("Stamina=90"); err != nil || f.String() != "Stamina=90" {
		t.Errorf("%v %s", err, f)
	}
}
