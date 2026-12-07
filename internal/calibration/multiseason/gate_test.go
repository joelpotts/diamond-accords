package multiseason

import (
	"flag"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func repoGate(t *testing.T) Gate {
	t.Helper()
	g, err := LoadGate("../../../config/multiseason.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// The repo's gate loads; unknown keys and bad values are rejected, every
// problem named.
func TestParseGate(t *testing.T) {
	g := repoGate(t)
	if g.Window != 5 || g.Drift["runs_per_team_game"] != (Threshold{Warn: 0.35}) || g.Firing.NoEffectShare.MinDrawn != 10 || g.Caps != LevelFail {
		t.Errorf("gate %+v", g)
	}
	b, err := os.ReadFile("../../../config/multiseason.yaml")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, tc := range []struct {
		name, from, to string
		want           []string
	}{
		{"unknown key", "window: 5", "window: 5\nwindoww: 3", []string{"windoww"}},
		{"bad window", "window: 5", "window: 0", []string{"window (0)"}},
		{"unknown metric", "  ba:                 { warn: 0.010 }", "  bogus: { warn: 0.010 }", []string{"drift.bogus: unknown metric"}},
		{"warn above fail", "{ warn: 0.35 }", "{ fail: 0.20, warn: 0.35 }", []string{"drift.runs_per_team_game: warn 0.35, fail 0.2"}},
		{"no warn", "{ warn: 0.35 }", "{ fail: 0.56 }", []string{"drift.runs_per_team_game: warn 0, fail 0.56"}},
		{"bounds", "{ min: 3.5, max: 6.5 }", "{ min: 6.5, max: 3.5 }", []string{"bounds.runs_per_team_game"}},
		{"ratio", "{ failRatio: 1.35, warnRatio: 1.15 }", "{ failRatio: 1.35, warnRatio: 0.9 }", []string{"spread.win_pct_sd"}},
		{"gap", "{ failIncrease: 10, warnIncrease: 6 }", "{ failIncrease: 5, warnIncrease: 6 }", []string{"spread.quality_gap"}},
		{"resets", "{ fail: 10, warn: 7 }", "{ fail: 3, warn: 7 }", []string{"hopper.maxResets: warn 7, fail 3"}},
		{"share", "{ fail: 0.50, warn: 0.25, minDrawn: 10 }", "{ fail: 1.5, warn: 0.25, minDrawn: 0 }", []string{"firing.noEffectShare: warn", "minDrawn (0)"}},
		{"level", "neverDrawn: warn", "neverDrawn: loud", []string{`firing.neverDrawn ("loud")`}},
		{"caps", "caps: fail ", "caps: warn ", []string{`caps ("warn")`}},
		{"two problems", "window: 5", "window: -1\nfiring_typo: 1", []string{"firing_typo"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(src, tc.from) {
				t.Fatalf("the gate file lacks %q", tc.from)
			}
			_, err := ParseGate([]byte(strings.Replace(src, tc.from, tc.to, 1)))
			if err == nil {
				t.Fatal("accepted")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error lacks %q:\n%v", w, err)
				}
			}
		})
	}
	// Every problem at once, not just the first.
	_, err = ParseGate([]byte(strings.NewReplacer("window: 5", "window: 0", "caps: fail ", "caps: warn ").Replace(src)))
	if err == nil || !strings.Contains(err.Error(), "window (0)") || !strings.Contains(err.Error(), `caps ("warn")`) {
		t.Errorf("both problems: %v", err)
	}
}

// fixture is a 10-season run whose numbers are flat: every rule passes.
func fixture() *Report {
	r := &Report{EngineVersion: "0.0.0+abc", LeagueFile: "league.yaml", LeagueHash: "0123456789abcdef", Seed: 7, Seasons: 10,
		Offseason: true, Teams: 4, Workers: 2, ElapsedMs: 1500,
		References: []Reference{{Metric: "runs_per_team_game", Lo: 4.4, Hi: 4.7}, {Metric: "ba", Lo: 0.245, Hi: 0.245}},
		Items: []ItemFiring{
			{ID: "big_bat", Candidate: 30, Drawn: 12, Applied: 12, NoEffect: 2},
			{ID: "small_glove", Candidate: 20, Drawn: 9, Applied: 6, NoEffect: 9}, // under minDrawn: not judged
		},
		Categories:    []Count{{ID: "most_runs", N: 10}},
		Gear:          []GearFiring{{Type: "piston-bat", Standard: 3, Custom: 1}},
		GearMoves:     []Count{{ID: "made", N: 4}},
		TeamAbilities: []TeamAbilityFiring{{ID: "grudge", SeasonsHeld: 9, GamesActive: 60, Triggers: 300, Announced: 60, Silent: []string{}, Inactive: []string{}}},
		Settlements:   []Count{{ID: "damages_awarded", N: 3}},
		CapViolations: []string{},
		Raises: []Raise{{Group: "Hitting", Batters: 120, Pitchers: 4}, {Group: "Running", Batters: 30}, {Group: "Fielding", Batters: 25},
			{Group: "Pitching", Batters: 2, Pitchers: 18}, {Group: "General", Batters: 10, Pitchers: 1}},
	}
	for i := range 10 {
		s := Season{Number: i + 1, Games: 6, Offense: map[string]float64{}, Champion: "a", ChampionW: 4, ChampionL: 2,
			Crowns: map[string]int{"a": 1, "b": 0}, WinPctSD: 0.10, QualitySD: 2, QualityGap: 6, QualityBest: 52, QualityWorst: 46, LostFound: 1}
		for _, m := range OffenseMetrics {
			s.Offense[m] = 0.3
		}
		s.Offense["runs_per_team_game"] = 4.5
		s.BatHitting, s.BatFielding, s.Pitching = 50+0.2*float64(i), 50, 48+0.1*float64(i)
		r.PerSeason = append(r.PerSeason, s)
	}
	return r
}

// resetIn marks a Hopper reset in each season index.
func resetIn(seasons ...int) func(*Report) {
	return func(r *Report) {
		for _, i := range seasons {
			r.PerSeason[i].HopperTeam = "a"
		}
	}
}

func statusOf(r *Report, rule, subject string) string {
	for _, row := range r.Gate {
		if row.Rule == rule && row.Subject == subject {
			return row.Status
		}
	}
	return ""
}

// Each rule just inside and just outside its thresholds (the repo's gate:
// window 5 over 10 seasons).
func TestEvaluate(t *testing.T) {
	g := repoGate(t)
	r := fixture()
	Evaluate(r, g)
	if !r.Pass || r.Verdict != StatusPass {
		t.Fatalf("flat run: %s\n%+v", r.Verdict, r.Gate)
	}

	lastWindow := func(f func(*Season)) func(*Report) {
		return func(r *Report) {
			for i := 5; i < 10; i++ {
				f(&r.PerSeason[i])
			}
		}
	}
	for _, tc := range []struct {
		name, rule, subject, want string
		edit                      func(*Report)
	}{
		{"drift on the warn line", "drift", "runs_per_team_game", StatusPass, lastWindow(func(s *Season) { s.Offense["runs_per_team_game"] += 0.35 })},
		{"drift past warn", "drift", "runs_per_team_game", StatusWarn, lastWindow(func(s *Season) { s.Offense["runs_per_team_game"] += 0.36 })},
		// drift is warn only in the repo's gate: any size is a warning
		{"big drift is a warning", "drift", "runs_per_team_game", StatusWarn, lastWindow(func(s *Season) { s.Offense["runs_per_team_game"] -= 0.9 })},
		{"k% drift", "drift", "k_pct", StatusWarn, lastWindow(func(s *Season) { s.Offense["k_pct"] += 0.026 })},
		// one 6.5 season moves its window's mean by 0.4: a drift warning
		{"bounds inside", "bounds", "runs_per_team_game", StatusPass, func(r *Report) { r.PerSeason[3].Offense["runs_per_team_game"] = 6.5 }},
		{"bounds outside", "bounds", "runs_per_team_game", StatusFail, func(r *Report) { r.PerSeason[3].Offense["runs_per_team_game"] = 3.49 }},
		{"win% SD warn", "spread", "win_pct_sd", StatusWarn, lastWindow(func(s *Season) { s.WinPctSD = 0.116 })},
		{"win% SD on warn", "spread", "win_pct_sd", StatusPass, lastWindow(func(s *Season) { s.WinPctSD = 0.115 })},
		{"win% SD fail", "spread", "win_pct_sd", StatusFail, lastWindow(func(s *Season) { s.WinPctSD = 0.136 })},
		{"quality SD fail", "spread", "quality_sd", StatusFail, lastWindow(func(s *Season) { s.QualitySD = 3.01 })},
		{"quality SD warn", "spread", "quality_sd", StatusWarn, lastWindow(func(s *Season) { s.QualitySD = 2.6 })},
		{"gap on warn", "spread", "quality_gap", StatusPass, lastWindow(func(s *Season) { s.QualityGap = 12 })},
		{"gap warn", "spread", "quality_gap", StatusWarn, lastWindow(func(s *Season) { s.QualityGap = 12.1 })},
		{"gap fail", "spread", "quality_gap", StatusFail, lastWindow(func(s *Season) { s.QualityGap = 16.1 })},
		// 10 seasons: warn above 3.5, fail above 5 resets.
		{"three resets", "hopper", "resets", StatusPass, resetIn(1, 4, 7)},
		{"four resets", "hopper", "resets", StatusWarn, resetIn(1, 3, 5, 7)},
		{"five resets", "hopper", "resets", StatusWarn, resetIn(0, 2, 4, 6, 8)},
		{"six resets", "hopper", "resets", StatusFail, resetIn(0, 2, 4, 5, 6, 8)},
		{"no-effect share warn", "firing", "item big_bat", StatusWarn, func(r *Report) { r.Items[0].NoEffect = 4 }},
		{"no-effect share on fail", "firing", "item big_bat", StatusWarn, func(r *Report) { r.Items[0].NoEffect = 6 }},
		{"no-effect share fail", "firing", "item big_bat", StatusFail, func(r *Report) { r.Items[0].NoEffect = 7 }},
		{"never drawn", "firing", "item small_glove", StatusWarn, func(r *Report) { r.Items[1].Drawn = 0 }},
		{"category never drawn", "firing", "category most_runs", StatusWarn, func(r *Report) { r.Categories[0].N = 0 }},
		{"silent team ability", "firing", "team ability grudge", StatusFail, func(r *Report) { r.TeamAbilities[0].Silent = []string{"season 3 b"} }},
		{"cap violation", "caps", "caps", StatusFail, func(r *Report) { r.CapViolations = []string{"season 2: player p1: power raised 60 -> 76"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fixture()
			tc.edit(r)
			Evaluate(r, g)
			got := statusOf(r, tc.rule, tc.subject)
			if tc.want == StatusPass && got == "" && tc.rule == "firing" {
				got = StatusPass // firing rows are written only when they trip
			}
			if got != tc.want {
				t.Errorf("%s %s: %q, want %q\n%+v", tc.rule, tc.subject, got, tc.want, r.Gate)
			}
			verdict := tc.want
			if tc.name == "bounds inside" {
				verdict = StatusWarn // see above
			}
			if r.Verdict != verdict || r.Pass != (verdict != StatusFail) {
				t.Errorf("verdict %s pass %v, want %s", r.Verdict, r.Pass, verdict)
			}
			for _, row := range r.Gate {
				if row.Status != StatusPass && row.Detail == "" {
					t.Errorf("row without detail: %+v", row)
				}
			}
		})
	}
}

// A drift metric with a fail threshold fails past it, in either
// direction, and only warns on the line; the detail names the threshold.
// Without one (the repo's gate) the detail says the fail is off.
func TestEvaluateDriftFail(t *testing.T) {
	g := repoGate(t)
	g.Drift = map[string]Threshold{"runs_per_team_game": {Warn: 0.35, Fail: 0.56}}
	for _, tc := range []struct {
		delta float64
		want  string
	}{{0.56, StatusWarn}, {0.57, StatusFail}, {-0.57, StatusFail}} {
		r := fixture()
		for i := 5; i < 10; i++ {
			r.PerSeason[i].Offense["runs_per_team_game"] += tc.delta
		}
		Evaluate(r, g)
		if got := statusOf(r, "drift", "runs_per_team_game"); got != tc.want {
			t.Errorf("drift %+.2f: %q, want %q", tc.delta, got, tc.want)
		}
	}
	r := fixture()
	r.PerSeason[9].Offense["runs_per_team_game"] += 5
	Evaluate(r, repoGate(t))
	for _, row := range r.Gate {
		if row.Rule == "drift" && row.Subject == "runs_per_team_game" && !strings.Contains(row.Detail, "fail off") {
			t.Errorf("detail %q", row.Detail)
		}
	}
}

// The as-played change is season 1 against the last min(5, n/2) seasons;
// a report from before E22.3 (no as-played means, no raises) renders with
// "-" columns and no Raises section.
func TestAsPlayed(t *testing.T) {
	first, last, w, ok := fixture().AsPlayed()
	if !ok || w != 5 || first != [3]float64{50, 50, 48} || math.Abs(last[0]-51.4) > 1e-9 || last[1] != 50 || math.Abs(last[2]-48.7) > 1e-9 {
		t.Errorf("AsPlayed: %v %v %d %v", first, last, w, ok)
	}
	if out := fixture().Text(); !strings.Contains(out, "\nRaises\n") ||
		!strings.Contains(out, "as played, pitchers' pitching: season 1 48.00, last 5 48.70 (+0.70)") {
		t.Errorf("text:\n%s", out)
	}

	old := fixture()
	old.Raises = nil
	for i := range old.PerSeason {
		old.PerSeason[i].BatHitting, old.PerSeason[i].BatFielding, old.PerSeason[i].Pitching = 0, 0, 0
	}
	if _, _, _, ok := old.AsPlayed(); ok {
		t.Error("AsPlayed on an old report")
	}
	if out := old.Text(); strings.Contains(out, "\nRaises\n") || !strings.Contains(out, "  -  ") {
		t.Errorf("old report:\n%s", out)
	}
	if md := Markdown(*old); strings.Contains(md, "| raises |") || !strings.Contains(md, " | - | - | - | ") {
		t.Errorf("old markdown:\n%s", md)
	}
}

// The minimum-resets warning only applies to runs of 20 seasons or more;
// a one-season run skips drift and spread; the baseline skips firing.
func TestEvaluateRunLength(t *testing.T) {
	g := repoGate(t)
	r := fixture()
	for len(r.PerSeason) < 20 {
		s := r.PerSeason[0]
		s.Number = len(r.PerSeason) + 1
		r.PerSeason = append(r.PerSeason, s)
	}
	Evaluate(r, g)
	if st := statusOf(r, "hopper", "min resets"); st != StatusWarn || r.Verdict != StatusWarn {
		t.Errorf("no reset in 20 seasons: %q, verdict %s", st, r.Verdict)
	}

	r = fixture()
	r.PerSeason = r.PerSeason[:1]
	Evaluate(r, g)
	if statusOf(r, "drift", "ba") != StatusSkip || statusOf(r, "spread", "quality_gap") != StatusSkip || statusOf(r, "hopper", "min resets") != "" || !r.Pass {
		t.Errorf("one season: %+v", r.Gate)
	}

	r = fixture()
	r.Offseason = false
	r.Items[0].NoEffect = 12
	Evaluate(r, g)
	for _, row := range r.Gate {
		if row.Rule == "firing" {
			t.Errorf("the baseline judged firing: %+v", row)
		}
	}
}

// The text and Markdown renderers (golden files; -update rewrites them).
func TestRender(t *testing.T) {
	r := fixture()
	r.PerSeason[4].HopperTeam, r.PerSeason[4].Returns = "a", 2
	r.Items[0].NoEffect = 7
	Evaluate(r, repoGate(t))
	for name, got := range map[string]string{"report.golden.txt": r.Text(), "report.golden.md": Markdown(*r)} {
		path := filepath.Join("testdata", name)
		if *update {
			if err := os.MkdirAll("testdata", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (run with -update)", err)
		}
		if got != string(want) {
			t.Errorf("%s differs (run with -update to accept):\n%s", name, got)
		}
	}
}

func TestSD(t *testing.T) {
	if SD([]float64{2, 4, 4, 4, 5, 5, 7, 9}) != 2 || SD([]float64{1}) != 0 || Mean(nil) != 0 {
		t.Error("SD or Mean")
	}
}
