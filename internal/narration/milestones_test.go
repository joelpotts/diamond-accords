package narration

import (
	"fmt"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// run feeds events through a tagger and a game context, like a narrator does
// (tag, then observe), and returns each event's tags.
func run(evs ...events.Event) []Tags {
	tg, gc := NewTagger(), NewGameContext(dir)
	var prev events.StateSnapshot
	out := make([]Tags, len(evs))
	for i, e := range evs {
		out[i] = tg.Tag(e, prev, gc)
		gc.Observe(e)
		prev = e.State
	}
	return out
}

// countTagged is how many of the tags have the milestone.
func countTagged(tags []Tags, milestone string) int {
	n := 0
	for _, t := range tags {
		if t.Has("milestone", milestone) {
			n++
		}
	}
	return n
}

func hit(kind events.HitKind, half events.Half, batter domain.PlayerID) events.Event {
	return ev(events.Hit{BatterID: batter, Kind: kind}, st(3, half, 0, 0, 0, empty, 0, 0))
}

func inningEnd(n int, half events.Half, runs int) events.Event {
	return ev(events.InningEnd{Inning: n, Half: half, Runs: runs}, st(n, half, 3, 0, 0, empty, 0, 0))
}

// A no-hitter through the 6th and 7th innings: one tag per inning, on the
// inning_end of the half; a walk spoils the perfect game but not the
// no-hitter; the first hit after it breaks it up, once.
func TestNoHitterMilestones(t *testing.T) {
	var evs []events.Event
	for n := 1; n <= 8; n++ {
		evs = append(evs, ev(events.InningStart{Inning: n, Half: events.Top}, st(n, events.Top, 0, 0, 0, empty, 0, 0)))
		if n == 3 {
			evs = append(evs, ev(events.Walk{BatterID: "rhb"}, st(n, events.Top, 0, 4, 0, empty, 0, 0)))
		}
		evs = append(evs, inningEnd(n, events.Top, 0))
		// The home team does hit, in the 2nd.
		if n == 2 {
			evs = append(evs, hit(events.Single, events.Bottom, "lhb"))
		}
		evs = append(evs, inningEnd(n, events.Bottom, 0))
	}
	brokenAt := len(evs)
	evs = append(evs, hit(events.Single, events.Top, "rhb"), hit(events.Double, events.Top, "rhb"))
	tags := run(evs...)
	for _, n := range []int{6, 7, 8} {
		if c := countTagged(tags, fmt.Sprintf("no_hitter_through_%d", n)); c != 1 {
			t.Errorf("no_hitter_through_%d on %d events, want 1 (only the away side is hitless)", n, c)
		}
		if c := countTagged(tags, fmt.Sprintf("perfect_game_through_%d", n)); c != 0 {
			t.Errorf("perfect_game_through_%d on %d events, but there was a walk in the 3rd", n, c)
		}
	}
	if c := countTagged(tags, "no_hitter_through_5"); c != 0 {
		t.Errorf("a no-hitter tag in the 5th")
	}
	for i := 0; i < brokenAt; i++ {
		if tags[i].Has("milestone", "no_hitter_broken_up") {
			t.Errorf("event %d: broken up before a hit", i)
		}
	}
	if !tags[brokenAt].Has("milestone", "no_hitter_broken_up") || tags[brokenAt+1].Has("milestone", "no_hitter_broken_up") {
		t.Errorf("broken up on the first hit only: %v %v", tags[brokenAt], tags[brokenAt+1])
	}
}

// With nobody on, a team that is hitless through six has a perfect game going.
func TestPerfectGameMilestone(t *testing.T) {
	var evs []events.Event
	for n := 1; n <= 7; n++ {
		evs = append(evs, inningEnd(n, events.Top, 0), inningEnd(n, events.Bottom, 0))
	}
	tags := run(evs...)
	for _, n := range []int{6, 7} {
		// Both sides are hitless, so two events a inning.
		if c := countTagged(tags, fmt.Sprintf("perfect_game_through_%d", n)); c != 2 {
			t.Errorf("perfect_game_through_%d on %d events, want 2", n, c)
		}
	}
	// An error that puts the batter on ends the perfect game, not the no-hitter.
	ball := ev(events.BallInPlay{BatterID: "rhb", PitcherID: "rhp"}, st(6, events.Top, 0, 0, 0, empty, 0, 0))
	tags = run(ev(events.PlateAppearanceStart{BatterID: "rhb"}, ball.State), ball,
		ev(events.Error{FielderID: "x", Kind: events.ErrorFielding}, ball.State), inningEnd(6, events.Top, 0))
	last := tags[len(tags)-1]
	if !last.Has("milestone", "no_hitter_through_6") || last.Has("milestone", "perfect_game_through_6") {
		t.Errorf("after an error: %v", last)
	}
}

func pitch(res events.PitchResult, count int) events.Event {
	return ev(events.Pitch{BatterID: "rhb", PitcherID: "rhp", Result: res}, events.StateSnapshot{Inning: 3, Half: events.Top, PitchCount: count, BatterID: "rhb", PitcherID: "rhp"})
}

func strikeout() events.Event {
	return ev(events.Strikeout{BatterID: "rhb", PitcherID: "rhp", Swinging: true}, st(3, events.Top, 1, 0, 3, empty, 0, 0))
}

// An inning of three strikeouts on nine pitches is immaculate on the third
// strikeout alone; on ten pitches it only strikes out the side.
func TestImmaculateInning(t *testing.T) {
	half := func(pitches int) []Tags {
		evs := []events.Event{ev(events.InningStart{Inning: 3, Half: events.Top}, st(3, events.Top, 0, 0, 0, empty, 0, 0))}
		perK := []int{3, 3, pitches - 6}
		n := 0
		for _, k := range perK {
			for i := 0; i < k; i++ {
				n++
				evs = append(evs, pitch(events.ResultSwingingStrike, n))
			}
			evs = append(evs, strikeout())
		}
		return run(evs...)
	}
	nine := half(9)
	if c := countTagged(nine, "immaculate_inning"); c != 1 || !nine[len(nine)-1].Has("milestone", "immaculate_inning") {
		t.Errorf("nine pitches: immaculate on %d events, want the third strikeout only", c)
	}
	if c := countTagged(nine, "struck_out_the_side"); c != 1 || !nine[len(nine)-1].Has("milestone", "struck_out_the_side") {
		t.Errorf("struck_out_the_side on %d events", c)
	}
	ten := half(10)
	if countTagged(ten, "immaculate_inning") != 0 || countTagged(ten, "struck_out_the_side") != 1 {
		t.Errorf("ten pitches: immaculate %d, side %d", countTagged(ten, "immaculate_inning"), countTagged(ten, "struck_out_the_side"))
	}
	// The count starts over each half-inning.
	two := run(ev(events.InningStart{Inning: 3, Half: events.Top}, st(3, events.Top, 0, 0, 0, empty, 0, 0)),
		pitch(events.ResultBall, 1), pitch(events.ResultBall, 2), strikeout(), strikeout(), strikeout())
	if countTagged(two, "immaculate_inning") != 0 {
		t.Error("immaculate on a half with extra pitches")
	}
}

func TestCycleMilestones(t *testing.T) {
	pa := ev(events.PlateAppearanceStart{BatterID: "rhb"}, st(3, events.Top, 0, 0, 0, empty, 0, 0))
	tags := run(pa, hit(events.Single, events.Top, "rhb"), pa, hit(events.Double, events.Top, "rhb"), pa,
		ev(events.HomeRun{BatterID: "rhb", RBI: 1}, st(3, events.Top, 0, 0, 0, empty, 0, 0)), pa,
		hit(events.Triple, events.Top, "rhb"), pa)
	// PA starts at indexes 0, 2, 4, 6, 8: cycle_watch only with three kinds in (6), none once complete (8).
	for i, want := range map[int]bool{0: false, 2: false, 4: false, 6: true, 8: false} {
		if got := tags[i].Has("milestone", "cycle_watch"); got != want {
			t.Errorf("event %d: cycle_watch %v, want %v", i, got, want)
		}
	}
	if countTagged(tags, "hit_for_cycle") != 1 || !tags[7].Has("milestone", "hit_for_cycle") {
		t.Errorf("hit_for_cycle on %d events, want the triple only", countTagged(tags, "hit_for_cycle"))
	}
	// A repeat of a kind doesn't complete anything; another batter isn't on a cycle.
	tags = run(hit(events.Single, events.Top, "rhb"), hit(events.Single, events.Top, "rhb"), hit(events.Double, events.Top, "rhb"), hit(events.Single, events.Top, "lhb"))
	if countTagged(tags, "hit_for_cycle") != 0 {
		t.Error("a cycle from three hits")
	}
}

func TestMultiHomerGame(t *testing.T) {
	hr := func(b domain.PlayerID) events.Event {
		return ev(events.HomeRun{BatterID: b, RBI: 1}, st(3, events.Top, 0, 0, 0, empty, 0, 0))
	}
	tags := run(hr("rhb"), hr("lhb"), hr("rhb"), hr("rhb"))
	for i, want := range []bool{false, false, true, true} {
		if got := tags[i].Has("milestone", "multi_hr_game"); got != want {
			t.Errorf("home run %d: multi_hr_game %v, want %v", i+1, got, want)
		}
	}
}

func TestPitchCountMilestones(t *testing.T) {
	var evs []events.Event
	for n := 98; n <= 127; n++ {
		evs = append(evs, pitch(events.ResultBall, n))
	}
	tags := run(evs...)
	for i, e := range tags {
		n := 98 + i
		if got := e.Has("milestone", "pitch_count_100"); got != (n == 100) {
			t.Errorf("pitch %d: pitch_count_100 %v", n, got)
		}
		if got := e.Has("milestone", "pitch_count_125"); got != (n == 125) {
			t.Errorf("pitch %d: pitch_count_125 %v", n, got)
		}
	}
}

func TestShutoutAndHalfRuns(t *testing.T) {
	end := func(away, home int) Tags {
		return run(ev(events.GameEnd{Away: away, Home: home, Innings: 9}, st(9, events.Bottom, 3, 0, 0, empty, away, home)))[0]
	}
	if !end(3, 0).Has("milestone", "shutout") || !end(0, 1).Has("milestone", "shutout") || end(3, 1).Has("milestone", "shutout") {
		t.Error("shutout")
	}
	for runs, want := range map[int]string{0: "none", 1: "some", 2: "some", 3: "big", 6: "big"} {
		if got := run(inningEnd(2, events.Top, runs))[0].Value("half_runs"); got != want {
			t.Errorf("%d runs: half_runs %q, want %q", runs, got, want)
		}
	}
}

// The detectors never look ahead: tagging a prefix of a game gives the same
// tags as tagging the whole game (live and replay narration agree), and the
// event tag is the type.
func TestMilestonesDontLookAhead(t *testing.T) {
	pa := ev(events.PlateAppearanceStart{BatterID: "rhb"}, st(3, events.Top, 0, 0, 0, empty, 0, 0))
	all := []events.Event{pa, hit(events.Single, events.Top, "rhb"), pa, hit(events.Double, events.Top, "rhb"), pa,
		ev(events.HomeRun{BatterID: "rhb", RBI: 1}, st(3, events.Top, 0, 0, 0, empty, 0, 0)), pa, inningEnd(6, events.Top, 0)}
	whole := run(all...)
	for n := 1; n <= len(all); n++ {
		prefix := run(all[:n]...)
		for i := range prefix {
			if fmt.Sprint(prefix[i]) != fmt.Sprint(whole[i]) {
				t.Fatalf("event %d is tagged differently in a %d-event prefix: %v vs %v", i, n, prefix[i], whole[i])
			}
		}
	}
	if whole[0].Value("event") != "plate_appearance_start" {
		t.Errorf("event tag %v", whole[0]["event"])
	}
}
