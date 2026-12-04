package stats_test

import (
	"errors"
	"reflect"
	"testing"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/stats"
)

// expectedOuts counts each team's defensive outs independently of the
// scorer: 3 per finished half-inning, plus, for an unfinished last half (a
// walk-off), the outs its plays recorded. Those come from the payloads:
// the engine stops a walk-off play when the winning run scores, so the
// state can miss the batter's out.
func expectedOuts(evts []events.Envelope) [2]int {
	var outs [2]int
	var half events.Half
	partial, playOuts, sacOuts := 0, 0, 0
	for _, ev := range evts {
		switch p := ev.Payload.(type) {
		case events.InningStart:
			half, partial, playOuts, sacOuts = p.Half, 0, 0, 0
		case events.InningEnd:
			outs[1-side(p.Half)] += 3
			partial = -1
		case events.Strikeout:
			playOuts++
		case events.Out:
			playOuts += p.OutsOnPlay
		case events.Sacrifice:
			sacOuts++
		}
		if partial >= 0 && ev.State.Half == half {
			partial = max(partial, ev.State.Outs)
		}
	}
	if partial >= 0 {
		outs[1-side(half)] += max(partial, playOuts+sacOuts)
	}
	return outs
}

func side(h events.Half) int {
	if h == events.Bottom {
		return stats.Home
	}
	return stats.Away
}

func TestInvariantsOverSimulatedGames(t *testing.T) {
	n := 1000
	if testing.Short() {
		n = 100
	}
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for seed := range uint64(n) {
		setup := enginetest.RandomSetup(seed, c)
		evts := enginetest.RunGame(t, setup)
		box, err := stats.FromEvents(evts)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		fail := func(format string, args ...any) {
			t.Helper()
			t.Fatalf("seed %d: "+format, append([]any{seed}, args...)...)
		}
		end := evts[len(evts)-1].Payload.(events.GameEnd)
		final := [2]int{end.Away, end.Home}
		want := expectedOuts(evts)
		pitchers := [2]string{string(setup.Away.Pitcher()), string(setup.Home.Pitcher())}

		if !box.Final || box.Innings != end.Innings {
			fail("final %v innings %d, want %d", box.Final, box.Innings, end.Innings)
		}
		for s := range 2 {
			var r, h, e, po int
			if len(box.Batting[s]) != 9 || len(box.Fielding[s]) != 9 {
				fail("side %d: %d batting, %d fielding lines", s, len(box.Batting[s]), len(box.Fielding[s]))
			}
			for _, l := range box.Batting[s] {
				r += l.R
				h += l.H
				if l.PA != l.AB+l.BB+l.HBP+l.SF+l.SH {
					fail("%s: PA %d != AB %d + BB %d + HBP %d + SF %d + SH %d", l.PlayerID, l.PA, l.AB, l.BB, l.HBP, l.SF, l.SH)
				}
				if l.HR+l.D2B+l.D3B > l.H || l.H > l.AB {
					fail("%s: H %d AB %d", l.PlayerID, l.H, l.AB)
				}
			}
			for _, f := range box.Fielding[s] {
				e += f.E
				po += f.PO
			}
			line := 0
			for _, x := range box.LineScore[s] {
				line += x
			}
			if r != final[s] || box.Totals[s].R != final[s] || line != final[s] {
				fail("side %d runs: batting %d, totals %d, line %d, final %d", s, r, box.Totals[s].R, line, final[s])
			}
			if h != box.Totals[s].H || h != box.Pitching[1-s].H {
				fail("side %d hits: batting %d, totals %d, opposing pitcher %d", s, h, box.Totals[s].H, box.Pitching[1-s].H)
			}
			if e != box.Totals[s].E {
				fail("side %d errors: fielding %d, totals %d", s, e, box.Totals[s].E)
			}
			p := box.Pitching[s]
			if p.R != final[1-s] || p.ER > p.R {
				fail("side %d pitcher: R %d ER %d, opponent scored %d", s, p.R, p.ER, final[1-s])
			}
			if p.Outs != want[s] || po != want[s] {
				fail("side %d outs: pitcher %d, putouts %d, want %d", s, p.Outs, po, want[s])
			}
			if string(p.PlayerID) != pitchers[s] {
				fail("side %d pitcher %s, want %s", s, p.PlayerID, pitchers[s])
			}
		}
		auditInvariants(t, seed, evts, box)
		w, l := box.Pitching[0].Decision, box.Pitching[1].Decision
		if (w != stats.Win || l != stats.Loss) && (w != stats.Loss || l != stats.Win) {
			fail("decisions %q %q", w, l)
		}
		if winner := box.Decisions.W; (final[0] > final[1]) != (winner == box.Pitching[0].PlayerID) {
			fail("W to %s with final %v", winner, final)
		}
		if seed < 20 {
			again, _ := stats.FromEvents(evts)
			if !reflect.DeepEqual(box, again) {
				fail("not deterministic")
			}
			if ls := stats.LineScore(evts); !reflect.DeepEqual(ls, box.LineScore) {
				fail("LineScore %v, box %v", ls, box.LineScore)
			}
		}
	}
}

// auditInvariants checks the Audit's counters (E18.1) against counts taken
// straight from the log.
func auditInvariants(t *testing.T, seed uint64, evts []events.Envelope, box stats.BoxScore) {
	t.Helper()
	var fouls, dps [2]int
	var trailed [2]bool
	walkOff := false
	for _, ev := range evts {
		bat := side(ev.SimTime.Half)
		switch p := ev.Payload.(type) {
		case events.Pitch:
			if p.Result == events.ResultFoul {
				fouls[bat]++
			}
		case events.Out:
			if p.OutsOnPlay >= 2 {
				dps[1-bat]++
			}
		case events.GameEnd:
			walkOff = p.WalkOff
		}
		if sc := ev.State.Score; sc.Away < sc.Home {
			trailed[stats.Away] = true
		} else if sc.Home < sc.Away {
			trailed[stats.Home] = true
		}
	}
	for s := range 2 {
		var seen, f int
		for _, l := range box.Batting[s] {
			seen += l.PitchesSeen
			f += l.Fouls
			if l.WTFlyouts > l.AB+l.SF {
				t.Fatalf("seed %d: %s: WTFlyouts %d > AB %d + SF %d", seed, l.PlayerID, l.WTFlyouts, l.AB, l.SF)
			}
			if (l.HRLongFt > 0) != (l.HR > 0) {
				t.Fatalf("seed %d: %s: HRLongFt %d with HR %d", seed, l.PlayerID, l.HRLongFt, l.HR)
			}
		}
		if seen != box.Pitching[1-s].Pitches {
			t.Fatalf("seed %d: side %d saw %d pitches, the opposing pitcher threw %d", seed, s, seen, box.Pitching[1-s].Pitches)
		}
		if f != fouls[s] {
			t.Fatalf("seed %d: side %d fouls %d, log has %d", seed, s, f, fouls[s])
		}
		tg := box.Team[s]
		if tg.DPTurned != dps[s] {
			t.Fatalf("seed %d: side %d turned %d DPs, log has %d", seed, s, tg.DPTurned, dps[s])
		}
		if !trailed[s] && tg.MaxDeficit != 0 || trailed[s] && tg.MaxDeficit < 1 {
			t.Fatalf("seed %d: side %d max deficit %d, trailed %v", seed, s, tg.MaxDeficit, trailed[s])
		}
	}
	if box.Team[stats.Away].WalkOffLoss != walkOff || box.Team[stats.Home].WalkOffLoss {
		t.Fatalf("seed %d: walk-off losses %v %v, walk-off %v", seed, box.Team[0].WalkOffLoss, box.Team[1].WalkOffLoss, walkOff)
	}
}

func TestMalformedLogs(t *testing.T) {
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	evts := enginetest.RunGame(t, enginetest.RandomSetup(1, c))
	gap := append(append([]events.Envelope(nil), evts[:10]...), evts[11:]...)
	for name, log := range map[string][]events.Envelope{
		"empty":        nil,
		"no lineups":   append([]events.Envelope{evts[0]}, renumber(evts[2:])...),
		"no start":     renumber(evts[1:]),
		"seq gap":      gap,
		"lineups only": evts[:2],
	} {
		_, err := stats.FromEvents(log)
		if name == "lineups only" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if !errors.Is(err, stats.ErrMalformed) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

// renumber gives events seqs from 1, so only the content is malformed.
func renumber(evts []events.Envelope) []events.Envelope {
	out := make([]events.Envelope, len(evts))
	for i, ev := range evts {
		ev.Seq = int64(i + 1)
		out[i] = ev
	}
	return out
}

// pitcher_rattled and pitcher_settled (E24.2) count for nothing: the box
// score, its Audit counters and the line score are the same without them.
func TestRattledEventsIgnored(t *testing.T) {
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for seed := range uint64(100) {
		evts := enginetest.RunGame(t, enginetest.RandomSetup(seed, c))
		var without []events.Envelope
		for _, ev := range evts {
			if ev.Type == events.TypePitcherRattled || ev.Type == events.TypePitcherSettled {
				found++
				continue
			}
			without = append(without, ev)
		}
		with, err := stats.FromEvents(evts)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		plain, err := stats.FromEvents(renumber(without))
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if !reflect.DeepEqual(with, plain) {
			t.Fatalf("seed %d: the rattled events changed the box score:\nwith    %+v\nwithout %+v", seed, with, plain)
		}
	}
	if found == 0 {
		t.Fatal("no rattled events in 100 games")
	}
}
