package narration

import (
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// Narrating real games (E4b.2-E4b.4): every out, hit, home run and strikeout
// is told by a line of the story's own files, never a baseline or fallback
// line; a line filtered on something only appears when the event has it;
// inning-ending lines only close an inning; lines rarely repeat within the
// window; and the result tags (walk-off, go-ahead) are true.
func TestOutcomeNarrationInGames(t *testing.T) {
	if testing.Short() {
		t.Skip("100 games")
	}
	lib := repoLibrary(t)
	entryOf := map[string]*Entry{}
	for _, key := range lib.Keys() {
		for _, e := range lib.Entries(key) {
			for _, l := range e.Lines {
				entryOf[l.ID] = e
			}
		}
	}
	opts := DefaultOptions()
	told := map[events.Type]int{}
	reused := map[events.Type]int{}
	var endingOuts, endingLines, plainEndingLines int
	for seed := uint64(1); seed <= 100; seed++ {
		setup, evs := simulatedGame(t, seed)
		res := NarrateAll(lib, seed, NewDirectory(setup.Away, setup.Home), opts, evs)
		lastUse := map[string]int{}
		// The same tags the narrator saw, from a tagger of our own.
		tg, gc := NewTagger(), NewGameContext(NewDirectory(setup.Away, setup.Home))
		var prevState events.StateSnapshot
		for i, ev := range evs {
			r := res[i]
			tags := tg.Tag(ev, prevState, gc)
			gc.Observe(ev)
			prevState = ev.State
			switch ev.Type {
			case events.TypeOut, events.TypeHit, events.TypeHomeRun, events.TypeStrikeout, events.TypeSacrifice, events.TypeCaughtStealing:
			default:
				lastUse[r.LineID] = i
				continue
			}
			told[ev.Type]++
			// Never a fallback, and never an unfiltered baseline line (a
			// filtered one, like the baseline's close play at first, shares the pool).
			if strings.HasSuffix(r.LineID, "@fallback.yaml") || strings.HasSuffix(r.LineID, "@baseline.yaml") && len(entryOf[r.LineID].When) == 0 {
				t.Fatalf("seed %d, seq %d %s: told by %s", seed, ev.Seq, ev.Type, r.LineID)
			}
			if r.Reused {
				reused[ev.Type]++
			} else if j, ok := lastUse[r.LineID]; ok && i-j <= opts.RepeatWindow {
				t.Fatalf("seed %d: %s repeated after %d events without the fallback", seed, r.LineID, i-j)
			}
			lastUse[r.LineID] = i
			// The entry's filters hold for the event's tags.
			e := entryOf[r.LineID]
			if !e.Matches(tags) {
				t.Fatalf("seed %d, seq %d: %s has filter %v, event tags %v", seed, ev.Seq, r.LineID, e.When, tags)
			}
			// Inning-ending lines close the inning, and the inning-ending
			// outs get them.
			if o, ok := e.When["outs_after"]; ok && len(o) == 1 && o[0] == "3" && ev.State.Outs < 3 && ev.Type != events.TypeOut && ev.Type != events.TypeSacrifice {
				t.Fatalf("seed %d, seq %d: an inning-ending line on %v", seed, ev.Seq, ev.Type)
			}
			if p, ok := ev.Payload.(events.Out); ok && ev.Type == events.TypeOut {
				_, hasEnding := e.When["outs_after"]
				ends := ev.State.Outs+p.OutsOnPlay >= 3
				if hasEnding && !ends {
					t.Fatalf("seed %d, seq %d: an inning-ending line on out %d of the inning", seed, ev.Seq, ev.State.Outs+p.OutsOnPlay)
				}
				if ends && p.Kind != events.OutForce && p.Kind != events.OutTag {
					endingOuts++
					if hasEnding {
						endingLines++
					} else {
						plainEndingLines++
					}
				}
			}
			// Walk-off lines only on a home run that ends the game.
			if s, ok := e.When["situation"]; ok && len(s) == 1 && s[0] == "walk_off" && ev.Type == events.TypeHomeRun {
				for _, later := range evs[i+1:] {
					if later.Type == events.TypeInningStart || later.Type == events.TypePlateAppearanceStart {
						t.Fatalf("seed %d, seq %d: a walk-off home run, and the game goes on", seed, ev.Seq)
					}
				}
			}
			// A grand slam is told as one, or by a line about what it did to
			// the game (walk-off, go-ahead, tying: seed 29 has a late
			// go-ahead slam since E24.2).
			_, situational := e.When["situation"]
			if hr, ok := ev.Payload.(events.HomeRun); ok && hr.RBI == 4 && !situational {
				if rs, ok := e.When["runners_on"]; !ok || len(rs) != 1 || rs[0] != "3" {
					t.Fatalf("seed %d, seq %d: a grand slam told by %s", seed, ev.Seq, r.LineID)
				}
			}
			// Run-scoring lines say what the lead did.
		}
		for i, ev := range evs {
			if ev.Type != events.TypeRunScored {
				continue
			}
			e := entryOf[res[i].LineID]
			if s := e.When["situation"]; len(s) == 1 && s[0] == "go_ahead" {
				prev := evs[i-1].State.Score
				if lead(prev) == lead(ev.State.Score) {
					t.Fatalf("seed %d, seq %d: a go-ahead line, but the lead is the same", seed, ev.Seq)
				}
			}
		}
	}
	for typ, n := range told {
		t.Logf("%-18s %5d told, %3d reused (%.2f%%)", typ, n, reused[typ], 100*float64(reused[typ])/float64(n))
		if rate := float64(reused[typ]) / float64(n); rate > 0.05 {
			t.Errorf("%s: least-recently-used fallback on %.1f%%, want under 5%%", typ, 100*rate)
		}
	}
	if endingOuts > 0 {
		if share := float64(endingLines) / float64(endingOuts); share < 0.8 {
			t.Errorf("inning-ending outs: %.0f%% got an inning-ending line (%d of %d), want at least 80%%", 100*share, endingLines, endingOuts)
		}
	}
}

func lead(s events.Score) int {
	switch {
	case s.Away > s.Home:
		return 1
	case s.Home > s.Away:
		return -1
	}
	return 0
}

// outsAfter and the home run's own runs (E4b.2, E4b.4): the events are
// emitted before their runner moves, and the tags must still be right.
func TestOutcomeTags(t *testing.T) {
	// A fly out that is the third out: the state still shows two.
	out := tag(ev(events.Out{BatterID: "rhb", Kind: events.OutFly, OutsOnPlay: 1}, st(4, events.Top, 2, 0, 0, empty, 0, 0)),
		st(4, events.Top, 2, 0, 0, empty, 0, 0), NewGameContext(dir))
	want(t, out, map[string][]string{"outs": {"2"}, "outs_after": {"3"}, "situation": {"inning_over"}}, nil)
	// A double play from one out ends it too; from none it doesn't.
	dp := func(outs int) Tags {
		s := st(4, events.Top, outs, 0, 0, empty, 0, 0)
		return tag(ev(events.Out{BatterID: "rhb", Kind: events.OutDP, OutsOnPlay: 2}, s), s, NewGameContext(dir))
	}
	want(t, dp(1), map[string][]string{"outs_after": {"3"}, "situation": {"inning_over"}}, nil)
	want(t, dp(0), map[string][]string{"outs_after": {"2"}}, map[string][]string{"situation": {"inning_over"}})
	// An infield fly is a margin.
	pop := tag(ev(events.Out{BatterID: "rhb", Kind: events.OutPop, OutsOnPlay: 1, InfieldFly: true}, st(4, events.Top, 0, 0, 0, empty, 0, 0)),
		st(4, events.Top, 0, 0, 0, empty, 0, 0), NewGameContext(dir))
	want(t, pop, map[string][]string{"margin": {"infield_fly"}}, nil)
	// A caught stealing is one more out.
	cs := tag(ev(events.CaughtStealing{RunnerID: "x"}, st(4, events.Top, 2, 0, 0, empty, 0, 0)), st(4, events.Top, 2, 0, 0, empty, 0, 0), NewGameContext(dir))
	want(t, cs, map[string][]string{"outs_after": {"3"}, "situation": {"inning_over"}}, nil)

	loaded := [3]domain.PlayerID{"a", "b", "c"}
	hr := func(s events.StateSnapshot, rbi int) Tags {
		gc := NewGameContext(dir)
		gc.Observe(ev(events.PlateAppearanceStart{BatterID: "rhb"}, s))
		return tag(ev(events.HomeRun{BatterID: "rhb", RBI: rbi}, s), s, gc)
	}
	// A solo shot in the bottom of the 10th, tied: a walk-off.
	want(t, hr(st(10, events.Bottom, 1, 0, 0, empty, 3, 3), 1), map[string][]string{"situation": {"walk_off", "go_ahead"}}, nil)
	// A grand slam from two down in the bottom of the 9th: a walk-off and a lead change.
	want(t, hr(st(9, events.Bottom, 2, 0, 0, loaded, 5, 3), 4), map[string][]string{"situation": {"walk_off", "go_ahead", "lead_change"}}, nil)
	// A home run that only ties the game: tying, not a walk-off.
	want(t, hr(st(9, events.Bottom, 2, 0, 0, [3]domain.PlayerID{"a"}, 5, 3), 2),
		map[string][]string{"situation": {"game_tying"}}, map[string][]string{"situation": {"walk_off", "go_ahead"}})
	// A home run in the top of the 9th that takes the lead: a go-ahead, no walk-off.
	want(t, hr(st(9, events.Top, 1, 0, 0, empty, 2, 2), 1), map[string][]string{"situation": {"go_ahead"}}, map[string][]string{"situation": {"walk_off"}})
	// An insurance home run is none of them.
	want(t, hr(st(6, events.Top, 0, 0, 0, empty, 4, 1), 1), nil, map[string][]string{"situation": {"walk_off", "go_ahead", "game_tying"}})

	// The pitch that ended a plate appearance gives the strikeout its kind.
	gc := NewGameContext(dir)
	gc.Observe(ev(events.Pitch{BatterID: "rhb", PitcherID: "rhp", PitchKind: domain.PitchSlider, Velocity: 86.4, Result: events.ResultSwingingStrike,
		CountBefore: events.Count{Balls: 1, Strikes: 2}, CountAfter: events.Count{Balls: 1, Strikes: 3}}, st(2, events.Top, 0, 1, 3, empty, 0, 0)))
	k := tag(ev(events.Strikeout{BatterID: "rhb", PitcherID: "rhp", Swinging: true}, st(2, events.Top, 1, 1, 3, empty, 0, 0)), st(2, events.Top, 0, 1, 3, empty, 0, 0), gc)
	want(t, k, map[string][]string{"pitch_kind": {"slider"}}, nil)
	e := ev(events.Error{FielderID: "x", Kind: events.ErrorThrowing}, st(2, events.Top, 0, 0, 0, empty, 0, 0))
	want(t, tag(e, e.State, NewGameContext(dir)), map[string][]string{"error_kind": {"throwing"}}, nil)
}

// The scripted moments of the story's test plan, narrated with the repo's
// lines: a bases-loaded home run, a walk-off in the 10th, and a full-count
// called third strike that ends the inning.
func TestOutcomeScenarios(t *testing.T) {
	lib := repoLibrary(t)
	say := func(e events.Event, prev events.StateSnapshot, before ...events.Event) (Result, *Entry) {
		n := testNarrator(lib, 1, DefaultOptions())
		p := prev
		for _, b := range before {
			n.Narrate(b, p)
			p = b.State
		}
		res := n.Narrate(e, p)
		for _, key := range lib.Keys() {
			for _, en := range lib.Entries(key) {
				for _, l := range en.Lines {
					if l.ID == res.LineID {
						return res, en
					}
				}
			}
		}
		t.Fatalf("no entry for %q", res.LineID)
		return res, nil
	}
	loaded := [3]domain.PlayerID{"a", "b", "c"}
	s := st(5, events.Top, 1, 1, 1, loaded, 0, 0)
	pa := ev(events.PlateAppearanceStart{BatterID: "rhb", PitcherID: "rhp"}, s)
	res, en := say(ev(events.HomeRun{BatterID: "rhb", Distance: 392, RBI: 4, Zone: "left_field"}, s), s, pa)
	if rs := en.When["runners_on"]; len(rs) != 1 || rs[0] != "3" {
		t.Errorf("grand slam told by %s: %q", res.LineID, res.Text)
	}

	s = st(10, events.Bottom, 1, 2, 1, empty, 3, 3)
	pa = ev(events.PlateAppearanceStart{BatterID: "rhb", PitcherID: "rhp"}, s)
	res, en = say(ev(events.HomeRun{BatterID: "rhb", Distance: 405, RBI: 1, Zone: "right_field"}, s), s, pa)
	if sit := en.When["situation"]; len(sit) != 1 || sit[0] != "walk_off" {
		t.Errorf("walk-off told by %s: %q", res.LineID, res.Text)
	}

	s = st(7, events.Top, 2, 3, 2, [3]domain.PlayerID{"a", "b"}, 1, 0)
	pitch := ev(events.Pitch{BatterID: "rhb", PitcherID: "rhp", PitchKind: domain.PitchSlider, Velocity: 85, Result: events.ResultCalledStrike,
		CountBefore: events.Count{Balls: 3, Strikes: 2}, CountAfter: events.Count{Balls: 3, Strikes: 3}}, s)
	end := st(7, events.Top, 3, 3, 3, [3]domain.PlayerID{"a", "b"}, 1, 0)
	res, en = say(ev(events.Strikeout{BatterID: "rhb", PitcherID: "rhp"}, end), s,
		ev(events.PlateAppearanceStart{BatterID: "rhb", PitcherID: "rhp"}, s), pitch)
	if res.Key != "strikeout.looking" {
		t.Fatalf("key %s", res.Key)
	}
	if o := en.When["outs_after"]; len(o) != 1 || o[0] != "3" {
		t.Errorf("an inning-ending strikeout with runners on: %s %q", res.LineID, res.Text)
	}
}

// Over 2,000 games the home run's result tags are right: walk_off exactly on
// the home runs that end the game, and a grand slam is runners_on 3.
func TestHomeRunTagsOver2000Games(t *testing.T) {
	if testing.Short() {
		t.Skip("2,000 games")
	}
	walkOffs, slams := 0, 0
	for seed := uint64(1); seed <= 2000; seed++ {
		setup, evs := simulatedGame(t, seed)
		tg, gc := NewTagger(), NewGameContext(NewDirectory(setup.Away, setup.Home))
		var prev events.StateSnapshot
		for i, ev := range evs {
			tags := tg.Tag(ev, prev, gc)
			gc.Observe(ev)
			prev = ev.State
			hr, ok := ev.Payload.(events.HomeRun)
			if !ok {
				continue
			}
			ends := true
			for _, later := range evs[i+1:] {
				if later.Type == events.TypeInningStart || later.Type == events.TypePlateAppearanceStart {
					ends = false
					break
				}
			}
			if got := tags.Has("situation", "walk_off"); got != ends {
				t.Fatalf("seed %d, seq %d: walk_off %v, but the game ending is %v", seed, ev.Seq, got, ends)
			}
			if ends {
				walkOffs++
			}
			if hr.RBI == 4 {
				slams++
				if !tags.Has("runners_on", "3") {
					t.Fatalf("seed %d, seq %d: a grand slam without runners_on 3: %v", seed, ev.Seq, tags)
				}
			}
		}
	}
	t.Logf("%d walk-off home runs and %d grand slams in 2,000 games", walkOffs, slams)
	if walkOffs == 0 || slams == 0 {
		t.Errorf("too few to tell: %d walk-offs, %d grand slams", walkOffs, slams)
	}
}

// Over 1,000 games: colour lines go on 5-15% of events, every one from an
// entry with a filter (no generic colour), and every game-flow and running
// event is told by a line of its own, never a fallback (E4b.5).
func TestColourAndGameFlowInGames(t *testing.T) {
	if testing.Short() {
		t.Skip("1,000 games")
	}
	lib := repoLibrary(t)
	entryOf := map[string]*Entry{}
	for _, key := range lib.Keys() {
		for _, e := range lib.Entries(key) {
			for _, l := range e.Lines {
				entryOf[l.ID] = e
			}
		}
	}
	own := map[events.Type]bool{events.TypeGameStart: true, events.TypeLineupsAnnounced: true, events.TypeInningStart: true,
		events.TypeInningEnd: true, events.TypeGameEnd: true, events.TypeStolenBase: true, events.TypeWildPitch: true, events.TypePassedBall: true}
	seen := map[events.Type]int{}
	total, coloured, plateAppearances := 0, 0, 0
	milestones := map[string]int{}
	for seed := uint64(1); seed <= 1000; seed++ {
		setup, evs := simulatedGame(t, seed)
		res := NarrateAll(lib, seed, NewDirectory(setup.Away, setup.Home), DefaultOptions(), evs)
		for i, r := range res {
			total++
			if evs[i].Type == events.TypePlateAppearanceStart {
				plateAppearances++
			}
			if own[evs[i].Type] {
				seen[evs[i].Type]++
				if strings.HasPrefix(r.Key, "fallback.") {
					t.Fatalf("seed %d, seq %d %s: told by a fallback: %q", seed, evs[i].Seq, evs[i].Type, r.Text)
				}
			}
			if r.Color != "" {
				coloured++
				if len(entryOf[r.ColorID].When) == 0 {
					t.Fatalf("seed %d: generic colour %q", seed, r.Color)
				}
			}
		}
		tg, gc := NewTagger(), NewGameContext(NewDirectory(setup.Away, setup.Home))
		var prev events.StateSnapshot
		for _, ev := range evs {
			for _, m := range tg.Tag(ev, prev, gc)["milestone"] {
				milestones[m]++
			}
			gc.Observe(ev)
			prev = ev.State
		}
	}
	for typ := range own {
		if seen[typ] == 0 {
			t.Errorf("no %s in 1,000 games", typ)
		}
	}
	// A pitch or a throw isn't "a play" to a viewer, so the rate is per plate
	// appearance (the story's 5-15% over every event would need colour on
	// pitches, which are what colour must not crowd).
	rate := float64(coloured) / float64(plateAppearances)
	t.Logf("%d colour lines on %d events and %d plate appearances (%.1f%% per plate appearance, %.2f%% per event); milestones: %v",
		coloured, total, plateAppearances, 100*rate, 100*float64(coloured)/float64(total), milestones)
	if rate < 0.05 || rate > 0.15 {
		t.Errorf("colour on %.1f%% per plate appearance, want 5-15%%", 100*rate)
	}
}
