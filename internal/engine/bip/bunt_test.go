package bip

import (
	"math/rand/v2"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/engine/trajectory"
)

// The infield fly rule's conditions, every one.
func TestIsInfieldFly(t *testing.T) {
	f := constants().BIP.Fielding
	on12 := [3]domain.PlayerID{"r1", "r2", ""}
	pop := BattedBall{HitType: events.PopUp}
	cases := []struct {
		name      string
		outs      int
		bases     [3]domain.PlayerID
		bb        BattedBall
		infielder bool
		landing   float64
		margin    float64
		rule      bool
		want      bool
	}{
		{"pop to short, 1st and 2nd, 1 out", 1, on12, pop, true, 120, 2, true, true},
		{"bases loaded, nobody out", 0, [3]domain.PlayerID{"r1", "r2", "r3"}, pop, true, 120, 2, true, true},
		{"fly ball to an infielder", 1, on12, BattedBall{HitType: events.FlyBall}, true, 160, 1, true, true},
		{"two outs", 2, on12, pop, true, 120, 2, true, false},
		{"only first", 1, [3]domain.PlayerID{"r1", "", ""}, pop, true, 120, 2, true, false},
		{"first and third", 1, [3]domain.PlayerID{"r1", "", "r3"}, pop, true, 120, 2, true, false},
		{"a line drive", 1, on12, BattedBall{HitType: events.LineDrive}, true, 120, 2, true, false},
		{"a bunt", 1, on12, BattedBall{HitType: events.PopUp, Bunt: true}, true, 40, 2, true, false},
		{"not ordinary effort", 1, on12, pop, true, 120, f.ComfortMargin - 0.01, true, false},
		{"an outfielder, shallow", 1, on12, pop, false, f.InfieldFlyFt - 1, 2, true, true},
		{"an outfielder, deep", 1, on12, pop, false, f.InfieldFlyFt + 1, 2, true, false},
		{"the rule off", 1, on12, pop, true, 120, 2, false, false},
	}
	for _, c := range cases {
		v := engine.PlayView{Outs: c.outs, Bases: c.bases, InfieldFly: c.rule}
		if got := IsInfieldFly(v, c.bb, c.infielder, c.landing, c.margin, f); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// infieldFlyPlay resolves a pop-up to short that the shortstop drops (the
// catch roll fails), with runners on bases, outs, and the rule on or off.
func infieldFlyPlay(bases [3]domain.PlayerID, outs int, rule bool) engine.PlayOutcome {
	r := NewTableResolver(constants().BIP)
	rc := runnerRace(bases, outs, players{}, fieldRolls{catch: 0.9999, err: 0.999, throw: 0.999})
	rc.v.InfieldFly = rule
	bb := ball(68, 66, -12)
	s := situation{outs: outs}
	for i, id := range bases {
		s.on[i] = id != ""
	}
	return r.physics(rc.v, bb, s, readsAt(0.5), rc.r, engine.PlayOutcome{})
}

// Runners on first and second, one out, a pop-up to short dropped: the
// batter is out on the infield fly, and nobody is forced.
func TestInfieldFlyDropped(t *testing.T) {
	out := infieldFlyPlay([3]domain.PlayerID{"r1", "r2", ""}, 1, true)
	if !out.InfieldFly || out.Result != engine.ResultOut || out.OutKind != events.OutPop ||
		len(out.Moves) != 1 || out.Moves[0] != (state.RunnerMove{From: 0, To: 1, Out: true}) {
		t.Fatalf("outcome %+v", out)
	}
	// Two outs, only first, or the rule off: dropped, it's an error.
	for name, o := range map[string]engine.PlayOutcome{
		"two outs":   infieldFlyPlay([3]domain.PlayerID{"r1", "r2", ""}, 2, true),
		"only first": infieldFlyPlay([3]domain.PlayerID{"r1", "", ""}, 1, true),
		"rule off":   infieldFlyPlay([3]domain.PlayerID{"r1", "r2", ""}, 1, false),
	} {
		if o.InfieldFly || o.Result != engine.ResultReachedOnError {
			t.Errorf("%s: %+v", name, o)
		}
	}
}

// A popped-up bunt caught on the infield with the runner off: doubled off.
func TestPoppedBuntDoubledOff(t *testing.T) {
	rc := runnerRace([3]domain.PlayerID{"r1", "", ""}, 0, players{}, sure)
	catch := FieldingResult{Kind: Caught, Fielder: index(domain.Pos1B), At: Point{50, 40}, Time: 2.5}
	var pl play
	rc.catchRunners(&pl, rc.runners(readsAt(0.5)), catch, events.PopUp, true)
	moves := pl.finish(0)
	if len(moves) != 2 || moves[1] != (state.RunnerMove{From: 1, To: 1, Out: true}) {
		t.Errorf("moves %v, want the runner doubled off first", moves)
	}
}

// Fast batters beat out more bunts.
func TestBuntHitsBySpeed(t *testing.T) {
	c := constants()
	r := NewTableResolver(c.BIP).WithBunts(c.Chaos.Bunt)
	hits := func(speed float64) int {
		src := rand.New(rand.NewPCG(3, 3))
		n := 0
		for range 4000 {
			b := GenerateBunt(src, c.Chaos.Bunt, false, c.BIP.BattedBall)
			rc := runnerRace([3]domain.PlayerID{}, 0, players{"b": {domain.Speed: speed}}, fieldRolls{catch: src.Float64(), err: 0.999, throw: 0.999})
			bb := place(c.BIP, b, trajectory.Conditions{}, domain.FenceProfile{}, false)
			if out := r.physics(rc.v, bb, situation{}, readsAt(0.5), rc.r, engine.PlayOutcome{}); out.Result == engine.ResultSingle {
				n++
			}
		}
		return n
	}
	if fast, slow := hits(90), hits(20); fast <= slow {
		t.Errorf("bunt hits: Speed 90 %d, Speed 20 %d", fast, slow)
	}
}
