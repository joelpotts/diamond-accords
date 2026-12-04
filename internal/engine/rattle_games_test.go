package engine_test

import (
	"encoding/json"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
)

// withComposure sets the Composure of both pitchers (side -1) or one
// side's pitcher (0 away, 1 home).
func withComposure(s engine.Setup, side, composure int) engine.Setup {
	for i, ts := range []*engine.TeamSnapshot{&s.Away, &s.Home} {
		if side >= 0 && i != side {
			continue
		}
		players := make(map[domain.PlayerID]domain.Player, len(ts.Players))
		for id, p := range ts.Players {
			if id == ts.Pitcher() {
				p = p.Clone()
				p.Attrs.Set(domain.Composure, composure)
			}
			players[id] = p
		}
		ts.Players = players
	}
	return s
}

// pitcher_rattled and pitcher_settled (E24.2): only pitcherId in the
// payload, the fielding team's pitcher, alternating per pitcher, starting
// with pitcher_rattled, each followed by the next plate_appearance_start
// (only custom events between). And they happen.
func TestRattledEvents(t *testing.T) {
	c := engine.TestConstants()
	seen := map[events.Type]int{}
	for seed := uint64(1); seed <= 300; seed++ {
		evs := enginetest.RunGame(t, enginetest.RandomSetup(seed, c))
		rattled := map[domain.PlayerID]bool{}
		for i, ev := range evs {
			var id domain.PlayerID
			switch p := ev.Payload.(type) {
			case events.PitcherRattled:
				id = p.PitcherID
			case events.PitcherSettled:
				id = p.PitcherID
			default:
				continue
			}
			seen[ev.Type]++
			raw, err := json.Marshal(ev.Payload)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err := json.Unmarshal(raw, &fields); err != nil || len(fields) != 1 || fields["pitcherId"] != string(id) {
				t.Fatalf("seed %d, seq %d: payload %s, want only pitcherId", seed, ev.Seq, raw)
			}
			if id != ev.State.PitcherID {
				t.Fatalf("seed %d, seq %d: %s is not the pitcher (%s)", seed, ev.Seq, id, ev.State.PitcherID)
			}
			if want := ev.Type == events.TypePitcherRattled; rattled[id] == want {
				t.Fatalf("seed %d, seq %d: two %s in a row for %s", seed, ev.Seq, ev.Type, id)
			}
			rattled[id] = ev.Type == events.TypePitcherRattled
			j := i + 1
			for j < len(evs) && evs[j].Type == events.TypeCustom {
				j++
			}
			if j == len(evs) || evs[j].Type != events.TypePlateAppearanceStart {
				t.Fatalf("seed %d, seq %d: %s not followed by plate_appearance_start", seed, ev.Seq, ev.Type)
			}
		}
	}
	t.Logf("300 games: %d pitcher_rattled, %d pitcher_settled", seen[events.TypePitcherRattled], seen[events.TypePitcherSettled])
	if seen[events.TypePitcherRattled] == 0 || seen[events.TypePitcherSettled] == 0 {
		t.Errorf("no rattled or settled pitchers in 300 games: %v", seen)
	}
}

// A Composure-100 pitcher feels no load, so is never called rattled; at
// Composure 1 the same games have plenty.
func TestComposure100NeverRattled(t *testing.T) {
	c := engine.TestConstants()
	low := 0
	for seed := uint64(1); seed <= 200; seed++ {
		for _, ev := range enginetest.RunGame(t, withComposure(enginetest.RandomSetup(seed, c), -1, 100)) {
			if ev.Type == events.TypePitcherRattled {
				t.Fatalf("seed %d, seq %d: a Composure-100 pitcher rattled", seed, ev.Seq)
			}
		}
		for _, ev := range enginetest.RunGame(t, withComposure(enginetest.RandomSetup(seed, c), -1, 1)) {
			if ev.Type == events.TypePitcherRattled {
				low++
			}
		}
	}
	if low == 0 {
		t.Error("Composure 1: no pitcher rattled in 200 games")
	}
}

// Over 4,000 paired all-average games, the home pitcher at Composure 90
// allows fewer runs per 9 than the same pitcher at Composure 10 (the 95%
// interval of the paired difference excludes 0).
func TestComposureLowersRuns(t *testing.T) {
	c := engine.TestConstants()
	games := 4000
	if testing.Short() {
		games = 600
	}
	diffs := make([]float64, 0, games)
	for seed := range uint64(games) {
		base := enginetest.RandomSetup(seed+1, c, enginetest.WithMode(gen.ModeAllAverage))
		diffs = append(diffs, runsPer9(enginetest.RunGame(t, withComposure(base, 1, 10)))-
			runsPer9(enginetest.RunGame(t, withComposure(base, 1, 90))))
	}
	m, se := meanSE(diffs)
	t.Logf("%d paired games: Composure 10 allows %+.3f runs per 9 more than Composure 90 (± %.3f)", games, m, 1.96*se)
	if m-1.96*se <= 0 {
		t.Errorf("Composure 10 - 90 = %+.3f ± %.3f runs per 9: want > 0", m, 1.96*se)
	}
}

// runsPer9 is the away team's runs per 9 innings against the home pitcher.
func runsPer9(evs []events.Event) float64 {
	end := evs[len(evs)-1].Payload.(events.GameEnd)
	outs := 0
	for _, ev := range evs {
		if ev.Type == events.TypeInningEnd && ev.State.Half == events.Top {
			outs += 3
		}
	}
	if outs == 0 {
		return 0
	}
	return float64(end.Away) * 27 / float64(outs)
}
