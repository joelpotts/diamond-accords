package abilities

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseball-sim/internal/engine/events"
)

func st(inning int, half events.Half, outs int, bases events.Bases, away, home int) events.StateSnapshot {
	return events.StateSnapshot{Inning: inning, Half: half, Outs: outs, Bases: bases, Score: events.Score{Away: away, Home: home}}
}

func TestBaseMask(t *testing.T) {
	for _, c := range []struct {
		b    events.Bases
		want int
	}{
		{events.Bases{}, 0},
		{events.Bases{"a", "", ""}, 1},
		{events.Bases{"", "b", ""}, 2},
		{events.Bases{"", "", "c"}, 4},
		{events.Bases{"a", "b", "c"}, 7},
	} {
		if got := BaseMask(c.b); got != c.want {
			t.Errorf("BaseMask(%v) = %d, want %d", c.b, got, c.want)
		}
	}
}

func TestKeyClampsAndRollsOverThreeOuts(t *testing.T) {
	// Three outs in the top of the 4th is the start of the bottom of the 4th.
	if key(st(4, events.Top, 3, events.Bases{"a", "", ""}, 1, 0)) != cellIndex(4, true, 0, 0, -1) {
		t.Error("3 outs in the top should be the bottom, no outs, no runners")
	}
	// ... and in the bottom, the top of the next inning.
	if key(st(4, events.Bottom, 3, events.Bases{}, 0, 0)) != cellIndex(5, false, 0, 0, 0) {
		t.Error("3 outs in the bottom should be the top of the next inning")
	}
	// Extra innings share a row; big leads are clamped.
	if cellIndex(14, false, 0, 0, 0) != cellIndex(MaxInning, false, 0, 0, 0) {
		t.Error("innings past 10 should share the 10th's cells")
	}
	if cellIndex(1, false, 0, 0, 9) != cellIndex(1, false, 0, 0, MaxDiff) || cellIndex(1, false, 0, 0, -9) != cellIndex(1, false, 0, 0, -MaxDiff) {
		t.Error("a lead past ±6 should be clamped")
	}
	seen := map[int]bool{}
	for inning := 1; inning <= MaxInning; inning++ {
		for h := range 2 {
			for outs := range 3 {
				for mask := range 8 {
					for d := -MaxDiff; d <= MaxDiff; d++ {
						k := cellIndex(inning, h == 1, outs, mask, d)
						if k < 0 || k >= cells || seen[k] {
							t.Fatalf("cell %d out of range or reused", k)
						}
						seen[k] = true
					}
				}
			}
		}
	}
	if len(seen) != cells {
		t.Errorf("%d cells, want %d", len(seen), cells)
	}
}

// game is one plate appearance in a state, then the end: enough to count.
func game(s events.StateSnapshot, homeWon bool) []events.Event {
	end := events.GameEnd{Away: 1, Home: 0}
	if homeWon {
		end = events.GameEnd{Away: 0, Home: 1}
	}
	return []events.Event{
		{Payload: events.PlateAppearanceStart{BatterID: "b", PitcherID: "p"}, State: s},
		{Payload: end},
	}
}

func TestBuildWinExpectancy(t *testing.T) {
	var games [][]events.Event
	// Home wins from every state where it leads or is tied half the time, and
	// loses when it trails.
	for d := -2; d <= 2; d++ {
		s := st(5, events.Top, 1, events.Bases{}, max(-d, 0), max(d, 0))
		for i := range 300 {
			won := d > 0 || (d == 0 && i%2 == 0)
			games = append(games, game(s, won))
		}
	}
	games = append(games, []events.Event{{Payload: events.PlateAppearanceStart{}, State: st(1, events.Top, 0, events.Bases{}, 0, 0)}}) // never ended: skipped
	we := BuildWE(games, "v1", 7)
	if we.Games != 1500 || we.EngineVersion != "v1" || we.Seed != 7 {
		t.Errorf("header = %+v", we)
	}
	near(t, "home win rate", we.HomeWinRate, 0.5, 0.2) // 2 of 5 diffs win, plus half of the ties
	var prev float64
	for d := -2; d <= 2; d++ {
		p := we.At(5, false, 1, 0, d)
		if d > -2 && p < prev {
			t.Errorf("WE should not fall with the lead: %d runs %.3f after %.3f", d, p, prev)
		}
		prev = p
	}
	if we.At(5, false, 1, 0, 2) <= we.At(5, false, 1, 0, -2)+0.5 {
		t.Error("a 2-run lead that always won should be far above a 2-run deficit that never did")
	}
	if p := we.At(5, false, 1, 0, 2); p < 0.9 {
		t.Errorf("home +2 won every time: %.3f", p)
	}
	if n := we.Samples(5, false, 1, 0, 0); n != 300 {
		t.Errorf("samples = %d, want 300", n)
	}
	// An unseen cell still has a value, pulled to its neighbours: it is a
	// probability, and a home lead is better than a deficit.
	if p := we.At(8, true, 0, 3, -4); p < 0 || p > 1 {
		t.Errorf("unseen cell = %v", p)
	}
	if we.At(8, true, 0, 3, 2) <= we.At(8, true, 0, 3, -2) {
		t.Error("an unseen +2 cell should beat an unseen -2 cell")
	}
}

func TestWinExpectancyEndOfGameRule(t *testing.T) {
	we := BuildWE(nil, "none", 0)
	// Bottom of the 9th with the home team ahead is over, whatever the table says.
	if got := we.Lookup(st(9, events.Bottom, 2, events.Bases{}, 0, 3)); got != 1 {
		t.Errorf("home +3, bottom 9th = %v, want 1", got)
	}
	if got := we.At(11, true, 0, 0, 1); got != 1 {
		t.Errorf("home +1, bottom 11th = %v, want 1", got)
	}
	if got := we.At(8, true, 0, 0, 1); got == 1 {
		t.Error("the rule starts in the 9th")
	}
	if got := we.At(9, false, 0, 0, 3); got == 1 {
		t.Error("the top of the 9th isn't over")
	}
}

func TestWinExpectancySaveLoad(t *testing.T) {
	var games [][]events.Event
	for i := range 200 {
		games = append(games, game(st(1+i%9, events.Half([]events.Half{events.Top, events.Bottom}[i%2]), i%3, events.Bases{}, 0, i%4), i%3 != 0))
	}
	we := BuildWE(games, "0.8.0+abc", 42)
	path := filepath.Join(t.TempDir(), "we.json")
	if err := we.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := LoadWE(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.EngineVersion != "0.8.0+abc" || got.Games != 200 || got.Seed != 42 || got.HomeWinRate != we.HomeWinRate {
		t.Errorf("header = %+v", got)
	}
	for k := range we.p {
		near(t, "p", got.p[k], we.p[k], 5e-5) // saved to 4 places
		if got.n[k] != we.n[k] {
			t.Fatalf("cell %d: n %d, want %d", k, got.n[k], we.n[k])
		}
	}
	// One line per cell, so a regenerated table diffs readably.
	b, _ := os.ReadFile(path)
	if lines := strings.Count(string(b), "\n"); lines != cells+8 {
		t.Errorf("%d lines, want %d", lines, cells+8)
	}

	for name, content := range map[string]string{
		"short":     strings.Join(strings.Split(string(b), "\n")[:30], "\n") + "\n]}",
		"not json":  "nope",
		"bad cell":  strings.Replace(string(b), "[1,0,0,0,-6,", "[1,0,0,0,-9,", 1),
		"duplicate": strings.Replace(string(b), "[1,0,0,0,-5,", "[1,0,0,0,-6,", 1),
	} {
		p := filepath.Join(t.TempDir(), name+".json")
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadWE(p); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
	if _, err := LoadWE(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("a missing file loaded")
	}
}

// The committed table: built from at least 20,000 games, stamped with its
// engine version, and sensible in the obvious ways.
func TestCommittedWinExpectancy(t *testing.T) {
	we, err := LoadWE("../../../config/win_expectancy.json")
	if err != nil {
		t.Fatal(err)
	}
	if we.Games < 20000 {
		t.Errorf("built from %d games, want at least 20,000", we.Games)
	}
	if !strings.Contains(we.EngineVersion, "+") {
		t.Errorf("engine version %q should be a version+hash", we.EngineVersion)
	}
	if p := we.At(9, true, 2, 0, 3); p <= 0.95 {
		t.Errorf("home +3, bottom 9th, 2 out = %.3f, want above .95", p)
	}
	near(t, "a tied game's first batter", we.At(1, false, 0, 0, 0), we.HomeWinRate, 0.02)
	near(t, "home win rate", we.HomeWinRate, 0.5, 0.05)
	// A bigger lead is never worse, in every situation, and a +3 lead
	// beats a -3 deficit in every inning and half.
	for inning := 1; inning <= MaxInning; inning++ {
		for h := range 2 {
			for outs := range 3 {
				for mask := range 8 {
					for d := -MaxDiff; d < MaxDiff; d++ {
						if we.At(inning, h == 1, outs, mask, d+1) < we.At(inning, h == 1, outs, mask, d) {
							t.Fatalf("inning %d half %d outs %d bases %d: WE(%+d) = %.4f is below WE(%+d) = %.4f",
								inning, h, outs, mask, d+1, we.At(inning, h == 1, outs, mask, d+1), d, we.At(inning, h == 1, outs, mask, d))
						}
					}
				}
			}
			if we.At(inning, h == 1, 0, 0, 3) <= we.At(inning, h == 1, 0, 0, -3) {
				t.Errorf("inning %d half %d: +3 should beat -3", inning, h)
			}
		}
	}
	for d := -1; d <= 1; d++ {
		if we.At(9, true, 0, 0, d) < we.At(9, true, 2, 0, d) {
			t.Errorf("bottom 9th, %+d: no outs (%.3f) should beat two outs (%.3f)", d, we.At(9, true, 0, 0, d), we.At(9, true, 2, 0, d))
		}
	}
	if we.At(9, true, 2, 7, -1) <= we.At(9, true, 2, 0, -1) {
		t.Error("bases loaded should beat nobody on, trailing by 1 with 2 out in the bottom of the 9th")
	}
}
