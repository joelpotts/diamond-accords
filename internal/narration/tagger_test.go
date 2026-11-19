package narration

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
)

// testDir is a Directory with chosen batting and throwing hands.
type testDir map[domain.PlayerID][2]string // id → {bats, throws}

func (d testDir) Person(id domain.PlayerID) *Person {
	h, ok := d[id]
	if !ok {
		return nil
	}
	return &Person{ID: string(id), Last: string(id), Bats: h[0], Throws: h[1]}
}
func (testDir) Team(int) Team       { return Team{} }
func (testDir) Catcher(int) *Person { return nil }

var dir = testDir{
	"rhb": {"R", "R"}, "lhb": {"L", "L"}, "shb": {"S", "R"},
	"rhp": {"R", "R"}, "lhp": {"L", "L"},
}

// st builds a state: inning, half, outs, count, bases ("" empty), score.
func st(inning int, half events.Half, outs, balls, strikes int, bases [3]domain.PlayerID, away, home int) events.StateSnapshot {
	return events.StateSnapshot{Inning: inning, Half: half, Outs: outs, Balls: balls, Strikes: strikes,
		Bases: events.Bases(bases), Score: events.Score{Away: away, Home: home}, BatterID: "rhb", PitcherID: "rhp"}
}

var empty = [3]domain.PlayerID{}

func ev(p events.Payload, after events.StateSnapshot) events.Event {
	return events.Event{Type: p.EventType(), Payload: p, State: after}
}

func tag(e events.Event, prev events.StateSnapshot, gc *GameContext) Tags {
	return NewTagger().Tag(e, prev, gc)
}

// want checks that every listed key=value is present and every !key=value absent.
func want(t *testing.T, got Tags, present map[string][]string, absent map[string][]string) {
	t.Helper()
	for k, vs := range present {
		for _, v := range vs {
			if !got.Has(k, v) {
				t.Errorf("missing %s=%s in %v", k, v, got)
			}
		}
	}
	for k, vs := range absent {
		for _, v := range vs {
			if got.Has(k, v) {
				t.Errorf("unexpected %s=%s in %v", k, v, got)
			}
		}
	}
}

func ballEv(batter, pitcher domain.PlayerID, ht events.HitType, q events.Quality, spray float64) events.BallInPlay {
	return events.BallInPlay{BatterID: batter, PitcherID: pitcher, HitType: ht, Quality: q, Spray: spray, Zone: "left_center_gap"}
}

func TestBallTags(t *testing.T) {
	s := st(3, events.Top, 0, 1, 1, empty, 0, 0)
	tests := []struct {
		name string
		p    events.BallInPlay
		want map[string][]string
	}{
		// The story's example.
		{"RHB liner pulled", ballEv("rhb", "rhp", events.LineDrive, events.QualitySolid, -22.5),
			map[string][]string{"hit_type": {"liner"}, "quality": {"solid"}, "direction": {"pull"}, "zone": {"left_center_gap"}}},
		{"LHB to left field is oppo", ballEv("lhb", "rhp", events.FlyBall, events.QualityUnder, -22.5),
			map[string][]string{"hit_type": {"fly"}, "direction": {"oppo"}}},
		{"straightaway is center", ballEv("rhb", "rhp", events.GroundBall, events.QualityTopped, 14),
			map[string][]string{"hit_type": {"grounder"}, "direction": {"center"}}},
		{"switch hitter vs LHP bats right", ballEv("shb", "lhp", events.PopUp, events.QualityWeak, -30),
			map[string][]string{"hit_type": {"popup"}, "direction": {"pull"}}},
		{"switch hitter vs RHP bats left", ballEv("shb", "rhp", events.LineDrive, events.QualityBarrel, -30),
			map[string][]string{"direction": {"oppo"}, "quality": {"barrel"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want(t, tag(ev(tt.p, s), s, NewGameContext(dir)), tt.want, nil)
		})
	}
}

// The play's events after ball_in_play carry the ball's tags; the next
// plate appearance doesn't.
func TestBallTagsCarryThroughThePlay(t *testing.T) {
	s := st(3, events.Top, 0, 0, 0, empty, 0, 0)
	gc := NewGameContext(dir)
	b := ev(ballEv("rhb", "rhp", events.LineDrive, events.QualitySolid, -22.5), s)
	gc.Observe(b)
	hit := ev(events.Hit{BatterID: "rhb", Kind: events.Double}, s)
	want(t, tag(hit, s, gc), map[string][]string{"quality": {"solid"}, "hit_type": {"liner"}, "direction": {"pull"}}, nil)

	gc.Observe(ev(events.PlateAppearanceStart{BatterID: "lhb"}, s))
	if got := tag(ev(events.Walk{BatterID: "lhb"}, s), s, gc); got.Value("quality") != "" {
		t.Errorf("ball tags leaked into the next PA: %v", got)
	}
}

func TestDistanceBand(t *testing.T) {
	s := st(2, events.Top, 0, 0, 0, empty, 0, 0)
	for ft, band := range map[float64]string{150: "short", 250: "medium", 350: "deep", 420: "very_deep", 450: "moonshot"} {
		got := tag(ev(events.HomeRun{BatterID: "rhb", Distance: ft}, s), s, NewGameContext(dir))
		if got.Value("distance_band") != band {
			t.Errorf("%v ft: %v", ft, got["distance_band"])
		}
	}
	if got := tag(ev(events.Hit{BatterID: "rhb"}, s), s, NewGameContext(dir)); got.Value("distance_band") != "" {
		t.Error("distance band without a distance")
	}
}

func pitchEv(result events.PitchResult, before, after events.Count, s events.StateSnapshot) events.Event {
	return ev(events.Pitch{BatterID: "rhb", PitcherID: "rhp", PitchKind: domain.PitchFourSeam, Result: result,
		CountBefore: before, CountAfter: after}, s)
}

func TestCount(t *testing.T) {
	c := func(b, s int) events.Count { return events.Count{Balls: b, Strikes: s} }

	t.Run("1-1 called strike", func(t *testing.T) {
		got := tag(pitchEv(events.ResultCalledStrike, c(1, 1), c(1, 2), st(1, events.Top, 0, 1, 2, empty, 0, 0)),
			st(1, events.Top, 0, 1, 1, empty, 0, 0), NewGameContext(dir))
		want(t, got, map[string][]string{"count": {"1-1"}, "count_after": {"1-2"}, "pitch_kind": {"four_seam"}},
			map[string][]string{"situation": {"two_strikes"}})
	})
	t.Run("1-2 pitch has two strikes", func(t *testing.T) {
		got := tag(pitchEv(events.ResultBall, c(1, 2), c(2, 2), st(1, events.Top, 0, 2, 2, empty, 0, 0)),
			st(1, events.Top, 0, 1, 2, empty, 0, 0), NewGameContext(dir))
		want(t, got, map[string][]string{"situation": {"two_strikes"}}, nil)
	})
	t.Run("strike three on 1-2", func(t *testing.T) {
		gc := NewGameContext(dir)
		before := st(1, events.Top, 0, 1, 2, empty, 0, 0)
		after := st(1, events.Top, 0, 1, 3, empty, 0, 0) // the engine shows 3 strikes until the PA ends
		p := pitchEv(events.ResultSwingingStrike, c(1, 2), c(1, 3), after)
		pt := tag(p, before, gc)
		gc.Observe(p)
		k := ev(events.Strikeout{BatterID: "rhb", PitcherID: "rhp", Swinging: true}, st(1, events.Top, 1, 1, 3, empty, 0, 0))
		kt := tag(k, after, gc)
		for name, got := range map[string]Tags{"pitch": pt, "strikeout": kt} {
			if got.Value("count") != "1-2" || len(got["count_after"]) != 0 || !got.Has("situation", "two_strikes") {
				t.Errorf("%s: count %v count_after %v situation %v", name, got["count"], got["count_after"], got["situation"])
			}
		}
	})
	t.Run("ball four never shows 4 balls", func(t *testing.T) {
		gc := NewGameContext(dir)
		p := pitchEv(events.ResultBall, c(3, 1), c(4, 1), st(1, events.Top, 0, 4, 1, empty, 0, 0))
		if got := tag(p, st(1, events.Top, 0, 3, 1, empty, 0, 0), gc); len(got["count_after"]) != 0 {
			t.Errorf("count_after %v", got["count_after"])
		}
		gc.Observe(p)
		w := tag(ev(events.Walk{BatterID: "rhb"}, st(1, events.Top, 0, 4, 1, empty, 0, 0)), st(1, events.Top, 0, 4, 1, empty, 0, 0), gc)
		if w.Value("count") != "3-1" || len(w["count_after"]) != 0 {
			t.Errorf("walk count %v / %v", w["count"], w["count_after"])
		}
	})
}

func TestOutsRunnersInning(t *testing.T) {
	prev := st(4, events.Bottom, 1, 0, 0, [3]domain.PlayerID{"a", "", "b"}, 0, 0)
	got := tag(ev(events.RunnerAdvance{RunnerID: "a", From: 1, To: 2, Out: true}, st(4, events.Bottom, 2, 0, 0, empty, 0, 0)), prev, NewGameContext(dir))
	want(t, got, map[string][]string{"outs": {"1"}, "outs_after": {"2"}, "runners_on": {"2"}, "half": {"bottom"}, "inning_phase": {"middle"}}, nil)
	for inning, phase := range map[int]string{1: "early", 3: "early", 4: "middle", 7: "late", 9: "late", 10: "extras"} {
		s := st(inning, events.Top, 0, 0, 0, empty, 0, 0)
		if got := tag(ev(events.InningStart{Inning: inning, Half: events.Top}, s), s, NewGameContext(dir)); got.Value("inning_phase") != phase {
			t.Errorf("inning %d: %v", inning, got["inning_phase"])
		}
	}
}

func TestSituation(t *testing.T) {
	r2 := [3]domain.PlayerID{"", "x", ""}
	loaded := [3]domain.PlayerID{"x", "y", "z"}
	pa := func(prev events.StateSnapshot) Tags {
		return tag(ev(events.PlateAppearanceStart{BatterID: "rhb"}, prev), prev, NewGameContext(dir))
	}
	tests := []struct {
		name        string
		prev        events.StateSnapshot
		has, hasNot []string
	}{
		{"bases empty", st(2, events.Top, 0, 0, 0, empty, 0, 0), []string{"bases_empty"}, []string{"runners_on", "risp"}},
		{"bases loaded, two out", st(2, events.Top, 2, 0, 0, loaded, 0, 0), []string{"bases_loaded", "runners_on", "risp", "rbi_opportunity", "two_outs"}, []string{"bases_empty"}},
		{"runner on first only", st(2, events.Top, 0, 0, 0, [3]domain.PlayerID{"x"}, 0, 0), []string{"runners_on"}, []string{"risp", "rbi_opportunity"}},
		// The story's example: bottom 9th, tied, runner on second.
		{"walk-off chance", st(9, events.Bottom, 1, 0, 0, r2, 3, 3), []string{"walkoff_chance", "risp", "late_close"}, nil},
		{"down one, runner on: winning run at the plate", st(9, events.Bottom, 0, 0, 0, r2, 4, 3), []string{"walkoff_chance"}, nil},
		{"down two, bases empty: no", st(9, events.Bottom, 0, 0, 0, empty, 5, 3), nil, []string{"walkoff_chance", "late_close"}},
		{"top of the 9th: no", st(9, events.Top, 0, 0, 0, r2, 3, 3), []string{"late_close"}, []string{"walkoff_chance"}},
		{"home ahead: no", st(9, events.Bottom, 0, 0, 0, r2, 2, 3), nil, []string{"walkoff_chance"}},
		{"not late", st(6, events.Top, 0, 0, 0, empty, 3, 3), nil, []string{"late_close"}},
		{"blowout", st(5, events.Top, 0, 0, 0, empty, 9, 1), []string{"blowout"}, nil},
		{"no blowout at 6", st(5, events.Top, 0, 0, 0, empty, 7, 1), nil, []string{"blowout"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want(t, pa(tt.prev), map[string][]string{"situation": tt.has}, map[string][]string{"situation": tt.hasNot})
		})
	}
	full := tag(pitchEv(events.ResultFoul, events.Count{Balls: 3, Strikes: 2}, events.Count{Balls: 3, Strikes: 2}, st(1, events.Top, 0, 3, 2, empty, 0, 0)),
		st(1, events.Top, 0, 3, 2, empty, 0, 0), NewGameContext(dir))
	want(t, full, map[string][]string{"situation": {"full_count", "two_strikes"}}, nil)
	if got := tag(ev(events.GameStart{}, st(1, events.Top, 0, 0, 0, empty, 0, 0)), st(1, events.Top, 0, 0, 0, empty, 0, 0), NewGameContext(dir)); len(got["situation"]) != 0 {
		t.Errorf("game_start has situation %v", got["situation"])
	}
}

func TestResults(t *testing.T) {
	// run tags a run_scored in a plate appearance that began at paStart.
	run := func(paStart, prev, after events.StateSnapshot) Tags {
		gc := NewGameContext(dir)
		gc.Observe(ev(events.PlateAppearanceStart{BatterID: "rhb"}, paStart))
		return tag(ev(events.RunScored{RunnerID: "x"}, after), prev, gc)
	}
	tests := []struct {
		name                 string
		paStart, prev, after events.StateSnapshot
		has, hasNot          []string
	}{
		{"tying run", st(5, events.Top, 0, 0, 0, empty, 2, 3), st(5, events.Top, 0, 0, 0, empty, 2, 3), st(5, events.Top, 0, 0, 0, empty, 3, 3),
			[]string{"game_tying"}, []string{"go_ahead", "lead_change"}},
		{"go-ahead from a tie", st(5, events.Top, 0, 0, 0, empty, 3, 3), st(5, events.Top, 0, 0, 0, empty, 3, 3), st(5, events.Top, 0, 0, 0, empty, 4, 3),
			[]string{"go_ahead"}, []string{"lead_change", "game_tying"}},
		// A two-run double from one run down: the second run swaps the lead.
		{"lead change", st(5, events.Top, 0, 0, 0, empty, 3, 4), st(5, events.Top, 0, 0, 0, empty, 4, 4), st(5, events.Top, 0, 0, 0, empty, 5, 4),
			[]string{"lead_change", "go_ahead"}, []string{"game_tying"}},
		{"insurance run", st(5, events.Top, 0, 0, 0, empty, 5, 3), st(5, events.Top, 0, 0, 0, empty, 5, 3), st(5, events.Top, 0, 0, 0, empty, 6, 3),
			nil, []string{"go_ahead", "lead_change", "game_tying"}},
		{"walk-off", st(9, events.Bottom, 1, 0, 0, empty, 3, 3), st(9, events.Bottom, 1, 0, 0, empty, 3, 3), st(9, events.Bottom, 1, 0, 0, empty, 3, 4),
			[]string{"walk_off", "go_ahead"}, nil},
		{"bottom 8 go-ahead is no walk-off", st(8, events.Bottom, 1, 0, 0, empty, 3, 3), st(8, events.Bottom, 1, 0, 0, empty, 3, 3), st(8, events.Bottom, 1, 0, 0, empty, 3, 4),
			[]string{"go_ahead"}, []string{"walk_off"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want(t, run(tt.paStart, tt.prev, tt.after), map[string][]string{"situation": tt.has}, map[string][]string{"situation": tt.hasNot})
		})
	}
	third := tag(ev(events.RunnerAdvance{RunnerID: "rhb", Out: true}, st(3, events.Top, 3, 0, 0, empty, 0, 0)), st(3, events.Top, 2, 0, 0, empty, 0, 0), NewGameContext(dir))
	want(t, third, map[string][]string{"situation": {"inning_over"}}, nil)
	ended := tag(ev(events.InningEnd{}, st(3, events.Top, 3, 0, 0, empty, 0, 0)), st(3, events.Top, 3, 0, 0, empty, 0, 0), NewGameContext(dir))
	want(t, ended, nil, map[string][]string{"situation": {"inning_over"}}) // already over before it
}

func TestMilestones(t *testing.T) {
	gc := NewGameContext(dir)
	top, bottom := st(1, events.Top, 0, 0, 0, empty, 0, 0), st(1, events.Bottom, 0, 0, 0, empty, 0, 0)
	step := func(e events.Event) Tags {
		got := tag(e, e.State, gc)
		gc.Observe(e)
		return got
	}
	first := step(ev(events.Hit{BatterID: "a1", Kind: events.Single}, top))
	want(t, first, map[string][]string{"milestone": {"first_hit_of_game", "team_first_hit", "player_first_hit"}}, nil)
	second := step(ev(events.HomeRun{BatterID: "a2"}, top))
	want(t, second, map[string][]string{"milestone": {"player_first_hit"}}, map[string][]string{"milestone": {"first_hit_of_game", "team_first_hit"}})
	again := step(ev(events.Hit{BatterID: "a1"}, top))
	if len(again["milestone"]) != 0 {
		t.Errorf("a1's second hit: %v", again["milestone"])
	}
	home := step(ev(events.Hit{BatterID: "h1"}, bottom))
	want(t, home, map[string][]string{"milestone": {"team_first_hit"}}, map[string][]string{"milestone": {"first_hit_of_game"}})

	// Strikeouts: the third in a half-inning, and a pitcher's 5th.
	step(ev(events.InningStart{Inning: 2, Half: events.Top}, top))
	k := func() Tags { return step(ev(events.Strikeout{BatterID: "a3", PitcherID: "p"}, top)) }
	if got := k(); len(got["milestone"]) != 0 {
		t.Errorf("first K: %v", got)
	}
	k()
	want(t, k(), map[string][]string{"milestone": {"third_k_of_inning"}}, nil)
	step(ev(events.InningStart{Inning: 3, Half: events.Top}, top))
	k()
	got := k() // the pitcher's 5th
	want(t, got, map[string][]string{"milestone": {"k_count_5"}}, map[string][]string{"milestone": {"third_k_of_inning"}})
}

func TestEndReason(t *testing.T) {
	s := st(9, events.Bottom, 3, 0, 0, empty, 3, 4)
	for _, tt := range []struct {
		p    events.GameEnd
		want string
	}{
		{events.GameEnd{Innings: 9}, "regulation"},
		{events.GameEnd{Innings: 12}, "extra_innings"},
		{events.GameEnd{Innings: 10, WalkOff: true}, "walk_off"},
	} {
		if got := tag(ev(tt.p, s), s, NewGameContext(dir)); got.Value("end_reason") != tt.want {
			t.Errorf("%+v: %v", tt.p, got["end_reason"])
		}
	}
}

func TestFlattenAndApply(t *testing.T) {
	tg := Tags{}
	tg.Add("situation", "two_outs", "risp", "risp")
	tg.Add("milestone", "first_hit_of_game")
	tg.Add("quality", "solid") // not flattened
	if got := tg.Flatten(); !slices.Equal(got, []string{"first_hit_of_game", "risp", "two_outs"}) {
		t.Errorf("Flatten = %v", got)
	}
	e := events.Event{Tags: []string{"ability", "risp"}}
	tg.ApplyTo(&e)
	if !slices.Equal(e.Tags, []string{"ability", "first_hit_of_game", "risp", "two_outs"}) {
		t.Errorf("merged tags = %v", e.Tags)
	}
	none := events.Event{}
	Tags{}.ApplyTo(&none)
	if none.Tags != nil {
		t.Errorf("no tags should stay nil, got %v", none.Tags)
	}
}

// Over 1,000 simulated games: every tag produced is in the schema, and
// tagging the same game twice gives identical tags.
func TestTaggerOverSimulatedGames(t *testing.T) {
	n := 1000
	if testing.Short() {
		n = 100
	}
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	schema := TagSchema()
	seen := map[string]map[string]bool{}
	tagGame := func(evs []events.Event, d Directory) []Tags {
		tg, gc := NewTagger(), NewGameContext(d)
		var prev events.StateSnapshot
		out := make([]Tags, len(evs))
		for i, e := range evs {
			out[i] = tg.Tag(e, prev, gc)
			gc.Observe(e)
			prev = e.State
		}
		return out
	}
	for seed := range uint64(n) {
		setup := enginetest.RandomSetup(seed, c)
		evs := enginetest.RunGame(t, setup)
		d := NewDirectory(setup.Away, setup.Home)
		first := tagGame(evs, d)
		if seed < 20 && !reflect.DeepEqual(first, tagGame(evs, d)) {
			t.Fatalf("seed %d: tags differ between runs", seed)
		}
		for i, tags := range first {
			for k, vs := range tags {
				allowed, ok := schema[k]
				if !ok {
					t.Fatalf("seed %d seq %d: tag key %q not in the schema", seed, evs[i].Seq, k)
				}
				for _, v := range vs {
					if !slices.Contains(allowed, v) {
						t.Fatalf("seed %d seq %d: %s=%q not in the schema", seed, evs[i].Seq, k, v)
					}
					if seen[k] == nil {
						seen[k] = map[string]bool{}
					}
					seen[k][v] = true
				}
			}
		}
	}
	// Report schema values never produced (margin and wind need later
	// stories; the rest should all appear).
	var never []string
	for k, vs := range schema {
		for _, v := range vs {
			if !seen[k][v] && k != "margin" && k != "wind" && k != "subtype" {
				never = append(never, fmt.Sprintf("%s=%s", k, v))
			}
		}
	}
	slices.Sort(never)
	if len(never) > 0 {
		t.Logf("schema values not produced in %d games: %v", n, never)
	}
}

// docs/narration.md documents every tag key.
func TestTagsAreDocumented(t *testing.T) {
	doc, err := os.ReadFile("../../docs/narration.md")
	if err != nil {
		t.Fatal(err)
	}
	for key := range TagSchema() {
		if !strings.Contains(string(doc), "`"+key+"`") {
			t.Errorf("docs/narration.md doesn't document the %q tag", key)
		}
	}
}

// The wind on one ball (E10.3): blowing out or in only when it pushes that
// ball 8 mph or more, carried to the play's outcome; grounders and balls
// it crosses get no direction. Other events keep the game's wind.
func TestTagWindPerBall(t *testing.T) {
	out := &events.Wind{Mph: 15, Dir: domain.WindOutToCF}
	at := func(w *events.Wind) events.StateSnapshot {
		s := st(3, events.Top, 0, 0, 0, empty, 0, 0)
		s.Wind = w
		return s
	}
	ball := func(la, spray float64) events.BallInPlay {
		return events.BallInPlay{BatterID: "rhb", PitcherID: "rhp", LaunchAngle: la, Spray: spray, HitType: events.FlyBall}
	}
	cases := []struct {
		name string
		w    *events.Wind
		b    events.BallInPlay
		want string // "" for no direction
	}{
		{"out, to center", out, ball(28, 0), "blowing_out"},
		{"in, to center", &events.Wind{Mph: 15, Dir: domain.WindInFromCF}, ball(28, 0), "blowing_in"},
		{"across, to center", &events.Wind{Mph: 15, Dir: domain.WindLToR}, ball(28, 0), ""},
		{"across, down the right-field line", &events.Wind{Mph: 15, Dir: domain.WindLToR}, ball(28, 44), "blowing_out"},
		{"a grounder", out, ball(5, 0), ""},
		{"too light", &events.Wind{Mph: 7, Dir: domain.WindOutToCF}, ball(28, 0), ""},
	}
	for _, c := range cases {
		gc := NewGameContext(dir)
		e := ev(c.b, at(c.w))
		got := tag(e, at(c.w), gc)
		for _, v := range []string{"blowing_out", "blowing_in", "crosswind"} {
			if got.Has("wind", v) != (v == c.want) {
				t.Errorf("%s: tags %v, want wind=%q", c.name, got["wind"], c.want)
			}
		}
		gc.Observe(e)
		outcome := tag(ev(events.Out{BatterID: "rhb", Kind: events.OutFly}, at(c.w)), at(c.w), gc)
		if c.want != "" && !outcome.Has("wind", c.want) {
			t.Errorf("%s: the out isn't tagged %s: %v", c.name, c.want, outcome["wind"])
		}
	}
	// A pitch keeps the game's wind.
	if got := tag(ev(events.Pitch{BatterID: "rhb", PitcherID: "rhp"}, at(out)), at(out), NewGameContext(dir)); !got.Has("wind", "blowing_out") || !got.Has("wind", "strong") {
		t.Errorf("a pitch in a 15 mph wind out: %v", got["wind"])
	}
}
