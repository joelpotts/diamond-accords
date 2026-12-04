package engine

import (
	"math"
	"math/rand/v2"
	"testing"

	"baseball-sim/internal/engine/events"
)

// storyRattle is E24.2's worked-example constants (calmBonus the story's
// placeholder 1.8, so the table's numbers hold).
var storyRattle = RattleConstants{
	Hit: 1.0, HomeRun: 2.5, Walk: 1.0, Error: 0.5, Run: 1.0, OutRelief: 0.75, InningCarry: 0.5,
	RISP: 1.0, Max: 6, K: 1.5, CalmBonus: 1.8, RattledAt: 4.0, SettledAt: 2.0,
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// rattleShift is non-decreasing in Composure (1..100) for every load in
// 0..max, non-increasing in load for every Composure, and Composure 100
// gives calmBonus whatever the load.
func TestRattleShiftMonotone(t *testing.T) {
	c := TestConstants().Pitch.Rattle
	for load := 0.0; load <= c.Max; load += 0.25 {
		for comp := 1; comp < 100; comp++ {
			if a, b := rattleShift(c, load, float64(comp)), rattleShift(c, load, float64(comp+1)); b < a {
				t.Fatalf("load %v: Composure %d gives %v, %d gives %v", load, comp, a, comp+1, b)
			}
		}
		if got := rattleShift(c, load, 100); got != c.CalmBonus {
			t.Errorf("Composure 100, load %v: %v, want calmBonus %v", load, got, c.CalmBonus)
		}
	}
	for comp := 1; comp <= 100; comp++ {
		for load := 0.0; load < c.Max; load += 0.25 {
			if a, b := rattleShift(c, load, float64(comp)), rattleShift(c, load+0.25, float64(comp)); b > a {
				t.Fatalf("Composure %d: load %v gives %v, %v gives %v", comp, load, a, load+0.25, b)
			}
		}
	}
	// The shield's table (the story's comment).
	for _, tt := range []struct{ comp, want float64 }{{50, 1}, {80, 0.4}, {100, 0}, {20, 1.6}, {0, 2}, {-10, 2}, {120, 0}} {
		if got := shield(tt.comp); !near(got, tt.want) {
			t.Errorf("shield(%v) = %v, want %v", tt.comp, got, tt.want)
		}
	}
}

// observe never lowers R on a hit, home run, walk, HBP, error or run, never
// raises it on an out, and keeps it within [0, max], over random event
// sequences.
func TestObserveProperties(t *testing.T) {
	c := TestConstants().Pitch.Rattle
	raising := []events.Payload{events.Hit{}, events.HomeRun{}, events.Walk{}, events.HitByPitch{}, events.Error{}, events.RunScored{}}
	neutral := []events.Payload{events.Pitch{}, events.WildPitch{}, events.PassedBall{}, events.StolenBase{}, events.BallInPlay{}, events.RunnerAdvance{}}
	r := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		var rt rattle
		outs := 0
		for range 300 {
			before := rt.level
			switch k := r.IntN(3); k {
			case 0:
				rt.observe(c, raising[r.IntN(len(raising))], outs)
				if rt.level < before {
					t.Fatalf("a raising event lowered R: %v -> %v", before, rt.level)
				}
			case 1:
				outs += 1 + r.IntN(3)
				rt.observe(c, events.Out{}, outs)
				if rt.level > before {
					t.Fatalf("an out raised R: %v -> %v", before, rt.level)
				}
			default:
				rt.observe(c, neutral[r.IntN(len(neutral))], outs)
				if rt.level != before {
					t.Fatalf("a %T moved R: %v -> %v", neutral, before, rt.level)
				}
			}
			if rt.level < 0 || rt.level > c.Max {
				t.Fatalf("R = %v, outside [0, %v]", rt.level, c.Max)
			}
			if r.IntN(20) == 0 {
				rt.halfEnd(c)
			}
		}
	}
}

// A double play lowers R by 2 × outRelief; a home run with two on raises it
// by homeRun + 3 × run (the runs come as run_scored events).
func TestObserveExamples(t *testing.T) {
	c := TestConstants().Pitch.Rattle
	rt := rattle{level: 3, outsSeen: 1}
	rt.observe(c, events.Out{OutsOnPlay: 2}, 3)
	if want := 3 - 2*c.OutRelief; !near(rt.level, want) {
		t.Errorf("double play: R = %v, want %v", rt.level, want)
	}
	rt = rattle{}
	rt.observe(c, events.HomeRun{RBI: 3}, 0)
	for range 3 {
		rt.observe(c, events.RunScored{}, 0)
	}
	if want := c.HomeRun + 3*c.Run; !near(rt.level, min(want, c.Max)) {
		t.Errorf("three-run homer: R = %v, want %v", rt.level, want)
	}
}

// The story's worked example: one half-inning, pitcher A at Composure 50
// and B at 80 facing the same events.
func TestRattleWorkedExample(t *testing.T) {
	c := storyRattle
	a, b := rattle{level: 2.0}, rattle{level: 2.0} // the end of the 3rd
	a.halfEnd(c)
	b.halfEnd(c)
	outs := 0
	feed := func(evs ...events.Payload) {
		for _, e := range evs {
			switch e.(type) {
			case events.Out, events.Strikeout:
				outs++ // the engine's OutsRecorded
			}
			a.observe(c, e, outs)
			b.observe(c, e, outs)
		}
	}
	type row struct {
		name           string
		risp           bool
		r, l           float64
		shiftA, shiftB float64
		eventA, eventB events.Type
	}
	check := func(w row) {
		t.Helper()
		la, lb := a.load(c, w.risp), b.load(c, w.risp)
		sa, sb := rattleShift(c, la, 50), rattleShift(c, lb, 80)
		ea, eb := a.cross(c, la*shield(50)), b.cross(c, lb*shield(80))
		if !near(a.level, w.r) || !near(la, w.l) || !near(lb, w.l) || !near(sa, w.shiftA) || !near(sb, w.shiftB) || ea != w.eventA || eb != w.eventB {
			t.Errorf("%s: R %v L %v shifts %v %v events %q %q, want R %v L %v shifts %v %v events %q %q",
				w.name, a.level, la, sa, sb, ea, eb, w.r, w.l, w.shiftA, w.shiftB, w.eventA, w.eventB)
		}
	}
	check(row{"PA 1", false, 1.0, 1.0, 0.3, 1.2, "", ""})
	feed(events.Hit{})
	check(row{"PA 2", false, 2.0, 2.0, -1.2, 0.6, "", ""})
	feed(events.Walk{})
	check(row{"PA 3", true, 3.0, 4.0, -4.2, -0.6, events.TypePitcherRattled, ""})
	feed(events.Hit{}, events.RunScored{}, events.RunScored{})
	check(row{"PA 4", true, 6.0, 6.0, -7.2, -1.8, "", ""})
	feed(events.Strikeout{})
	check(row{"PA 5", true, 5.25, 6.0, -7.2, -1.8, "", ""})
	feed(events.Out{})
	check(row{"PA 6", true, 4.5, 5.5, -6.45, -1.5, "", ""})
	feed(events.Out{})
	if !near(a.level, 3.75) {
		t.Errorf("after the third out: R = %v, want 3.75", a.level)
	}
	a.halfEnd(c)
	b.halfEnd(c)
	// The story's table has B at +1.05 here; 1.8 − 0.6 × 1.875 is 0.675.
	check(row{"top 5th, PA 1", false, 1.875, 1.875, 1.8 - 1.5*1.875, 0.675, events.TypePitcherSettled, ""})
	if b.rattled {
		t.Error("B (felt load at most 6 × 0.4 = 2.4) was called rattled")
	}
}
