package state

// EndHalf closes a half-inning after the third out (or a walk-off): it
// records the half's runs in the line score, clears the bases and returns
// how many runners were left on. Outs stay as they are, so the inning_end
// snapshot shows the three outs; StartNextHalf resets them.
func (s *GameState) EndHalf() (leftOnBase int) {
	for i, r := range s.Bases {
		if !r.Empty() {
			leftOnBase++
		}
		s.Bases[i] = RunnerRef{}
	}
	b := s.Batting()
	s.LineScore[b] = append(s.LineScore[b], s.HalfRuns)
	s.Balls, s.Strikes, s.PitchOfPA = 0, 0, 0
	return leftOnBase
}

// GameOverAfterHalf reports whether the game ends once the current half is
// complete:
//   - after the top of the last regulation inning or later, if the home team
//     leads, the bottom half isn't played;
//   - after a bottom half from the last regulation inning on, if the score
//     isn't tied. (A home lead there is normally a walk-off already.)
func (s *GameState) GameOverAfterHalf() bool {
	if s.Inning < s.Innings {
		return false
	}
	if s.Half == Top {
		return s.Score[Home] > s.Score[Away]
	}
	return s.Score[Home] != s.Score[Away]
}

// StartNextHalf moves to the next half-inning and resets outs, count and
// the half's totals. With autoRunner set, from the first extra inning on,
// the batter due up last in the previous inning starts on second, charged
// to no pitcher (an unearned run). It returns that runner, if any.
func (s *GameState) StartNextHalf(autoRunner bool) (placed RunnerRef) {
	if s.Half == Top {
		s.Half = Bottom
	} else {
		s.Half = Top
		s.Inning++
	}
	s.Outs, s.Balls, s.Strikes, s.PitchOfPA = 0, 0, 0, 0
	s.HalfRuns, s.HalfHits, s.HalfErrors = 0, 0, 0
	if autoRunner && s.Inning > s.Innings {
		b := s.Batting()
		n := len(s.Lineups[b])
		prev := (s.BatterIdx[b] + n - 1) % n
		placed = RunnerRef{PlayerID: s.Lineups[b][prev]}
		s.Bases[1] = placed
	}
	return placed
}

// FinishWalkOff ends the game mid-half: the home team's partial inning goes
// in the line score and the game is over.
func (s *GameState) FinishWalkOff() {
	s.LineScore[Home] = append(s.LineScore[Home], s.HalfRuns)
	s.Over, s.WalkOff = true, true
}
