package bip

import (
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/prob"
	"baseball-sim/internal/engine/state"
)

// Runner moves for each result. Moves list the lead runner first, so a
// runner always leaves a base before anyone arrives on it (the engine
// rejects anything else). Each function only reads the rolls it is given;
// the resolver always draws the same number of running rolls.

// situation is what the advancement rules need.
type situation struct {
	on    [3]bool    // runner on first, second, third
	speed [3]float64 // runner (Speed + BaseRunning)/2 − 50, per base
	outs  int
}

// adjust is a base chance shifted by runner speed (and a bonus in log-odds).
func adjust(c engine.BIPConstants, base, speedDiff, bonus float64) float64 {
	return prob.Sigmoid(prob.Logit(base) + c.Advance.KSpeed*speedDiff/50 + bonus)
}

func move(from, to int) state.RunnerMove { return state.RunnerMove{From: from, To: to} }

// singleMoves: runners from third score; from second score with a chance
// (better in the gaps and for fast runners) or stop at third; from first
// reach third with a chance when it's free, else second.
func singleMoves(c engine.BIPConstants, s situation, gapOrLine bool, rolls [4]float64) []state.RunnerMove {
	bonus := 0.0
	if gapOrLine {
		bonus = c.Advance.GapBonus
	}
	var m []state.RunnerMove
	thirdFree := true
	if s.on[2] {
		m = append(m, move(3, 4))
	}
	if s.on[1] {
		if rolls[1] < adjust(c, c.Advance.SingleScoreFrom2nd, s.speed[1], bonus) {
			m = append(m, move(2, 4))
		} else {
			m = append(m, move(2, 3))
			thirdFree = false
		}
	}
	if s.on[0] {
		if thirdFree && rolls[0] < adjust(c, c.Advance.SingleFirstToThird, s.speed[0], bonus) {
			m = append(m, move(1, 3))
		} else {
			m = append(m, move(1, 2))
		}
	}
	return append(m, move(0, 1))
}

// doubleMoves: runners from second and third score; from first score
// with a chance, else stop at third.
func doubleMoves(c engine.BIPConstants, s situation, gapOrLine bool, rolls [4]float64) []state.RunnerMove {
	bonus := 0.0
	if gapOrLine {
		bonus = c.Advance.GapBonus
	}
	var m []state.RunnerMove
	for base := 3; base >= 2; base-- {
		if s.on[base-1] {
			m = append(m, move(base, 4))
		}
	}
	if s.on[0] {
		if rolls[0] < adjust(c, c.Advance.DoubleScoreFrom1st, s.speed[0], bonus) {
			m = append(m, move(1, 4))
		} else {
			m = append(m, move(1, 3))
		}
	}
	return append(m, move(0, 2))
}

// clearBases: everyone scores; the batter ends at batterTo (3 or 4).
func clearBases(s situation, batterTo int) []state.RunnerMove {
	var m []state.RunnerMove
	for base := 3; base >= 1; base-- {
		if s.on[base-1] {
			m = append(m, move(base, 4))
		}
	}
	return append(m, move(0, batterTo))
}

// errorMoves: the batter reaches first and every runner moves up one.
func errorMoves(s situation) []state.RunnerMove {
	var m []state.RunnerMove
	for base := 3; base >= 1; base-- {
		if s.on[base-1] {
			m = append(m, move(base, base+1))
		}
	}
	return append(m, move(0, 1))
}

// forcedAhead returns the moves for runners forced by the batter reaching
// first, lead runner first (only an unbroken chain from first is forced).
func forcedAhead(s situation) []state.RunnerMove {
	n := 0
	for n < 3 && s.on[n] {
		n++
	}
	var m []state.RunnerMove
	for base := n; base >= 1; base-- {
		m = append(m, move(base, base+1))
	}
	return m
}

// groundKind says how a ground-ball out was made.
type groundKind uint8

const (
	groundAtFirst groundKind = iota // the batter is out at first
	groundForce                     // runner forced at second, batter safe
	groundDP                        // double play
)

// groundOutMoves: with a runner on first and fewer than two outs, a double
// play (dpChance), else a force at second or the out at first with forced
// runners moving up. Otherwise the batter is out at first and, with fewer
// than two outs, a runner on third may score and one on second may take
// third.
func groundOutMoves(c engine.BIPConstants, s situation, dpChance float64, rolls [4]float64) ([]state.RunnerMove, groundKind) {
	if s.on[0] && s.outs < 2 {
		var m []state.RunnerMove
		// Runners ahead of the force: third scores only if forced or on a
		// DP that isn't the third out (the engine's third-out rule handles
		// the rest), second moves to third.
		if s.on[2] {
			m = append(m, move(3, 4))
		}
		if s.on[1] {
			m = append(m, move(2, 3))
		}
		switch {
		case rolls[3] < dpChance:
			m = append(m, state.RunnerMove{From: 1, To: 2, Out: true, Force: true}, state.RunnerMove{From: 0, To: 1, Out: true})
			return m, groundDP
		case rolls[2] < c.Advance.ForceAtSecond:
			m = append(m, state.RunnerMove{From: 1, To: 2, Out: true, Force: true}, move(0, 1))
			return m, groundForce
		default:
			m = append(forcedAhead(s), state.RunnerMove{From: 0, To: 1, Out: true})
			return m, groundAtFirst
		}
	}

	var m []state.RunnerMove
	if s.outs < 2 {
		thirdFree := !s.on[2]
		if s.on[2] && rolls[2] < adjust(c, c.Advance.GroundScoreFrom3rd, s.speed[2], 0) {
			m = append(m, move(3, 4))
			thirdFree = true
		}
		if s.on[1] && thirdFree && rolls[1] < adjust(c, c.Advance.GroundSecondToThird, s.speed[1], 0) {
			m = append(m, move(2, 3))
		}
	}
	return append(m, state.RunnerMove{From: 0, To: 1, Out: true}), groundAtFirst
}

// flyOutMoves: the catch first; then, with fewer than two outs, a runner on
// third tags and scores by depth (a sac fly), and one on second may tag to
// third on a deep fly when third is free.
func flyOutMoves(c engine.BIPConstants, s situation, depth float64, deep bool, rolls [4]float64) ([]state.RunnerMove, bool) {
	m := []state.RunnerMove{{From: 0, To: 1, Out: true}}
	if s.outs >= 2 {
		return m, false
	}
	sac := false
	thirdFree := !s.on[2]
	if s.on[2] && rolls[2] < adjust(c, depth, s.speed[2], 0) {
		m = append(m, move(3, 4))
		sac, thirdFree = true, true
	}
	if s.on[1] && deep && thirdFree && rolls[1] < c.Advance.TagSecondToThird {
		m = append(m, move(2, 3))
	}
	return m, sac
}

// lineOutMoves: the catch, and now and then the lead runner doubled off.
func lineOutMoves(c engine.BIPConstants, s situation, rolls [4]float64) []state.RunnerMove {
	m := []state.RunnerMove{{From: 0, To: 1, Out: true}}
	if s.outs >= 2 || rolls[3] >= c.Advance.LineDoubledOff {
		return m
	}
	for base := 3; base >= 1; base-- {
		if s.on[base-1] {
			return append(m, state.RunnerMove{From: base, To: base, Out: true})
		}
	}
	return m
}
