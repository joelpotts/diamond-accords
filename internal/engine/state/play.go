package state

import (
	"fmt"
	"slices"

	"baseball-sim/internal/domain"
)

// RunnerMove moves the batter (From 0) or a runner (From 1-3) toward To
// (1-3, or 4 for home). With Out set, the runner is put out trying to reach
// To, or doubled off at To == From. Moves in a play are applied in order,
// so list the lead runner first.
type RunnerMove struct {
	From, To int
	Out      bool
	// Force marks an out made on a force play. A force out (or the batter
	// out before reaching first) as the third out cancels every run on the
	// play.
	Force bool
}

// Play is what a ball in play, walk or hit-by-pitch does to the runners.
type Play struct {
	Moves    []RunnerMove
	HomeRun  bool // on a walk-off home run every runner scores
	Unearned bool // runs on this play are unearned (error)
	NoRBI    bool // no RBI credit (errors, double plays)
}

// ScoredRun is a run that counts.
type ScoredRun struct {
	RunnerID             domain.PlayerID
	ResponsiblePitcherID domain.PlayerID // "" for the automatic runner
	BatterID             domain.PlayerID // RBI credit; "" for none
	Earned               bool
}

// Step is one move of a planned play.
type Step struct {
	Runner RunnerRef
	Move   RunnerMove
	Run    *ScoredRun // set when the move scores a run that counts
}

// Plan is a validated play, ready to apply step by step.
type Plan struct {
	Steps []Step
	Outs  int // outs recorded
	Runs  int // runs that count
	// Nullified counts runs that crossed but don't count (third-out rule).
	Nullified int
	// WalkOff: the play wins the game; steps after the winning run were
	// dropped (unless it was a home run).
	WalkOff bool
}

// PlanPlay validates p against the current state and works out what
// happens, without changing s. batter is the batter-runner. It returns an
// error for an impossible play: no runner on a From base, a runner moving
// twice, two runners on one base, or more than three outs.
//
// Rules applied, in this order:
//  1. Moves after the third out don't happen.
//  2. Third-out rule: if the third out is the batter before reaching first
//     (a batter move to 1) or a force out, no run on the play counts. On
//     any other third out (a timing play), runs listed before it count and
//     moves after it don't happen: list moves in the order they happen.
//  3. Walk-off: in the bottom of the last regulation inning or later, the
//     play ends when the home team takes the lead, so only the runs needed
//     to win count, except on a home run, where everyone scores.
func (s *GameState) PlanPlay(p Play, batter domain.PlayerID) (Plan, error) {
	outsOnPlay := 0
	for _, m := range p.Moves {
		if m.Out {
			outsOnPlay++
		}
	}
	if s.Outs+outsOnPlay > 3 {
		return Plan{}, fmt.Errorf("state: play records %d outs with %d already", outsOnPlay, s.Outs)
	}

	bases := s.Bases
	outs := s.Outs
	pitcher := s.PitcherID()
	var steps []Step
	var moved []domain.PlayerID
	thirdOutCancels := false

	for i, m := range p.Moves {
		if outs == 3 {
			break // nothing happens after the third out
		}
		// Runners only move forward. The exception is an out at the base
		// the runner started from (doubled off on a line drive).
		forward := m.To > m.From || (m.Out && m.To == m.From)
		if m.From < Batter || m.From > 3 || m.To < 1 || m.To > HomePlate || !forward {
			return Plan{}, fmt.Errorf("state: move %d: %d -> %d is not a valid move", i, m.From, m.To)
		}
		var r RunnerRef
		if m.From == Batter {
			r = RunnerRef{PlayerID: batter, ResponsiblePitcher: pitcher}
		} else {
			r = bases[m.From-1]
			if r.Empty() {
				return Plan{}, fmt.Errorf("state: move %d: no runner on base %d", i, m.From)
			}
			bases[m.From-1] = RunnerRef{}
		}
		if slices.Contains(moved, r.PlayerID) {
			return Plan{}, fmt.Errorf("state: move %d: %s moves twice", i, r.PlayerID)
		}
		moved = append(moved, r.PlayerID)

		step := Step{Runner: r, Move: m}
		switch {
		case m.Out:
			outs++
			// The batter out before reaching first (To 1), or a force:
			// the batter-runner thrown out stretching a hit isn't (E2b.4).
			if outs == 3 && (m.From == Batter && m.To == 1 || m.Force) {
				thirdOutCancels = true
			}
		case m.To == HomePlate:
			step.Run = &ScoredRun{
				RunnerID:             r.PlayerID,
				ResponsiblePitcherID: r.ResponsiblePitcher,
				Earned:               !p.Unearned && r.ResponsiblePitcher != "",
			}
			if !p.NoRBI {
				step.Run.BatterID = batter
			}
		default:
			if !bases[m.To-1].Empty() {
				return Plan{}, fmt.Errorf("state: move %d: base %d is already occupied", i, m.To)
			}
			bases[m.To-1] = r
		}
		steps = append(steps, step)
	}

	plan := Plan{Outs: outs - s.Outs}
	// Third-out rule: no run on the play counts, so those runners never
	// touched home. The inning is over, so only the outs matter: every other
	// move is dropped too and runners stay where they were. (Dropping just
	// the scoring moves would let a trailing runner land on a base its lead
	// runner never left.)
	if thirdOutCancels {
		kept := steps[:0]
		for _, st := range steps {
			if st.Run != nil {
				plan.Nullified++
			}
			if st.Move.Out {
				kept = append(kept, st)
			}
		}
		steps = kept
	}

	// Walk-off: stop at the winning run (a home run plays out in full).
	if s.Half == Bottom && s.Inning >= s.Innings {
		home, away := s.Score[Home], s.Score[Away]
		for i, st := range steps {
			if st.Run == nil {
				continue
			}
			home++
			if home > away {
				plan.WalkOff = true
				if !p.HomeRun {
					steps = steps[:i+1]
				}
				break
			}
		}
	}

	for _, st := range steps {
		if st.Run != nil {
			plan.Runs++
		}
	}
	plan.Steps = steps
	return plan, nil
}

// ApplyMove applies one step's movement (not its run: see ScoreRun, so an
// event can be emitted between the two).
func (s *GameState) ApplyMove(st Step) {
	m := st.Move
	if m.From != Batter {
		s.Bases[m.From-1] = RunnerRef{}
	}
	switch {
	case m.Out:
		s.Outs++
		s.Pitcher[s.Fielding()].OutsRecorded++
	case m.To < HomePlate:
		s.Bases[m.To-1] = st.Runner
	}
}

// ScoreRun adds a run for the batting team.
func (s *GameState) ScoreRun() {
	s.Score[s.Batting()]++
	s.HalfRuns++
	s.Pitcher[s.Fielding()].RunsAllowed++
}

// ApplyPlay plans and applies a whole play at once.
func (s *GameState) ApplyPlay(p Play, batter domain.PlayerID) (Plan, error) {
	plan, err := s.PlanPlay(p, batter)
	if err != nil {
		return plan, err
	}
	for _, st := range plan.Steps {
		s.ApplyMove(st)
		if st.Run != nil {
			s.ScoreRun()
		}
	}
	if plan.WalkOff {
		s.FinishWalkOff()
	}
	return plan, nil
}
