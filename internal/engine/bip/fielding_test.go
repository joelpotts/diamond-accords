package bip

import (
	"math"
	"math/rand/v2"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/state"
	"baseball-sim/internal/engine/trajectory"
)

// testRace is a race with average fielders at the default positions and
// the given rolls.
func testRace(r fieldRolls) *race {
	c := constants().BIP
	var d state.Alignment
	for pos := domain.PosP; pos <= domain.PosRF; pos++ {
		d[pos] = domain.PlayerID("f" + pos.String())
	}
	v := engine.PlayView{BatterID: "b", PitcherID: "p", BattingSide: domain.HandR, Defense: d, Players: fakeSource{}}
	return &race{c: c.Fielding, errs: c.Errors, v: v, def: defense(c.Fielding, v), r: r}
}

// ball is a classified, placed batted ball in a neutral park.
func ball(ev, la, spray float64) placed {
	c := constants().BIP
	ht, q := Classify(ev, la, c.BattedBall)
	return place(c, BattedBall{ExitVelo: ev, LaunchAngle: la, Spray: spray, HitType: ht, Quality: q}, trajectory.Conditions{}, domain.FenceProfile{}, false)
}

var sure = fieldRolls{catch: 0, err: 0.999, throw: 0.999} // every catch made, no errors

// Reaction, then accelerating to top speed: short runs never get there.
func TestReach(t *testing.T) {
	f := FielderView{At: Point{0, 0}, Reaction: 0.4, Speed: 27, Accel: 15}
	full := 27.0 * 27 / 30 // 24.3 ft to top speed
	if got, want := f.reach(Point{0, 10}), 0.4+math.Sqrt(2*10/15.0); math.Abs(got-want) > 1e-12 {
		t.Errorf("10 ft: %v, want %v", got, want)
	}
	if got, want := f.reach(Point{0, 100}), 0.4+100/27.0+27/30.0; math.Abs(got-want) > 1e-12 || full > 100 {
		t.Errorf("100 ft: %v, want %v", got, want)
	}
	// The defense: everyone where the config puts them, average speeds.
	rc := testRace(sure)
	ss := rc.def[5]
	if ss.Pos != domain.PosSS || math.Abs(ss.At.Y-150*math.Cos(14*math.Pi/180)) > 1e-9 || ss.At.X >= 0 {
		t.Errorf("shortstop at %+v", ss)
	}
	if c := rc.def[1]; c.Pos != domain.PosC || c.At.Y != -3 {
		t.Errorf("catcher at %+v", c)
	}
}

// The catch chance by band: routine, running, diving, out of reach; and
// better hands catch more.
func TestCatchChance(t *testing.T) {
	rc := testRace(sure)
	c := rc.c
	if p := rc.catchChance(c.ComfortMargin, 50); p < 0.98 {
		t.Errorf("a routine fly is caught %.3f of the time, want at least .98", p)
	}
	if p := rc.catchChance(0, 50); math.Abs(p-c.Catch.AtZero) > 1e-12 {
		t.Errorf("no time to spare: %v", p)
	}
	if p := rc.catchChance(-c.DiveWindow/2, 50); !(p < c.Catch.Dive && p > c.Catch.DiveEnd) {
		t.Errorf("halfway through a dive: %v", p)
	}
	if p := rc.catchChance(-c.DiveWindow-0.01, 50); p != 0 {
		t.Errorf("out of reach: %v", p)
	}
	if !(rc.catchChance(0.2, 80) > rc.catchChance(0.2, 20)) {
		t.Error("Hands should help")
	}
	prev := 2.0
	for m := 1.0; m >= -c.DiveWindow; m -= 0.01 {
		p := rc.catchChance(m, 50)
		if p > prev+1e-12 {
			t.Fatalf("the chance rises from %v to %v at margin %v", prev, p, m)
		}
		prev = p
	}
}

// Scenarios with fixed rolls.
func TestRaceScenarios(t *testing.T) {
	// A high pop-up behind second: hang time over 5 s, everyone can get
	// there; the call-off order gives it to the middle infield.
	pop := ball(70, 62, 5)
	if pop.flight.HangTimeS < 5 {
		t.Fatalf("the pop-up hangs %.2f s", pop.flight.HangTimeS)
	}
	rc := testRace(sure)
	res := rc.air(pop)
	if res.Kind != Caught || res.Margin < rc.c.ComfortMargin {
		t.Errorf("pop-up: %+v", res)
	}
	if p := rc.def[res.Fielder].Pos; callOff[p] < callOff[domain.Pos2B] {
		t.Errorf("pop-up taken by %s, want the middle infield or an outfielder", p)
	}

	// A routine fly to center: the center fielder, comfortably.
	if res := testRace(sure).air(ball(92, 32, 0)); res.Kind != Caught || testRace(sure).def[res.Fielder].Pos != domain.PosCF || res.Margin < 0.5 {
		t.Errorf("routine fly: %+v", res)
	}

	// A deep drive into the right-center gap: nobody gets there in time, a
	// hit (with no catch roll that could save it), at least a double.
	gap := ball(103, 20, 16)
	if res := testRace(fieldRolls{catch: 0.999, err: 0.999, throw: 0.999}).air(gap); res.Kind != Hit || res.Bases < 2 {
		t.Errorf("gap drive (%.0f ft, %.1f s): %+v", gap.flight.DistanceFt, gap.flight.HangTimeS, res)
	}

	// A 105 mph grounder up the middle is through before anyone gets
	// there (or it's a diving stop).
	middle := ball(105, -2, 1)
	if res := testRace(fieldRolls{catch: 0.999, err: 0.999, throw: 0.999}).ground(middle); res.Kind != Hit && !res.Diving {
		t.Errorf("105 mph up the middle: %+v", res)
	}

	// A routine grounder at the shortstop: fielded, out at first.
	at := ball(85, -3, -14)
	if res := testRace(sure).ground(at); res.Kind != Fielded || testRace(sure).def[res.Fielder].Pos != domain.PosSS || !res.BatterOut {
		t.Errorf("grounder at short: %+v", res)
	}

	// A slow roller toward third: fielded on the grass, and a race at first.
	roller := ball(45, -8, -25)
	if res := testRace(sure).ground(roller); res.Kind != Fielded || isOutfield(testRace(sure).def[res.Fielder].Pos) || res.At.dist(homePlate) > 100 {
		t.Errorf("slow roller: %+v", res)
	}

	// A hard grounder through the hole between short and third.
	hole := ball(100, -3, -26)
	if res := testRace(fieldRolls{catch: 0.999, err: 0.999, throw: 0.999}).ground(hole); res.Kind != Hit && !res.Diving {
		t.Errorf("hole shot: %+v", res)
	}
}

// Off the wall: never caught, played off the carom by an outfielder.
func TestOffTheWall(t *testing.T) {
	b := ball(102, 26, 0)
	b.flight = Fly(102, 26, 0, trajectory.Conditions{}, domain.FenceProfile{Points: []domain.FencePoint{{SprayDeg: -45, DistanceFt: 370, WallHeightFt: 37}, {SprayDeg: 45, DistanceFt: 370, WallHeightFt: 37}}})
	if !b.flight.OffWall {
		t.Fatal("not off the wall")
	}
	rc := testRace(sure)
	if res := rc.air(b); res.Kind != OffWall || !isOutfield(rc.def[res.Fielder].Pos) || res.Bases < 1 {
		t.Errorf("off the wall: %+v", res)
	}
}

// Dives happen only within the dive window, on random balls in play.
func TestDivesOnlyInTheWindow(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 4))
	dives := 0
	for range 20000 {
		b := ball(40+80*r.Float64(), -20+90*r.Float64(), -44+88*r.Float64())
		if b.HitType != events.GroundBall && b.flight.HR {
			continue
		}
		rc := testRace(fieldRolls{catch: r.Float64(), err: r.Float64(), throw: r.Float64()})
		var res FieldingResult
		if b.HitType == events.GroundBall {
			res = rc.ground(b)
		} else {
			res = rc.air(b)
		}
		if res.Fielder < 0 || res.Fielder > 8 || res.Kind == 0 {
			t.Fatalf("%+v: result %+v", b.BattedBall, res)
		}
		if res.Diving {
			dives++
			if res.Diver < 0 || res.Margin >= 0 || res.Margin < -rc.c.DiveWindow-1e-9 {
				t.Fatalf("%+v: a dive with margin %v", b.BattedBall, res.Margin)
			}
		}
		if res.Kind == Hit && (res.Bases < 1 || res.Bases > 3) {
			t.Fatalf("%+v: %d bases", b.BattedBall, res.Bases)
		}
	}
	if dives == 0 {
		t.Error("no dives in 20,000 balls")
	}
}
