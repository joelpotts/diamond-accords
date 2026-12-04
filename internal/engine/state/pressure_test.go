package state

import "testing"

func TestIsPressure(t *testing.T) {
	on := func(base int) [3]RunnerRef {
		var b [3]RunnerRef
		b[base] = RunnerRef{PlayerID: "r"}
		return b
	}
	cases := []struct {
		name               string
		inning, home, away int
		outs               int
		bases              [3]RunnerRef
		want               bool
	}{
		{"7th, down one", 7, 3, 4, 0, [3]RunnerRef{}, true},
		{"9th, tied", 9, 2, 2, 1, [3]RunnerRef{}, true},
		{"12th, up one", 12, 5, 4, 0, [3]RunnerRef{}, true},
		{"2nd, two outs, runner on second", 2, 0, 0, 2, on(1), true},
		{"5th, two outs, runner on third", 5, 1, 4, 2, on(2), true},
		{"6th, tied, nobody on", 6, 0, 0, 0, [3]RunnerRef{}, false},
		{"8th, up two, runner on second, one out", 8, 4, 2, 1, on(1), false},
		{"4th, two outs, runner on first only", 4, 0, 0, 2, on(0), false},
	}
	for _, c := range cases {
		s := GameState{Inning: c.inning, Outs: c.outs, Bases: c.bases}
		s.Score[Home], s.Score[Away] = c.home, c.away
		if got := s.IsPressure(); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
