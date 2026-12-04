package engine_test

import (
	"math"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// GameState.Pressure (E24.1) is set before the PA-start hooks run (a
// condition sees it), holds for the whole plate appearance even when a
// steal or a run changes the state, and is false at InningStart.
func TestPressureState(t *testing.T) {
	c := engine.TestConstants()
	seen := 0
	for seed := uint64(1); seed <= 40; seed++ {
		var paPressure, mismatch bool
		var mismatchAt string
		h := &testHook{id: "obs", phases: []hooks.Phase{hooks.PhaseInningStart, hooks.PhasePlateAppearanceStart, hooks.PhaseBeforePitch},
			handle: func(hc *hooks.Context) error {
				st := hc.State
				switch hc.Phase {
				case hooks.PhaseInningStart:
					if st.Pressure {
						mismatch, mismatchAt = true, "InningStart"
					}
				case hooks.PhasePlateAppearanceStart:
					if st.Pressure != st.IsPressure() {
						mismatch, mismatchAt = true, "PlateAppearanceStart"
					}
					if mods.NewCondEnv(&st, st.BatterID()).State.Pressure != st.Pressure {
						mismatch, mismatchAt = true, "condition"
					}
					paPressure = st.Pressure
					if st.Pressure {
						seen++
					}
				case hooks.PhaseBeforePitch:
					if st.Pressure != paPressure {
						mismatch, mismatchAt = true, "BeforePitch"
					}
				}
				return nil
			}}
		s := enginetest.RandomSetup(seed, c)
		s.Hooks = append(s.Hooks, h)
		playAll(t, s)
		if mismatch {
			t.Fatalf("seed %d: pressure wrong at %s", seed, mismatchAt)
		}
	}
	if seen == 0 {
		t.Fatal("no pressure PA in 40 games")
	}
}

// withClutch sets every batter's Clutch.
func withClutch(s engine.Setup, clutch int) engine.Setup {
	for _, ts := range []*engine.TeamSnapshot{&s.Away, &s.Home} {
		players := make(map[domain.PlayerID]domain.Player, len(ts.Players))
		for id, p := range ts.Players {
			p = p.Clone()
			p.Attrs.Set(domain.Clutch, clutch)
			players[id] = p
		}
		ts.Players = players
	}
	return s
}

func pressureAt(st events.StateSnapshot) bool {
	m := st.Score.Home - st.Score.Away
	return (st.Inning >= 7 && m >= -1 && m <= 1) || (st.Outs == 2 && (st.Bases[1] != "" || st.Bases[2] != ""))
}

// Nothing changes outside pressure: every batter at Clutch 1, then at
// Clutch 100, gives the same events up to the first pressure PA's first
// pitch.
func TestNothingOutsidePressure(t *testing.T) {
	c := engine.TestConstants()
	for seed := uint64(1); seed <= 30; seed++ {
		low := enginetest.RunGame(t, withClutch(enginetest.RandomSetup(seed, c), 1))
		high := enginetest.RunGame(t, withClutch(enginetest.RandomSetup(seed, c), 100))
		first := len(low)
		for i, ev := range low {
			if ev.Type == events.TypePlateAppearanceStart && pressureAt(ev.State) {
				first = i
				break
			}
		}
		for i := 0; i <= first && i < len(low); i++ {
			a, b := enginetest.Encode(low[i:i+1]), enginetest.Encode(high[i:i+1])
			if string(a) != string(b) {
				t.Fatalf("seed %d: event %d differs before the first pressure PA (at %d)", seed, i, first)
			}
		}
	}
}

// pressureLine counts on-base events and total bases in pressure PAs.
func pressureLine(evs []events.Event) (pa, ob, tb int) {
	inPressure := false
	for _, ev := range evs {
		switch p := ev.Payload.(type) {
		case events.PlateAppearanceStart:
			inPressure = pressureAt(ev.State)
			if inPressure {
				pa++
			}
		case events.Hit:
			if inPressure {
				ob++
				tb += map[events.HitKind]int{events.Single: 1, events.Double: 2, events.Triple: 3}[p.Kind]
			}
		case events.HomeRun:
			if inPressure {
				ob++
				tb += 4
			}
		case events.Walk, events.HitByPitch:
			if inPressure {
				ob++
			}
		}
	}
	return pa, ob, tb
}

// More Clutch never hurts: over paired average-league games, every batter
// at Clutch 100 gets on base more and gains more bases per pressure PA
// than at Clutch 1 (95% CI of the paired per-game difference excludes 0).
func TestMoreClutchHelpsInPressure(t *testing.T) {
	n := 4000
	if testing.Short() {
		n = 600
	}
	c := engine.TestConstants()
	var dOB, dTB []float64
	for seed := uint64(1); len(dOB) < n; seed++ {
		setup := enginetest.RandomSetup(seed, c, enginetest.WithMode(gen.ModeAllAverage))
		pl, obl, tbl := pressureLine(enginetest.RunGame(t, withClutch(setup, 1)))
		ph, obh, tbh := pressureLine(enginetest.RunGame(t, withClutch(setup, 100)))
		if pl == 0 || ph == 0 {
			continue
		}
		dOB = append(dOB, float64(obh)/float64(ph)-float64(obl)/float64(pl))
		dTB = append(dTB, float64(tbh)/float64(ph)-float64(tbl)/float64(pl))
	}
	for name, d := range map[string][]float64{"on-base per PA": dOB, "total bases per PA": dTB} {
		mean, se := meanSE(d)
		if mean-1.96*se <= 0 {
			t.Errorf("%s in pressure PAs: Clutch 100 minus Clutch 1 = %.4f ± %.4f, CI includes 0", name, mean, 1.96*se)
		}
		t.Logf("%s in pressure PAs: +%.4f ± %.4f over %d games", name, mean, 1.96*se, len(d))
	}
}

func meanSE(xs []float64) (float64, float64) {
	var sum float64
	for _, x := range xs {
		sum += x
	}
	m := sum / float64(len(xs))
	var ss float64
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	return m, math.Sqrt(ss/float64(len(xs)-1)) / math.Sqrt(float64(len(xs)))
}
