package narration

import (
	"fmt"
	"strings"
	"testing"

	"baseball-sim/internal/engine/events"
)

// A home run's .Score is the score after its runs (E7.1e); every other event
// keeps the score of its own state.
func TestHomeRunScoreIsAfterItsRuns(t *testing.T) {
	cases := []struct {
		name               string
		half               events.Half
		away, home, rbi    int
		wantAway, wantHome int
		wantBat, wantField int
		wantLeader         string
	}{
		{"top, solo, tied", events.Top, 2, 2, 1, 3, 2, 3, 2, "AWY"},
		{"top, grand slam", events.Top, 0, 3, 4, 4, 3, 4, 3, "AWY"},
		{"top, still behind", events.Top, 0, 5, 3, 3, 5, 3, 5, "HOM"},
		{"top, ties it", events.Top, 1, 3, 2, 3, 3, 3, 3, ""},
		{"bottom, solo, tied", events.Bottom, 2, 2, 1, 2, 3, 3, 2, "HOM"},
		{"bottom, three-run", events.Bottom, 4, 1, 3, 4, 4, 4, 4, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := events.ExampleState()
			st.Half = tc.half
			st.Score = events.Score{Away: tc.away, Home: tc.home}
			ev := events.Event{Type: events.TypeHomeRun, State: st,
				Payload: events.HomeRun{BatterID: "rhb", Distance: 400, Zone: "left_field", RBI: tc.rbi}}
			d := BuildData(ev, st, fixtureDirectory{}, fixtureTags)
			if d.Score.Away != tc.wantAway || d.Score.Home != tc.wantHome ||
				d.Score.Batting != tc.wantBat || d.Score.Fielding != tc.wantField {
				t.Errorf("score = %+v, want away %d home %d batting %d fielding %d",
					d.Score, tc.wantAway, tc.wantHome, tc.wantBat, tc.wantField)
			}
			leader := ""
			switch tc.wantLeader {
			case "AWY":
				leader = d.Away.Abbrev
			case "HOM":
				leader = d.Home.Abbrev
			}
			if d.Score.Leader != leader {
				t.Errorf("leader = %q, want %q", d.Score.Leader, leader)
			}
		})
	}
}

func TestOtherEventsKeepTheirScore(t *testing.T) {
	st := events.ExampleState()
	st.Score = events.Score{Away: 2, Home: 2}
	ev := events.Event{Type: events.TypeHit, State: st, Payload: events.Hit{BatterID: "rhb", Kind: "double", Zone: "left_field"}}
	d := BuildData(ev, st, fixtureDirectory{}, fixtureTags)
	if d.Score.Away != 2 || d.Score.Home != 2 || d.Score.Leader != "" {
		t.Errorf("hit changed the score: %+v", d.Score)
	}
}

// fallback.home_run names the score after the home run, for one run and
// three, in either half (E7.1e).
func TestFallbackHomeRunLineHasTheScoreAfter(t *testing.T) {
	lib := repoLibrary(t)
	entries := lib.Entries("fallback.home_run")
	if len(entries) != 1 || len(entries[0].Lines) != 1 {
		t.Fatalf("fallback.home_run: want one entry with one line, got %d entries", len(entries))
	}
	line := entries[0].Lines[0]
	for _, tc := range []struct {
		half               events.Half
		away, home, rbi    int
		wantAway, wantHome int
	}{
		{events.Top, 2, 2, 1, 3, 2},
		{events.Top, 1, 4, 3, 4, 4},
		{events.Bottom, 2, 2, 1, 2, 3},
		{events.Bottom, 0, 1, 3, 0, 4},
	} {
		st := events.ExampleState()
		st.Half, st.Score = tc.half, events.Score{Away: tc.away, Home: tc.home}
		ev := events.Event{Type: events.TypeHomeRun, State: st,
			Payload: events.HomeRun{BatterID: "rhb", Distance: 400, Zone: "left_field", RBI: tc.rbi}}
		d := BuildData(ev, st, fixtureDirectory{}, fixtureTags)
		got, err := lib.Render(line, d)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf("%s %d, %s %d.", d.Away.Abbrev, tc.wantAway, d.Home.Abbrev, tc.wantHome)
		if !strings.HasSuffix(got, want) {
			t.Errorf("%v %d-%d +%d: %q, want it to end %q", tc.half, tc.away, tc.home, tc.rbi, got, want)
		}
	}
}
