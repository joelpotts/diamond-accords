package bip

import (
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
)

// players is average players with some attributes set.
type players map[domain.PlayerID]map[domain.AttrID]float64

func (p players) Player(id domain.PlayerID) domain.Player { return fakeSource{}.Player(id) }
func (p players) Eff(id domain.PlayerID, a domain.AttrID) float64 {
	if v, ok := p[id][a]; ok {
		return v
	}
	return 50
}
func (players) Param(string) float64 { return 0 }

// runnerRace is a race with runners on bases (first, second, third; "" for
// empty), outs, players and rolls.
func runnerRace(bases [3]domain.PlayerID, outs int, ps players, r fieldRolls) *race {
	rc := testRace(r)
	rc.v.Bases, rc.v.Outs, rc.v.Players = bases, outs, ps
	rc.def = defense(rc.c, rc.v)
	rc.run = constants().BIP.Running
	return rc
}

// readsAt is the running stream's four draws, all at one value: 0.5 reads
// the race exactly.
func readsAt(x float64) [4]float64 { return [4]float64{x, x, x, x} }

func pos(rc *race, p domain.Position) int { return index(p) }

// A runner reads the race with an error that shrinks with BaseRunning,
// against a margin by base and outs only.
func TestDecide(t *testing.T) {
	rc := runnerRace([3]domain.PlayerID{}, 0, players{}, sure)
	good := runnerView{base: 1, br: 100, roll: 0.9}
	bad := runnerView{base: 1, br: 1, roll: 0.9}
	// The same lucky roll misleads a bad baserunner more.
	m := rc.goMargin(3, 0) - 0.3
	if rc.decide(good, m, 3, 0) || !rc.decide(bad, m, 3, 0) {
		t.Errorf("a 0.3 s short race: good %v, bad %v", rc.decide(good, m, 3, 0), rc.decide(bad, m, 3, 0))
	}
	exact := runnerView{base: 1, br: 50, roll: 0.5}
	if !rc.decide(exact, rc.goMargin(3, 1)+0.01, 3, 1) || rc.decide(exact, rc.goMargin(3, 1)-0.01, 3, 1) {
		t.Error("an exact read should go just past the margin and not before")
	}
	// Bolder with two outs going home.
	if !(rc.goMargin(4, 2) < rc.goMargin(4, 0)) {
		t.Error("two outs should send runners home more readily")
	}
}

// A run after a non-force third out doesn't count; one before it does.
func TestFinishTimingPlay(t *testing.T) {
	var p play
	p.add(state.RunnerMove{From: 3, To: 4}, 5)            // scores at 5 s
	p.add(state.RunnerMove{From: 2, To: 4}, 7)            // would score at 7 s
	p.add(state.RunnerMove{From: 1, To: 3, Out: true}, 6) // thrown out at third at 6 s: the third out
	p.add(state.RunnerMove{From: 0, To: 2}, 6.5)
	got := p.finish(2)
	want := []state.RunnerMove{{From: 3, To: 4}, {From: 1, To: 3, Out: true}, {From: 0, To: 2}}
	if !slices.Equal(got, want) {
		t.Fatalf("moves %v, want %v", got, want)
	}
	s := state.GameState{Innings: 9, Inning: 5, Half: state.Top, Outs: 2}
	s.Bases = [3]state.RunnerRef{{PlayerID: "r1"}, {PlayerID: "r2"}, {PlayerID: "r3"}}
	plan, err := s.PlanPlay(state.Play{Moves: got}, "b")
	if err != nil || plan.Runs != 1 || plan.Outs != 1 {
		t.Fatalf("plan %+v, %v: want the one run before the out", plan, err)
	}
	// A force out as the third out cancels the run, whenever it crossed.
	var f play
	f.add(state.RunnerMove{From: 3, To: 4}, 1)
	f.add(state.RunnerMove{From: 1, To: 2, Out: true, Force: true}, 3)
	f.add(state.RunnerMove{From: 0, To: 1}, 4)
	if plan, _ := s.PlanPlay(state.Play{Moves: f.finish(2)}, "b"); plan.Runs != 0 || plan.Nullified != 1 {
		t.Errorf("force third out: %+v", plan)
	}
}

// Scenario: a single to left with a runner on second. A fast runner
// against a weak arm scores; a slow one against a cannon is held (or
// thrown out trying).
func TestSingleRunnerOnSecond(t *testing.T) {
	bases := [3]domain.PlayerID{"", "r2", ""}
	lf := "f" + domain.PosLF.String()
	at := polar(240, -25)
	run := func(speed, arm float64) []state.RunnerMove {
		ps := players{"r2": {domain.Speed: speed, domain.BaseRunning: speed}, domain.PlayerID(lf): {domain.ArmStrength: arm}}
		rc := runnerRace(bases, 1, ps, sure)
		var pl play
		rc.hitRunners(&pl, rc.runners(readsAt(0.5)), 1, pos(rc, domain.PosLF), at, 2.6, false, 0)
		return pl.finish(1)
	}
	if fast := run(95, 10); !slices.Contains(fast, state.RunnerMove{From: 2, To: 4}) {
		t.Errorf("fast runner, weak arm: %v", fast)
	}
	if slow := run(5, 99); slices.Contains(slow, state.RunnerMove{From: 2, To: 4}) {
		t.Errorf("slow runner, strong arm: %v", slow)
	}
}

// Scenario: a fly to medium-depth right with a runner on third and one
// out: he tags; a fast runner beats the throw, a slow one against a cannon
// stays (or is out at the plate). A run that scores makes it a sac fly.
func TestTagUp(t *testing.T) {
	bases := [3]domain.PlayerID{"", "", "r3"}
	rf := domain.PlayerID("f" + domain.PosRF.String())
	catch := FieldingResult{Kind: Caught, At: polar(270, 28), Time: 4.5}
	run := func(speed, arm float64) ([]state.RunnerMove, bool) {
		ps := players{"r3": {domain.Speed: speed, domain.BaseRunning: speed}, rf: {domain.ArmStrength: arm}}
		rc := runnerRace(bases, 1, ps, sure)
		catch.Fielder = pos(rc, domain.PosRF)
		var pl play
		sac := rc.catchRunners(&pl, rc.runners(readsAt(0.5)), catch, events.FlyBall, false)
		return pl.finish(1), sac
	}
	if m, sac := run(90, 20); !sac || !slices.Contains(m, state.RunnerMove{From: 3, To: 4}) {
		t.Errorf("fast runner tagging: %v, sac %v", m, sac)
	}
	if m, sac := run(5, 99); sac || slices.Contains(m, state.RunnerMove{From: 3, To: 4}) {
		t.Errorf("slow runner against a cannon: %v, sac %v", m, sac)
	}
	// With two outs the catch ends the inning: nobody moves.
	rc := runnerRace(bases, 2, players{}, sure)
	catch.Fielder = pos(rc, domain.PosRF)
	var pl play
	if sac := rc.catchRunners(&pl, rc.runners(readsAt(0.5)), catch, events.FlyBall, false); sac || len(pl.finish(2)) != 1 {
		t.Errorf("two outs: %v", pl.moves)
	}
}

// Scenario: a routine grounder to short with a runner on first and nobody
// out turns two, 6-4-3.
func TestDoublePlay(t *testing.T) {
	rc := runnerRace([3]domain.PlayerID{"r1", "", ""}, 0, players{}, sure)
	ss := pos(rc, domain.PosSS)
	res := FieldingResult{Kind: Fielded, Fielder: ss, At: polar(140, -14), Time: 1.1, BatterOut: true}
	var pl play
	out := engine.PlayOutcome{}
	rc.groundRunners(&pl, rc.runners(readsAt(0.5)), res, &out)
	moves := pl.finish(0)
	ids := []domain.PlayerID{"f" + domain.PlayerID(domain.PosSS.String()), "f" + domain.PlayerID(domain.Pos2B.String()), "f" + domain.PlayerID(domain.Pos1B.String())}
	if out.OutKind != events.OutDP || !slices.Equal(out.FielderIDs, ids) {
		t.Fatalf("outcome %+v (moves %v)", out, moves)
	}
	if !slices.Contains(moves, state.RunnerMove{From: 1, To: 2, Out: true, Force: true}) || !slices.Contains(moves, state.RunnerMove{From: 0, To: 1, Out: true}) {
		t.Errorf("moves %v", moves)
	}
	if len(pl.throws) != 2 || pl.throws[0].ToBase != 2 || pl.throws[1].ToBase != 1 || !pl.throws[1].Out {
		t.Errorf("throws %+v", pl.throws)
	}
	// With two outs, the force at second ends it: no relay.
	rc = runnerRace([3]domain.PlayerID{"r1", "", ""}, 2, players{}, sure)
	pl, out = play{}, engine.PlayOutcome{}
	rc.groundRunners(&pl, rc.runners(readsAt(0.5)), res, &out)
	if out.OutKind == events.OutDP {
		t.Errorf("a double play with two outs: %+v", out)
	}
}

// Nobody coaches the bases: the same play in a different inning and half
// (and so any score) gives the same decisions. Decisions see only the
// runner, the throw, the base and the outs.
func TestNoSituationalInputs(t *testing.T) {
	at := polar(250, 20)
	moves := func(inning int, half events.Half) []state.RunnerMove {
		rc := runnerRace([3]domain.PlayerID{"r1", "r2", ""}, 1, players{}, sure)
		rc.v.Inning, rc.v.Half = inning, half
		var pl play
		rc.hitRunners(&pl, rc.runners(readsAt(0.6)), 1, pos(rc, domain.PosRF), at, 3, false, 0)
		return pl.finish(1)
	}
	if a, b := moves(1, events.Top), moves(9, events.Bottom); !slices.Equal(a, b) {
		t.Errorf("1st inning %v, bottom of the 9th %v", a, b)
	}
}

// Runners never pass each other and always take a base they're forced to.
func TestRunnersStayInOrder(t *testing.T) {
	for _, batterTo := range []int{1, 2, 3} {
		for _, roll := range []float64{0.01, 0.5, 0.99} {
			rc := runnerRace([3]domain.PlayerID{"r1", "r2", "r3"}, 0, players{}, sure)
			var pl play
			rc.hitRunners(&pl, rc.runners(readsAt(roll)), batterTo, pos(rc, domain.PosCF), polar(300, 0), 3.5, false, 0)
			s := state.GameState{Innings: 9, Inning: 3, Half: state.Top}
			s.Bases = [3]state.RunnerRef{{PlayerID: "r1"}, {PlayerID: "r2"}, {PlayerID: "r3"}}
			if _, err := s.PlanPlay(state.Play{Moves: pl.finish(0)}, "b"); err != nil {
				t.Fatalf("batter to %d, reads %v: %v (%v)", batterTo, roll, err, pl.moves)
			}
		}
	}
}
