package enginetest

import (
	"os"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
)

var constants = sync.OnceValue(func() engine.Constants {
	data, err := os.ReadFile("../../../config/sim.yaml")
	if err != nil {
		panic(err)
	}
	var c engine.Constants
	if err := yaml.Unmarshal(data, &c); err != nil {
		panic(err)
	}
	return c
})

// game is a valid stub game with plenty going on.
func game(t *testing.T, seed uint64) (engine.Setup, []events.Event) {
	t.Helper()
	s := RandomSetup(seed, constants(), WithResolvers(Stub{}, Stub{}))
	return s, RunGame(t, s)
}

// check runs the checker over evs and returns the first violation.
func check(s engine.Setup, evs []events.Event) error {
	c := NewChecker(s)
	for _, ev := range evs {
		if err := c.Check(ev); err != nil {
			return err
		}
	}
	return nil
}

func renumber(evs []events.Event) []events.Event {
	for i := range evs {
		evs[i].Seq = int64(i + 1)
	}
	return evs
}

func find(evs []events.Event, pred func(i int, ev events.Event) bool) int {
	for i, ev := range evs {
		if pred(i, ev) {
			return i
		}
	}
	return -1
}

func TestCheckerAcceptsValidGames(t *testing.T) {
	for seed := range uint64(20) {
		s, evs := game(t, seed)
		if err := check(s, evs); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
	}
}

// Each case breaks one invariant in an otherwise valid game and expects
// the checker to name it.
func TestCheckerCatchesViolations(t *testing.T) {
	s, base := game(t, 3)
	clone := func() []events.Event { return append([]events.Event(nil), base...) }

	tests := []struct {
		name   string
		mutate func(evs []events.Event) []events.Event
		want   string
	}{
		{"seq gap", func(evs []events.Event) []events.Event {
			return append(evs[:10:10], evs[11:]...)
		}, "not contiguous"},
		{"event after game_end", func(evs []events.Event) []events.Event {
			extra := evs[len(evs)-1]
			extra.Seq++
			return append(evs, extra)
		}, "event after game_end"},
		{"first event isn't game_start", func(evs []events.Event) []events.Event {
			return renumber(evs[1:])
		}, "first event must be game_start"},
		{"batting order", func(evs []events.Event) []events.Event {
			i := find(evs, func(_ int, ev events.Event) bool { return ev.Type == events.TypePlateAppearanceStart })
			p := evs[i].Payload.(events.PlateAppearanceStart)
			p.BatterID = s.Away.Team.Lineup[4].PlayerID
			evs[i].Payload = p
			return evs
		}, "batting order"},
		{"wrong pitcher", func(evs []events.Event) []events.Event {
			i := find(evs, func(_ int, ev events.Event) bool { return ev.Type == events.TypePitch })
			p := evs[i].Payload.(events.Pitch)
			p.PitcherID = s.Away.Pitcher() // the batting team's pitcher
			evs[i].Payload = p
			return evs
		}, "fielding team's pitcher"},
		{"impossible count", func(evs []events.Event) []events.Event {
			i := find(evs, func(_ int, ev events.Event) bool {
				p, ok := ev.Payload.(events.Pitch)
				return ok && p.Result == events.ResultFoul && p.CountBefore.Strikes == 2
			})
			p := evs[i].Payload.(events.Pitch)
			p.CountAfter.Strikes = 3 // a two-strike foul is not strike three
			evs[i].Payload = p
			return evs
		}, "gives"},
		{"runner on two bases", func(evs []events.Event) []events.Event {
			// A batter reaching first while first is occupied, moved to land on
			// the occupied base instead of the vacated one.
			i := find(evs, func(i int, ev events.Event) bool {
				p, ok := ev.Payload.(events.RunnerAdvance)
				return ok && !p.Out && p.From == 1 && p.To == 2 && evs[i-1].State.Bases[2] != ""
			})
			p := evs[i].Payload.(events.RunnerAdvance)
			p.To = 3
			evs[i].Payload = p
			return evs
		}, "a runner on two bases"},
		{"run without run_scored", func(evs []events.Event) []events.Event {
			i := find(evs, func(_ int, ev events.Event) bool { return ev.Type == events.TypeRunScored })
			return renumber(append(evs[:i:i], evs[i+1:]...))
		}, "no run_scored followed"},
		{"snapshot disagrees with the events", func(evs []events.Event) []events.Event {
			evs[40].State.Score.Home++
			return evs
		}, "but the events give"},
		{"line score", func(evs []events.Event) []events.Event {
			i := find(evs, func(_ int, ev events.Event) bool { return ev.Type == events.TypeInningEnd })
			p := evs[i].Payload.(events.InningEnd)
			p.Runs++
			evs[i].Payload = p
			return evs
		}, "line score"},
		{"halves don't alternate", func(evs []events.Event) []events.Event {
			i := find(evs, func(_ int, ev events.Event) bool {
				p, ok := ev.Payload.(events.InningStart)
				return ok && p.Half == events.Bottom
			})
			p := evs[i].Payload.(events.InningStart)
			p.Half = events.Top
			evs[i].Payload = p
			return evs
		}, "halves must alternate"},
		{"fourth out", func(evs []events.Event) []events.Event {
			// Repeat an inning's third-out strikeout.
			i := find(evs, func(_ int, ev events.Event) bool {
				return ev.Type == events.TypeStrikeout && ev.State.Outs == 3
			})
			out := append(evs[:i+1:i+1], evs[i])
			return renumber(append(out, evs[i+1:]...))
		}, "4 outs"},
		{"game ends too early", func(evs []events.Event) []events.Event {
			i := find(evs, func(_ int, ev events.Event) bool { return ev.Type == events.TypeInningEnd })
			end := evs[len(evs)-1]
			return renumber(append(evs[:i+1:i+1], end))
		}, "game ended"},
		{"game_end payload wrong", func(evs []events.Event) []events.Event {
			p := evs[len(evs)-1].Payload.(events.GameEnd)
			p.Away += 5
			evs[len(evs)-1].Payload = p
			return evs
		}, "events give"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evs := tt.mutate(clone())
			err := check(s, evs)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
			if !strings.Contains(err.Error(), "seq ") {
				t.Errorf("error doesn't name the seq: %v", err)
			}
		})
	}
}

func TestHashAndEncode(t *testing.T) {
	_, a := game(t, 1)
	_, b := game(t, 1)
	_, c := game(t, 2)
	if Hash(a) != Hash(b) || Hash(a) == Hash(c) {
		t.Error("hash doesn't track the stream")
	}
	lines := strings.Count(string(Encode(a)), "\n")
	if lines != len(a) {
		t.Errorf("%d lines for %d events", lines, len(a))
	}
}
