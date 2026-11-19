package state

import (
	"fmt"

	"baseball-sim/internal/engine/events"
)

// PAEnd says whether a pitch ended the plate appearance, and how.
type PAEnd uint8

// Plate-appearance endings after a pitch.
const (
	PAContinues PAEnd = iota
	PAWalk
	PAStrikeout
	PAHitByPitch
	PAInPlay
)

// ApplyPitch updates the count for a pitch result. Ball four leaves the
// count at 4 balls and strike three at 3 strikes until EndPA, so the
// outcome event's snapshot shows the deciding count. A foul with two
// strikes changes nothing.
func (s *GameState) ApplyPitch(r events.PitchResult) (PAEnd, error) {
	switch r {
	case events.ResultBall:
		s.Balls++
		if s.Balls == 4 {
			return PAWalk, nil
		}
	case events.ResultCalledStrike, events.ResultSwingingStrike:
		s.Strikes++
		if s.Strikes == 3 {
			return PAStrikeout, nil
		}
	case events.ResultFoul:
		if s.Strikes < 2 {
			s.Strikes++
		}
	case events.ResultHBP:
		return PAHitByPitch, nil
	case events.ResultInPlay:
		return PAInPlay, nil
	default:
		return PAContinues, fmt.Errorf("state: unknown pitch result %q", r)
	}
	return PAContinues, nil
}

// EndPA closes a plate appearance: the next batter is due up (slot 9 wraps
// to slot 1), the pitcher has faced one more batter, and the count resets.
func (s *GameState) EndPA() {
	b := s.Batting()
	s.BatterIdx[b] = (s.BatterIdx[b] + 1) % len(s.Lineups[b])
	s.Pitcher[s.Fielding()].BattersFaced++
	s.Balls, s.Strikes, s.PitchOfPA = 0, 0, 0
}

// ForcedMoves are the moves for a walk or hit-by-pitch: the batter takes
// first and only forced runners advance, lead runner first so no two
// runners ever share a base mid-play. A runner forced from third scores.
func ForcedMoves(bases [3]RunnerRef) []RunnerMove {
	var moves []RunnerMove
	// Runners are forced only through an unbroken chain from first.
	forced := 0
	for forced < 3 && !bases[forced].Empty() {
		forced++
	}
	for base := forced; base >= 1; base-- {
		moves = append(moves, RunnerMove{From: base, To: base + 1})
	}
	return append(moves, RunnerMove{From: Batter, To: 1})
}
