package state

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// newState is a game in progress: top of the first, nobody on. The away
// lineup is a1..a9 (pitcher a9), the home lineup h1..h9 (pitcher h9).
func newState() GameState {
	s := GameState{Innings: 9, Inning: 1, Half: Top}
	for i := range domain.LineupSize {
		s.Lineups[Away][i] = domain.PlayerID(fmt.Sprintf("a%d", i+1))
		s.Lineups[Home][i] = domain.PlayerID(fmt.Sprintf("h%d", i+1))
	}
	s.Pitcher[Away].ID, s.Pitcher[Home].ID = "a9", "h9"
	return s
}

// on puts runners on the given bases ("" = empty), charged to the pitcher.
func on(s *GameState, first, second, third domain.PlayerID) {
	for i, id := range []domain.PlayerID{first, second, third} {
		s.Bases[i] = RunnerRef{}
		if id != "" {
			s.Bases[i] = RunnerRef{PlayerID: id, ResponsiblePitcher: s.PitcherID()}
		}
	}
}

func TestApplyPitch(t *testing.T) {
	tests := []struct {
		balls, strikes int
		result         events.PitchResult
		wantB, wantS   int
		want           PAEnd
	}{
		{0, 2, events.ResultFoul, 0, 2, PAContinues}, // foul with two strikes: no change
		{1, 1, events.ResultFoul, 1, 2, PAContinues},
		{0, 0, events.ResultFoul, 0, 1, PAContinues},
		{3, 1, events.ResultBall, 4, 1, PAWalk},
		{2, 2, events.ResultBall, 3, 2, PAContinues},
		{1, 2, events.ResultSwingingStrike, 1, 3, PAStrikeout},
		{3, 2, events.ResultCalledStrike, 3, 3, PAStrikeout},
		{0, 1, events.ResultCalledStrike, 0, 2, PAContinues},
		{2, 0, events.ResultHBP, 2, 0, PAHitByPitch},
		{1, 1, events.ResultInPlay, 1, 1, PAInPlay},
	}
	for _, tt := range tests {
		s := newState()
		s.Balls, s.Strikes = tt.balls, tt.strikes
		got, err := s.ApplyPitch(tt.result)
		if err != nil || got != tt.want || s.Balls != tt.wantB || s.Strikes != tt.wantS {
			t.Errorf("%d-%d %s: got %v %d-%d (%v), want %v %d-%d",
				tt.balls, tt.strikes, tt.result, got, s.Balls, s.Strikes, err, tt.want, tt.wantB, tt.wantS)
		}
	}
	s := newState()
	if _, err := s.ApplyPitch("knuckle_curve"); err == nil {
		t.Error("unknown result accepted")
	}
}

// Ball four and HBP move only forced runners, for all eight base states.
func TestForcedAdvancement(t *testing.T) {
	tests := []struct {
		bases     string // occupied bases, e.g. "1_3"
		wantBases [3]domain.PlayerID
		wantRuns  int
	}{
		{"___", [3]domain.PlayerID{"a1", "", ""}, 0},
		{"1__", [3]domain.PlayerID{"a1", "r1", ""}, 0},
		{"_2_", [3]domain.PlayerID{"a1", "r2", ""}, 0},
		{"__3", [3]domain.PlayerID{"a1", "", "r3"}, 0},
		{"12_", [3]domain.PlayerID{"a1", "r1", "r2"}, 0},
		{"1_3", [3]domain.PlayerID{"a1", "r1", "r3"}, 0},
		{"_23", [3]domain.PlayerID{"a1", "r2", "r3"}, 0},
		{"123", [3]domain.PlayerID{"a1", "r1", "r2"}, 1}, // forced in from third
	}
	for _, tt := range tests {
		s := newState()
		var r [3]domain.PlayerID
		for i, c := range tt.bases {
			if c != '_' {
				r[i] = domain.PlayerID(fmt.Sprintf("r%d", i+1))
			}
		}
		on(&s, r[0], r[1], r[2])
		plan, err := s.ApplyPlay(Play{Moves: ForcedMoves(s.Bases)}, "a1")
		if err != nil {
			t.Fatalf("%s: %v", tt.bases, err)
		}
		if s.Runners() != tt.wantBases || plan.Runs != tt.wantRuns || s.Score[Away] != tt.wantRuns {
			t.Errorf("%s: bases %v runs %d, want %v runs %d", tt.bases, s.Runners(), plan.Runs, tt.wantBases, tt.wantRuns)
		}
		if tt.wantRuns == 1 && (plan.Steps[0].Run.BatterID != "a1" || !plan.Steps[0].Run.Earned) {
			t.Errorf("bases-loaded walk: run %+v, want an earned run with the RBI", plan.Steps[0].Run)
		}
	}
}

func TestApplyPlay(t *testing.T) {
	tests := []struct {
		name      string
		outs      int
		bases     [3]domain.PlayerID
		play      Play
		wantRuns  int
		wantOuts  int
		wantBases [3]domain.PlayerID
		wantNull  int
	}{
		{
			name: "DP ends the inning: the runner who crossed doesn't score", outs: 1,
			bases: [3]domain.PlayerID{"r1", "", "r3"},
			play: Play{NoRBI: true, Moves: []RunnerMove{
				{From: 3, To: 4}, {From: 1, To: 2, Out: true, Force: true}, {From: 0, To: 1, Out: true},
			}},
			wantRuns: 0, wantOuts: 3, wantNull: 1,
		},
		{
			// Regression (found by E2.9's independent checker): the runner from
			// second must not land on third, where the cancelled runner still is.
			name: "bases-loaded DP ends the inning: nobody moves but the outs", outs: 1,
			bases: [3]domain.PlayerID{"r1", "r2", "r3"},
			play: Play{NoRBI: true, Moves: []RunnerMove{
				{From: 3, To: 4}, {From: 2, To: 3}, {From: 1, To: 2, Out: true, Force: true}, {From: 0, To: 1, Out: true},
			}},
			wantRuns: 0, wantOuts: 3, wantNull: 1,
		},
		{
			name: "DP with nobody out: the run scores", outs: 0,
			bases: [3]domain.PlayerID{"r1", "", "r3"},
			play: Play{NoRBI: true, Moves: []RunnerMove{
				{From: 3, To: 4}, {From: 1, To: 2, Out: true, Force: true}, {From: 0, To: 1, Out: true},
			}},
			wantRuns: 1, wantOuts: 2,
		},
		{
			name: "sac fly with one out scores the runner from third", outs: 1,
			bases:    [3]domain.PlayerID{"", "", "r3"},
			play:     Play{Moves: []RunnerMove{{From: 0, To: 1, Out: true}, {From: 3, To: 4}}},
			wantRuns: 1, wantOuts: 2,
		},
		{
			name: "fly out for the third out: the tagging runner can't score", outs: 2,
			bases:    [3]domain.PlayerID{"", "", "r3"},
			play:     Play{Moves: []RunnerMove{{From: 0, To: 1, Out: true}, {From: 3, To: 4}}},
			wantRuns: 0, wantOuts: 3, wantBases: [3]domain.PlayerID{"", "", "r3"},
		},
		{
			name: "run scores before a non-force third out (runner thrown out at third)", outs: 2,
			bases: [3]domain.PlayerID{"", "r2", "r3"},
			play: Play{Moves: []RunnerMove{
				{From: 3, To: 4}, {From: 2, To: 3, Out: true}, {From: 0, To: 1},
			}},
			wantRuns: 1, wantOuts: 3,
		},
		{
			name: "double: runners from second and third score", outs: 0,
			bases: [3]domain.PlayerID{"r1", "r2", "r3"},
			play: Play{Moves: []RunnerMove{
				{From: 3, To: 4}, {From: 2, To: 4}, {From: 1, To: 3}, {From: 0, To: 2},
			}},
			wantRuns: 2, wantOuts: 0, wantBases: [3]domain.PlayerID{"", "a1", "r1"},
		},
		{
			name: "doubled off first on a line drive", outs: 0,
			bases:    [3]domain.PlayerID{"r1", "", ""},
			play:     Play{Moves: []RunnerMove{{From: 0, To: 1, Out: true}, {From: 1, To: 1, Out: true}}},
			wantOuts: 2,
		},
		{
			name: "error: the run is unearned", outs: 0,
			bases:    [3]domain.PlayerID{"", "", "r3"},
			play:     Play{Unearned: true, NoRBI: true, Moves: []RunnerMove{{From: 3, To: 4}, {From: 0, To: 1}}},
			wantRuns: 1, wantBases: [3]domain.PlayerID{"a1", "", ""},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newState()
			s.Outs = tt.outs
			on(&s, tt.bases[0], tt.bases[1], tt.bases[2])
			plan, err := s.ApplyPlay(tt.play, "a1")
			if err != nil {
				t.Fatal(err)
			}
			if s.Score[Away] != tt.wantRuns || plan.Runs != tt.wantRuns || s.Outs != tt.wantOuts || plan.Nullified != tt.wantNull {
				t.Errorf("runs %d (plan %d) outs %d nullified %d; want runs %d outs %d nullified %d",
					s.Score[Away], plan.Runs, s.Outs, plan.Nullified, tt.wantRuns, tt.wantOuts, tt.wantNull)
			}
			if tt.wantOuts < 3 && s.Runners() != tt.wantBases {
				t.Errorf("bases %v, want %v", s.Runners(), tt.wantBases)
			}
			if tt.wantNull > 0 && (s.Bases[2].PlayerID != "r3" || s.Bases[1].PlayerID != tt.bases[1]) {
				t.Errorf("bases %v, want %v", s.Runners(), tt.wantBases)
			}
			if s.Pitcher[Home].RunsAllowed != tt.wantRuns || s.Pitcher[Home].OutsRecorded != tt.wantOuts-tt.outs {
				t.Errorf("pitcher %+v", s.Pitcher[Home])
			}
		})
	}
}

func TestErrorRunsAreUnearnedWithoutRBI(t *testing.T) {
	s := newState()
	on(&s, "", "", "r3")
	plan, _ := s.ApplyPlay(Play{Unearned: true, NoRBI: true, Moves: []RunnerMove{{From: 3, To: 4}, {From: 0, To: 1}}}, "a1")
	if r := plan.Steps[0].Run; r.Earned || r.BatterID != "" || r.ResponsiblePitcherID != "h9" {
		t.Errorf("run = %+v", r)
	}
}

func TestInvalidPlayLeavesStateUnchanged(t *testing.T) {
	tests := map[string]struct {
		outs  int
		bases [3]domain.PlayerID
		moves []RunnerMove
		want  string
	}{
		"no runner on the base":   {0, [3]domain.PlayerID{}, []RunnerMove{{From: 2, To: 3}, {From: 0, To: 1}}, "no runner on base 2"},
		"two runners on one base": {0, [3]domain.PlayerID{"r1", "r2", ""}, []RunnerMove{{From: 1, To: 2}}, "already occupied"},
		"more than three outs":    {2, [3]domain.PlayerID{"r1", "", ""}, []RunnerMove{{From: 1, To: 2, Out: true}, {From: 0, To: 1, Out: true}}, "outs"},
		"runner moves twice":      {0, [3]domain.PlayerID{"r1", "", ""}, []RunnerMove{{From: 1, To: 2}, {From: 2, To: 3}}, "moves twice"},
		"batter moves twice":      {0, [3]domain.PlayerID{}, []RunnerMove{{From: 0, To: 1}, {From: 0, To: 2}}, "moves twice"},
		"backwards":               {0, [3]domain.PlayerID{"", "r2", ""}, []RunnerMove{{From: 2, To: 1}}, "not a valid move"},
		"off the field":           {0, [3]domain.PlayerID{}, []RunnerMove{{From: 0, To: 5}}, "not a valid move"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := newState()
			s.Outs = tt.outs
			on(&s, tt.bases[0], tt.bases[1], tt.bases[2])
			before := s.Clone()
			_, err := s.ApplyPlay(Play{Moves: tt.moves}, "a1")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
			if !reflect.DeepEqual(s, before) {
				t.Error("a rejected play changed the state")
			}
		})
	}
}

// bottom9 is the bottom of the ninth, tied 3-3.
func bottom9() GameState {
	s := newState()
	s.Inning, s.Half = 9, Bottom
	s.Score = [2]int{3, 3}
	return s
}

func TestWalkOff(t *testing.T) {
	t.Run("single with a runner on third: exactly one run", func(t *testing.T) {
		s := bottom9()
		on(&s, "r1", "", "r3")
		plan, err := s.ApplyPlay(Play{Moves: []RunnerMove{{From: 3, To: 4}, {From: 1, To: 3}, {From: 0, To: 1}}}, "h1")
		if err != nil {
			t.Fatal(err)
		}
		if !plan.WalkOff || s.Score != [2]int{3, 4} || len(plan.Steps) != 1 || !s.Over || !s.WalkOff {
			t.Errorf("walk-off %v score %v steps %d over %v", plan.WalkOff, s.Score, len(plan.Steps), s.Over)
		}
		if got := s.LineScore[Home]; len(got) != 1 || got[0] != 1 {
			t.Errorf("line score %v", got)
		}
	})
	t.Run("grand slam: all four runs count", func(t *testing.T) {
		s := bottom9()
		on(&s, "r1", "r2", "r3")
		plan, err := s.ApplyPlay(Play{HomeRun: true, Moves: []RunnerMove{
			{From: 3, To: 4}, {From: 2, To: 4}, {From: 1, To: 4}, {From: 0, To: 4},
		}}, "h1")
		if err != nil || !plan.WalkOff || plan.Runs != 4 || s.Score != [2]int{3, 7} {
			t.Errorf("err %v walk-off %v runs %d score %v", err, plan.WalkOff, plan.Runs, s.Score)
		}
	})
	t.Run("bases-loaded walk forces in the winning run", func(t *testing.T) {
		s := bottom9()
		on(&s, "r1", "r2", "r3")
		plan, _ := s.ApplyPlay(Play{Moves: ForcedMoves(s.Bases)}, "h1")
		if !plan.WalkOff || s.Score != [2]int{3, 4} {
			t.Errorf("walk-off %v score %v", plan.WalkOff, s.Score)
		}
	})
	t.Run("third out at first beats the runner home: no walk-off", func(t *testing.T) {
		s := bottom9()
		s.Outs = 2
		on(&s, "", "", "r3")
		plan, _ := s.ApplyPlay(Play{Moves: []RunnerMove{{From: 3, To: 4}, {From: 0, To: 1, Out: true}}}, "h1")
		if plan.WalkOff || s.Score != [2]int{3, 3} || s.Outs != 3 {
			t.Errorf("walk-off %v score %v outs %d", plan.WalkOff, s.Score, s.Outs)
		}
	})
	t.Run("no walk-off before the ninth", func(t *testing.T) {
		s := bottom9()
		s.Inning = 8
		on(&s, "r1", "", "r3")
		plan, _ := s.ApplyPlay(Play{Moves: []RunnerMove{{From: 3, To: 4}, {From: 1, To: 3}, {From: 0, To: 1}}}, "h1")
		if plan.WalkOff || len(plan.Steps) != 3 {
			t.Errorf("walk-off %v steps %d", plan.WalkOff, len(plan.Steps))
		}
	})
}

func TestGameOverAfterHalf(t *testing.T) {
	tests := []struct {
		inning    int
		half      Half
		away, hom int
		want      bool
	}{
		{9, Top, 2, 3, true},     // home leads after the top of the 9th: no bottom half
		{9, Top, 3, 2, false},    // home bats
		{9, Top, 3, 3, false},    // tied: home bats
		{8, Top, 0, 5, false},    // not the ninth yet
		{9, Bottom, 4, 3, true},  // away wins
		{9, Bottom, 3, 3, false}, // extras
		{12, Bottom, 5, 4, true}, // after a full extra inning with a leader
		{12, Top, 5, 4, false},   // home still bats in the 12th
	}
	for _, tt := range tests {
		s := newState()
		s.Inning, s.Half, s.Score = tt.inning, tt.half, [2]int{tt.away, tt.hom}
		if got := s.GameOverAfterHalf(); got != tt.want {
			t.Errorf("inning %d %s %d-%d: over = %v, want %v", tt.inning, tt.half, tt.away, tt.hom, got, tt.want)
		}
	}
}

func TestHalfInningTransitions(t *testing.T) {
	s := newState()
	s.Outs = 3
	s.HalfRuns, s.HalfHits = 2, 3
	on(&s, "r1", "", "r3")
	if lob := s.EndHalf(); lob != 2 {
		t.Errorf("left on base = %d", lob)
	}
	if s.Outs != 3 || s.Runners() != [3]domain.PlayerID{} || len(s.LineScore[Away]) != 1 || s.LineScore[Away][0] != 2 {
		t.Errorf("after EndHalf: outs %d bases %v line %v", s.Outs, s.Runners(), s.LineScore)
	}
	s.StartNextHalf(false)
	if s.Inning != 1 || s.Half != Bottom || s.Outs != 0 || s.HalfRuns != 0 || s.HalfHits != 0 {
		t.Errorf("after StartNextHalf: %d %s outs %d", s.Inning, s.Half, s.Outs)
	}
	s.EndHalf()
	s.StartNextHalf(false)
	if s.Inning != 2 || s.Half != Top {
		t.Errorf("want top of the 2nd, got %d %s", s.Inning, s.Half)
	}
}

func TestAutomaticRunner(t *testing.T) {
	s := newState()
	s.Inning, s.Half = 9, Bottom
	s.BatterIdx[Away] = 4 // a5 leads off the 10th, so a4 made the last out
	if r := s.StartNextHalf(true); r.PlayerID != "a4" || s.Bases[1] != r || r.ResponsiblePitcher != "" {
		t.Errorf("auto runner %+v on %v", r, s.Runners())
	}
	// An automatic runner's run is unearned.
	plan, _ := s.ApplyPlay(Play{Moves: []RunnerMove{{From: 2, To: 4}, {From: 0, To: 2}}}, "a5")
	if r := plan.Steps[0].Run; r == nil || r.Earned {
		t.Errorf("auto runner's run = %+v, want unearned", r)
	}

	off := newState()
	off.Inning, off.Half = 9, Bottom
	if r := off.StartNextHalf(false); !r.Empty() || !off.Bases[1].Empty() {
		t.Error("runner placed with the rule off")
	}
	reg := newState()
	reg.Inning, reg.Half = 3, Bottom
	if r := reg.StartNextHalf(true); !r.Empty() {
		t.Error("runner placed in regulation")
	}
}

func TestEndPAWrapsTheLineup(t *testing.T) {
	s := newState()
	s.BatterIdx[Away] = 8 // the pitcher bats ninth
	if s.BatterID() != "a9" {
		t.Fatalf("batter %s", s.BatterID())
	}
	s.Balls, s.Strikes = 3, 2
	s.EndPA()
	if s.BatterID() != "a1" || s.Balls != 0 || s.Strikes != 0 || s.Pitcher[Home].BattersFaced != 1 {
		t.Errorf("after EndPA: batter %s count %d-%d", s.BatterID(), s.Balls, s.Strikes)
	}
}

func TestCloneIsDeep(t *testing.T) {
	s := newState()
	s.LineScore[Away] = []int{1, 0}
	c := s.Clone()
	c.LineScore[Away][0] = 9
	c.Bases[0] = RunnerRef{PlayerID: "x"}
	if s.LineScore[Away][0] != 1 || !s.Bases[0].Empty() {
		t.Error("Clone shares memory with the original")
	}
}

func TestBattingSide(t *testing.T) {
	tests := []struct{ bats, throws, want domain.Hand }{
		{domain.HandS, domain.HandR, domain.HandL},
		{domain.HandS, domain.HandL, domain.HandR},
		{domain.HandR, domain.HandR, domain.HandR},
		{domain.HandL, domain.HandR, domain.HandL},
	}
	for _, tt := range tests {
		if got := BattingSide(tt.bats, tt.throws); got != tt.want {
			t.Errorf("BattingSide(%s, %s) = %s, want %s", tt.bats, tt.throws, got, tt.want)
		}
	}
}

// The batter-runner thrown out stretching a hit (after reaching first) as
// the third out is a timing play: a run that crossed before it counts
// (E2b.4). Out before reaching first, it doesn't.
func TestBatterOutStretchingIsATimingPlay(t *testing.T) {
	setup := func() GameState {
		s := GameState{Innings: 9, Inning: 4, Half: Top, Outs: 2}
		s.Bases[2] = RunnerRef{PlayerID: "r3", ResponsiblePitcher: "p"}
		return s
	}
	s := setup()
	plan, err := s.PlanPlay(Play{Moves: []RunnerMove{{From: 3, To: 4}, {From: 0, To: 2, Out: true}}}, "b")
	if err != nil || plan.Runs != 1 || plan.Nullified != 0 {
		t.Errorf("out at second stretching: %+v, %v", plan, err)
	}
	s = setup()
	plan, err = s.PlanPlay(Play{Moves: []RunnerMove{{From: 3, To: 4}, {From: 0, To: 1, Out: true}}}, "b")
	if err != nil || plan.Runs != 0 || plan.Nullified != 1 {
		t.Errorf("out at first: %+v, %v", plan, err)
	}
}
