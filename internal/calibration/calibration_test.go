package calibration_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"math"
	"os"
	"strings"
	"testing"

	"baseball-sim/internal/calibration"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/stats"
)

var update = flag.Bool("update", false, "rewrite testdata/report.golden.json")

func ev(p events.Payload) events.Event { return events.Event{Type: p.EventType(), Payload: p} }

// pa is a plate appearance by batter: its start, one pitch, the outcome
// and any runs.
func pa(batter domain.PlayerID, outcome events.Payload, runs int) []events.Event {
	out := []events.Event{ev(events.PlateAppearanceStart{BatterID: batter}), ev(events.Pitch{BatterID: batter}), ev(outcome)}
	for range runs {
		out = append(out, ev(events.RunScored{RunnerID: "r"}))
	}
	return out
}

// handful: a single, a home run, a strikeout, a walk, a hit-by-pitch, a
// sacrifice fly and a reached-on-error, in one game.
func handful() []events.Event {
	var evs []events.Event
	evs = append(evs, pa("a", events.Hit{BatterID: "a", Kind: events.Single}, 0)...)
	evs = append(evs, pa("b", events.HomeRun{BatterID: "b", Distance: 400}, 2)...)
	evs = append(evs, pa("a", events.Strikeout{BatterID: "a"}, 0)...)
	evs = append(evs, pa("b", events.Walk{BatterID: "b"}, 0)...)
	evs = append(evs, pa("a", events.HitByPitch{BatterID: "a"}, 0)...)
	evs = append(evs, pa("b", events.Sacrifice{BatterID: "b", Kind: events.SacrificeFly}, 1)...)
	// Reached on an error: on a ball in play (an error between pitches,
	// E2b.5, isn't a plate appearance).
	evs = append(evs, ev(events.PlateAppearanceStart{BatterID: "a"}), ev(events.Pitch{BatterID: "a"}),
		ev(events.BallInPlay{BatterID: "a", Bunt: true}), ev(events.Error{FielderID: "f"}))
	return append(evs, ev(events.GameEnd{}))
}

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-12 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

// The formulas, by hand: 7 PA, 4 AB (single, HR, K, ROE), 2 H, 1 HR,
// 1 BB, 1 HBP, 1 SO, 1 SF, 5 total bases, 3 runs, 7 pitches, 1 error.
func TestFormulas(t *testing.T) {
	var a calibration.Accumulator
	for _, e := range handful() {
		a.Observe(e)
	}
	c := a.Counts
	if c.PA != 7 || c.AB != 4 || c.H != 2 || c.HR != 1 || c.BB != 1 || c.HBP != 1 || c.SO != 1 || c.SF != 1 ||
		c.ROE != 1 || c.Errors != 1 || c.Runs != 3 || c.Pitches != 7 || c.Games != 1 {
		t.Fatalf("counts %+v", c)
	}
	m := a.Metrics()
	near(t, "BA", m[calibration.BA], 2.0/4)
	near(t, "OBP", m[calibration.OBP], 4.0/7) // (2+1+1)/(4+1+1+1)
	near(t, "SLG", m[calibration.SLG], 5.0/4)
	near(t, "K%", m[calibration.KPct], 1.0/7)
	near(t, "BB%", m[calibration.BBPct], 1.0/7)
	near(t, "HR/PA", m[calibration.HRPerPA], 1.0/7)
	near(t, "BABIP", m[calibration.BABIP], 1.0/3) // (2-1)/(4-1-1+1)
	near(t, "runs/team/game", m[calibration.RunsPerTeamGame], 1.5)
	near(t, "pitches/PA", m[calibration.PitchesPerPA], 1)
	near(t, "errors/game", m[calibration.ErrorsPerGame], 1)
	near(t, "pitches/game", m[calibration.PitchesPerGame], 7)

	// Only batter a: single, K, HBP, ROE.
	only := calibration.Accumulator{Batter: "a"}
	for _, e := range handful() {
		only.Observe(e)
	}
	if c := only.Counts; c.PA != 4 || c.AB != 3 || c.H != 1 || c.Pitches != 4 || c.Runs != 0 {
		t.Errorf("batter a: %+v", c)
	}
}

// Merging is exact and order doesn't matter.
func TestMerge(t *testing.T) {
	parts := make([]*calibration.Accumulator, 3)
	for i := range parts {
		parts[i] = &calibration.Accumulator{}
		for j, e := range handful() {
			if j%3 == i || e.Type == events.TypePlateAppearanceStart || e.Type == events.TypeBallInPlay {
				parts[i].Observe(e)
			}
		}
	}
	left, right := &calibration.Accumulator{}, &calibration.Accumulator{}
	left.Merge(parts[0])
	left.Merge(parts[1])
	left.Merge(parts[2])
	bc := &calibration.Accumulator{}
	bc.Merge(parts[1])
	bc.Merge(parts[2])
	right.Merge(bc)
	right.Merge(parts[0])
	if left.Counts != right.Counts {
		t.Errorf("(a+b)+c %+v != a+(b+c) %+v", left.Counts, right.Counts)
	}
	var whole calibration.Accumulator
	for _, e := range handful() {
		whole.Observe(e)
	}
	if left.Counts != whole.Counts {
		t.Errorf("merged %+v, whole %+v", left.Counts, whole.Counts)
	}
}

func repoTargets(t *testing.T) calibration.Targets {
	t.Helper()
	tg, err := calibration.LoadTargets("../../config/calibration.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return tg
}

func target(t *testing.T, tg calibration.Targets, name string) calibration.Target {
	t.Helper()
	for _, x := range append(tg.Metrics, tg.Extremes...) {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("no target %s", name)
	return calibration.Target{}
}

// Point and range targets, the warn and fail bands, and their edges
// (inclusive).
func TestStatusBands(t *testing.T) {
	tg := repoTargets(t)
	cases := []struct {
		name string
		v    float64
		want string
	}{
		{calibration.BA, 0.245, "pass"}, {calibration.BA, 0.250, "pass"}, {calibration.BA, 0.240, "pass"},
		{calibration.BA, 0.2501, "warn"}, {calibration.BA, 0.255, "warn"}, {calibration.BA, 0.235, "warn"},
		{calibration.BA, 0.2551, "fail"}, {calibration.BA, 0.2349, "fail"},
		{calibration.KPct, 0.24, "warn"}, {calibration.KPct, 0.2401, "fail"},
		// A range warns outside itself and fails outside ± tolerance.
		{calibration.RunsPerTeamGame, 4.4, "pass"}, {calibration.RunsPerTeamGame, 4.7, "pass"},
		{calibration.RunsPerTeamGame, 4.75, "warn"}, {calibration.RunsPerTeamGame, 4.9, "warn"},
		{calibration.RunsPerTeamGame, 4.2, "warn"}, {calibration.RunsPerTeamGame, 4.91, "fail"},
		{calibration.RunsPerTeamGame, 4.19, "fail"},
		{calibration.PitchesPerGame, 295, "pass"}, {calibration.PitchesPerGame, 315, "warn"},
		{calibration.PitchesPerGame, 275, "warn"}, {calibration.PitchesPerGame, 274.9, "fail"},
		// One-sided extremes.
		{calibration.Contact90BA, 0.400, "pass"}, {calibration.Contact90BA, 0.300, "pass"},
		{calibration.Contact90BA, 0.295, "warn"}, {calibration.Contact90BA, 0.290, "warn"},
		{calibration.Contact90BA, 0.289, "fail"},
		{calibration.Contact30BA, 0.150, "pass"}, {calibration.Contact30BA, 0.205, "warn"},
		{calibration.Contact30BA, 0.211, "fail"},
		{calibration.BA, math.NaN(), "fail"},
	}
	for _, c := range cases {
		if got := calibration.Status(c.v, target(t, tg, c.name)); got != c.want {
			t.Errorf("%s = %v: %s, want %s", c.name, c.v, got, c.want)
		}
	}
}

// Compare: every metric gets a row; extremes only when measured; one fail
// fails the report; warnings are counted. A missing metric fails.
func TestCompare(t *testing.T) {
	tg := repoTargets(t)
	good := calibration.Metrics{
		calibration.BA: 0.245, calibration.OBP: 0.315, calibration.SLG: 0.405, calibration.KPct: 0.22,
		calibration.BBPct: 0.085, calibration.HRPerPA: 0.03, calibration.BABIP: 0.29, calibration.RunsPerTeamGame: 4.5,
		calibration.PitchesPerPA: 3.9, calibration.ErrorsPerGame: 0.55, calibration.PitchesPerGame: 295,
		calibration.EVMean: 88.5, calibration.GBPct: 0.44, calibration.LDPct: 0.21, calibration.FBPct: 0.26,
		calibration.PUPct: 0.09, calibration.BarrelPct: 0.07, calibration.PullPct: 0.41,
	}
	r := calibration.Compare(good, tg)
	if !r.Pass || r.Warnings != 0 || len(r.Rows) != len(calibration.MetricNames) || len(r.Extremes) != 0 || r.Result() != "PASS" {
		t.Fatalf("good: %+v", r)
	}
	good[calibration.SLG] = 0.415
	good[calibration.Contact90BA], good[calibration.Contact30BA] = 0.295, 0.19
	if r := calibration.Compare(good, tg); !r.Pass || r.Warnings != 2 || len(r.Extremes) != 2 || r.Result() != "PASS (2 warnings)" {
		t.Fatalf("warnings: %+v %s", r, r.Result())
	}
	good[calibration.KPct] = 0.30
	if r := calibration.Compare(good, tg); r.Pass || !strings.HasPrefix(r.Result(), "FAIL") {
		t.Fatalf("a fail passed: %+v", r)
	}
	delete(good, calibration.KPct)
	good[calibration.KPct+"x"] = 0
	if r := calibration.Compare(good, tg); r.Pass {
		t.Fatal("a missing metric passed")
	}
}

func TestParseTargets(t *testing.T) {
	data, err := os.ReadFile("../../config/calibration.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := calibration.ParseTargets(data); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ old, new, want string }{
		"unknown metric":   {"  obp:", "  obpp:", "obpp"},
		"missing metric":   {"  babip:              { target: 0.290, tolerance: 0.010, warn: 0.005 }\n", "", "babip is missing"},
		"target and range": {"target: 0.245,", "target: 0.245, range: [0.2, 0.3],", "want a target or a range"},
		"warn > tolerance": {"warn: 0.005 }", "warn: 0.5 }", "warn"},
		"unknown field":    {"tolerance: 0.010, warn: 0.005 }", "tol: 0.010, warn: 0.005 }", "tol"},
		"one-sided none":   {"{ min: 0.290, warn_min: 0.300 }", "{ warn_min: 0.300 }", "want min or max"},
		"warn outside":     {"warn_max: 0.200", "warn_max: 0.300", "warn band"},
	} {
		y := strings.Replace(string(data), c.old, c.new, 1)
		if y == string(data) {
			t.Fatalf("%s: the replacement didn't apply", name)
		}
		if _, err := calibration.ParseTargets([]byte(y)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want %q)", name, err, c.want)
		}
	}
}

// The JSON report's shape, as CI reads it (testdata/report.golden.json;
// go test -update rewrites it).
func TestJSONGolden(t *testing.T) {
	var a calibration.Accumulator
	for _, e := range handful() {
		a.Observe(e)
	}
	m := a.Metrics()
	m[calibration.Contact90BA], m[calibration.Contact30BA], m[calibration.PowerEVGap] = 0.304, 0.197, 6.5
	r := calibration.Compare(m, repoTargets(t))
	ms, xs := r.JSONRows()
	doc := calibration.JSON{EngineVersion: "0.2.0+0123456789ab", SimConfigHash: "0123456789ab", League: "avg", Games: 1,
		ExtremesGames: 2000, Seed: 1, ElapsedMs: 0, Metrics: ms, Extremes: xs, Counts: a.Counts, Pass: r.Pass}
	got, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	const path = "testdata/report.golden.json"
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("JSON report changed (go test -update to accept):\n%s", got)
	}
}

// Cross-check with the box score (E6.3) over real games: the same plate
// appearances, at-bats, hits and so on.
func TestMatchesBoxScores(t *testing.T) {
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var a calibration.Accumulator
	var box calibration.Counts
	for seed := uint64(1); seed <= 50; seed++ {
		evs := enginetest.RunGame(t, enginetest.RandomSetup(seed, c))
		for _, e := range evs {
			a.Observe(e)
		}
		bs, err := stats.FromEvents(evs)
		if err != nil {
			t.Fatal(err)
		}
		box.Games++
		for side := range 2 {
			box.Runs += int64(bs.Totals[side].R)
			box.Errors += int64(bs.Totals[side].E)
			for _, l := range bs.Batting[side] {
				box.PA += int64(l.PA)
				box.AB += int64(l.AB)
				box.H += int64(l.H)
				box.Doubles += int64(l.D2B)
				box.Triples += int64(l.D3B)
				box.HR += int64(l.HR)
				box.BB += int64(l.BB)
				box.SO += int64(l.SO)
				box.HBP += int64(l.HBP)
				box.SF += int64(l.SF)
				box.SH += int64(l.SH)
				box.SB += int64(l.SB)
				box.CS += int64(l.CS)
			}
		}
	}
	got := a.Counts
	got.Singles, got.ROE, got.Pitches, got.Pickoffs, got.WPPB = 0, 0, 0, 0, 0 // the box score doesn't list these
	got.BIP, got.EVTenths, got.GB, got.LD, got.FB, got.PU, got.Barrels, got.Pulled = 0, 0, 0, 0, 0, 0, 0, 0
	if got != box {
		t.Errorf("accumulator %+v\nbox scores  %+v", got, box)
	}
}

// The Markdown table (E13.3) for the golden JSON report:
// testdata/report.golden.md (go test -update rewrites it).
func TestMarkdownGolden(t *testing.T) {
	b, err := os.ReadFile("testdata/report.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc calibration.JSON
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	doc.Overrides = []string{"pitch.zoneRate.base=0.5"}
	got := []byte(calibration.Markdown(doc))
	const path = "testdata/report.golden.md"
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("Markdown changed (go test -update to accept):\n%s", got)
	}
	// Failures are bold, warnings say WARN, every metric and extreme is there.
	md := string(got)
	for _, want := range []string{"**FAIL**", "| BA | .500 | .245 | ±.010 | **FAIL** |", "| runs/team/game |", "| Contact90 BA | .304 | ≥ .290 | warn < .300 | PASS |",
		"| Contact30 BA | .197 | ≤ .210 | warn > .200 | PASS |", "| Power90-30 EV | 6.50 | ≥ 4.00 | warn < 5.00 | PASS |", "overrides `pitch.zoneRate.base=0.5`"} {
		if !strings.Contains(md, want) {
			t.Errorf("no %q in:\n%s", want, md)
		}
	}
}

// Batted balls: exit velocity, hit types, barrels and pulled balls, with
// a switch hitter batting opposite the pitcher.
func TestBattedBallCounts(t *testing.T) {
	var a calibration.Accumulator
	a.Observe(ev(events.LineupsAnnounced{
		Away: events.TeamLineup{Entries: []events.LineupEntry{{PlayerID: "r", Bats: domain.HandR}, {PlayerID: "s", Bats: domain.HandS}}},
		Home: events.TeamLineup{Entries: []events.LineupEntry{{PlayerID: "p", Throws: domain.HandL}}},
	}))
	for _, b := range []events.BallInPlay{
		{BatterID: "r", PitcherID: "p", ExitVelo: 100.4, Spray: -30, HitType: events.FlyBall, Quality: events.QualityBarrel}, // pulled
		{BatterID: "r", PitcherID: "p", ExitVelo: 80, Spray: 30, HitType: events.GroundBall},                                 // oppo
		{BatterID: "s", PitcherID: "p", ExitVelo: 90, Spray: -20, HitType: events.LineDrive},                                 // bats R vs a lefty: pulled
		{BatterID: "s", PitcherID: "p", ExitVelo: 70, Spray: 5, HitType: events.PopUp},                                       // center
	} {
		a.Observe(ev(b))
	}
	m := a.Metrics()
	near(t, "mean EV", m[calibration.EVMean], (100.4+80+90+70)/4)
	near(t, "GB%", m[calibration.GBPct], 0.25)
	near(t, "barrel%", m[calibration.BarrelPct], 0.25)
	near(t, "pull%", m[calibration.PullPct], 0.5)
	near(t, "PU%", m[calibration.PUPct], 0.25)
}
