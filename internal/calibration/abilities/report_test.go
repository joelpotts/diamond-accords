package abilities

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"baseball-sim/internal/engine/events"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	c, err := LoadConfig("../../../config/ability_balance.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func est(delta, se float64) Estimate { return newEstimate(delta, se, 1.96) }

func win(delta, se float64) *Estimate { e := est(delta, se); return &e }

func TestFlags(t *testing.T) {
	cfg := testConfig(t)
	batter := Ability{ID: "a", Role: RoleBatter, Polarity: "positive"}
	negative := Ability{ID: "n", Role: RoleBatter, Polarity: "negative"}
	pitcher := Ability{ID: "p", Role: RolePitcher, Polarity: "positive"}
	cases := []struct {
		name string
		res  AbilityResult
		want string
	}{
		{"a quiet, significant boon is unflagged",
			AbilityResult{Ability: batter, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(0.01, 0.002)}, WinPctDelta: win(0.005, 0.01)}, FlagNone},
		{"win% above 3 pts is strong",
			AbilityResult{Ability: batter, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(0.01, 0.002)}, WinPctDelta: win(0.035, 0.01)}, FlagStrong},
		{"a rate past its threshold, with a CI that excludes 0, is strong",
			AbilityResult{Ability: batter, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(0.04, 0.005)}, WinPctDelta: win(0.01, 0.01)}, FlagStrong},
		{"a big but noisy rate isn't",
			AbilityResult{Ability: batter, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(0.04, 0.03), "slg": est(0.02, 0.005)}, WinPctDelta: win(0.01, 0.01)}, FlagNone},
		{"K% up for a pitcher is good, not a sign problem",
			AbilityResult{Ability: pitcher, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"k_pct": est(0.02, 0.003)}, WinPctDelta: win(0.01, 0.01)}, FlagNone},
		{"a boon that lowers BA is unexpected",
			AbilityResult{Ability: batter, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(-0.02, 0.005)}, WinPctDelta: win(0.0, 0.01)}, FlagUnexpectedSign},
		{"K% up for a batter is bad: unexpected for a boon",
			AbilityResult{Ability: batter, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"k_pct": est(0.02, 0.005)}, WinPctDelta: win(0.0, 0.01)}, FlagUnexpectedSign},
		{"a boon that loses games is unexpected, even if it's also big",
			AbilityResult{Ability: batter, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(0.0, 0.005)}, WinPctDelta: win(-0.04, 0.01)}, FlagUnexpectedSign},
		{"a negative ability that hurts is only strong",
			AbilityResult{Ability: negative, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(-0.06, 0.005)}, WinPctDelta: win(-0.05, 0.01)}, FlagStrong},
		{"a negative ability that helps is unexpected",
			AbilityResult{Ability: negative, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(0.02, 0.003)}, WinPctDelta: win(0.0, 0.01)}, FlagUnexpectedSign},
		{"a small move under SignZ isn't a sign problem",
			AbilityResult{Ability: batter, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(-0.004, 0.003), "obp": est(0.01, 0.002)}, WinPctDelta: win(0.0, 0.01)}, FlagNone},
		{"an ability that almost never fires is weak",
			AbilityResult{Ability: batter, ProcsPerGame: 0.001, RateDeltas: map[string]Estimate{"ba": est(0.01, 0.002)}, WinPctDelta: win(0.0, 0.01)}, FlagWeak},
		{"... unless it works without announcing itself",
			AbilityResult{Ability: batter, ProcsPerGame: 0, ActivePAsPerGame: 2, RateDeltas: map[string]Estimate{"ba": est(0.01, 0.002)}, WinPctDelta: win(0.0, 0.01)}, FlagNone},
		{"nothing significant is weak",
			AbilityResult{Ability: batter, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(0.001, 0.004)}, WinPctDelta: win(0.001, 0.01)}, FlagWeak},
		{"deltas of exactly zero are weak",
			AbilityResult{Ability: batter, ProcsPerGame: 4, RateDeltas: map[string]Estimate{"ba": est(0, 0)}, WinPctDelta: win(0, 0)}, FlagWeak},
		{"log mode only calls weak",
			AbilityResult{Ability: batter, Mode: ModeLog, ProcsPerGame: 1, RateDeltas: map[string]Estimate{"ba": est(-0.1, 0.005)}}, FlagNone},
		{"... and an ability that never fires in the log is weak",
			AbilityResult{Ability: batter, Mode: ModeLog, ProcsPerGame: 0}, FlagWeak},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, reason := flagFor(c.res, cfg)
			if got != c.want {
				t.Errorf("flag = %q (%s), want %q", got, reason, c.want)
			}
			if (got != FlagNone) != (reason != "") {
				t.Errorf("flag %q with reason %q: a flag always says why, and no flag says nothing", got, reason)
			}
		})
	}
}

// paired builds n games of a pitcher whose K% the ability raises.
func paired(n int) (with, without []Rec) {
	for i := range n {
		w := Rec{Opp: Line{PA: 25, AB: 22, H: 5, SO: 5 + i%2}, Procs: 3, Outs: 21, RA: 3, RunsFor: 4, Win: i % 2, WPA: 0.05, ActivePAs: 5, Complete: true}
		b := Rec{Opp: Line{PA: 25, AB: 22, H: 5, SO: 4}, Outs: 21, RA: 3, RunsFor: 4, Win: 0, Complete: true}
		with, without = append(with, w), append(without, b)
	}
	return with, without
}

func TestAnalyze(t *testing.T) {
	cfg := testConfig(t)
	with, without := paired(200)
	ab := Ability{ID: "sa", Name: "SA", Role: RolePitcher, Polarity: "positive"}
	res := analyze(ab, with, without, cfg)
	if res.Games != 200 || res.Procs != 600 || res.ProcsPerGame != 3 || res.WPAPerGame != 0.05 || res.ActivePAsPerGame != 5 {
		t.Errorf("counts = %+v", res)
	}
	if res.Opportunity != "batters faced" || res.ProcsPerOpportunity != round6(3.0/25) {
		t.Errorf("opportunity %q, procs per opportunity %v", res.Opportunity, res.ProcsPerOpportunity)
	}
	k := res.RateDeltas["k_pct"]
	near(t, "K% delta", k.Delta, 1.5/25, 1e-9) // 5.5 strikeouts a game on average with it, 4 without, in 25 plate appearances
	if res.KeyMetric != "k_pct" {
		t.Errorf("key metric = %q, want k_pct (the only thing that moved)", res.KeyMetric)
	}
	if res.WinPctDelta == nil || res.RunsPerGameDelta == nil {
		t.Fatal("an A/B result has team deltas")
	}
	near(t, "win%", res.WinPctDelta.Delta, 0.5, 1e-9)
	near(t, "runs", res.RunsPerGameDelta.Delta, 0, 1e-12)
	if res.Flag != FlagStrong {
		t.Errorf("flag = %q (%s): win%% +50 pts is strong", res.Flag, res.FlagReason)
	}
	if _, ok := res.RateDeltas["cursed_ops"]; ok {
		t.Error("only Grudge Holder has the cursed OPS")
	}
	if _, ok := analyze(Ability{ID: "grudge_holder", Role: RolePitcher}, with, without, cfg).RateDeltas["cursed_ops"]; !ok {
		t.Error("Grudge Holder reports the cursed OPS")
	}
}

func TestRunABDeterministicAndPaired(t *testing.T) {
	cfg := testConfig(t)
	play := func(_ context.Context, _ int, w bool) (Game, error) {
		// Each game is a tiny hand-built one; with the ability a strikeout
		// replaces the single.
		return Game{Events: events2(w), Holder: Holder{ID: "P", Home: true}}, nil
	}
	ab := Ability{ID: "x", Role: RolePitcher, Polarity: "positive"}
	a, err := RunAB(context.Background(), ABSpec{Ability: ab, N: 40, Workers: 1, Play: play, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	b, err := RunAB(context.Background(), ABSpec{Ability: ab, N: 40, Workers: 7, Play: play, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Errorf("workers change the result:\n%s\n%s", ja, jb)
	}
	if a.RateDeltas["k_pct"].Delta <= 0 {
		t.Errorf("K%% delta = %+v", a.RateDeltas["k_pct"])
	}

	// Errors name the ability and the game; a game that doesn't finish is one.
	boom := errors.New("boom")
	_, err = RunAB(context.Background(), ABSpec{Ability: ab, N: 5, Workers: 2, Config: cfg,
		Play: func(_ context.Context, i int, _ bool) (Game, error) {
			if i == 3 {
				return Game{}, boom
			}
			return Game{Events: events2(true), Holder: Holder{ID: "P"}}, nil
		}})
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "x, game 3") {
		t.Errorf("err = %v", err)
	}
	_, err = RunAB(context.Background(), ABSpec{Ability: ab, N: 2, Config: cfg,
		Play: func(context.Context, int, bool) (Game, error) { return Game{Events: smallGame()[:4]}, nil }})
	if err == nil || !strings.Contains(err.Error(), "game_end") {
		t.Errorf("an unfinished game: err = %v", err)
	}
	if _, err := RunAB(context.Background(), ABSpec{Ability: ab, N: 0, Config: cfg}); err == nil {
		t.Error("N = 0 should fail")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RunAB(ctx, ABSpec{Ability: ab, N: 5, Config: cfg, Play: play}); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled run: err = %v", err)
	}
}

func TestReportText(t *testing.T) {
	cfg := testConfig(t)
	with, without := paired(50)
	res := analyze(Ability{ID: "strikeout_artist", Role: RolePitcher, Polarity: "positive"}, with, without, cfg)
	text := Report{Mode: ModeAB, EngineVersion: "v", Games: 50, Seed: 1, Config: cfg,
		WinExpectancy: WEInfo{EngineVersion: "old", Stale: true}, Abilities: []AbilityResult{res}}.Text()
	for _, want := range []string{"A/B, 50 games per ability", "strikeout_artist", "pitcher", "K% +6.0±", "pts", "strong", "regenerate with --build-we", "flags:"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
	logText := Report{Mode: ModeLog, Season: "S1", Games: 9, Config: cfg, Note: ObservationalNote}.Text()
	if !strings.Contains(logText, "log, season S1") || !strings.Contains(logText, "confounded") {
		t.Errorf("log text:\n%s", logText)
	}
}

// events2 is a one-plate-appearance game: a single without the ability, a
// strikeout with it.
func events2(with bool) []events.Event {
	var outcome events.Payload = events.Hit{BatterID: "b", Kind: events.Single}
	if with {
		outcome = events.Strikeout{BatterID: "b", PitcherID: "P"}
	}
	return []events.Event{
		pa("b", "P", top(0, 0, 0)),
		ev(outcome),
		ev(events.GameEnd{Away: 0, Home: 1}),
	}
}
