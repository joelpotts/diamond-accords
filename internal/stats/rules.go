package stats

import (
	"errors"
	"fmt"
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// The scoring rules, applied event by event. docs/stats.md describes them
// for people; keep the two in step.

const (
	warningTrack     = "warning_track"     // the bip zone near the fence (engine zones.warningTrackFt)
	abilityTriggered = "ability_triggered" // the custom subtype an ability fires with (E9.4)
)

type ref struct{ side, idx int } // a player's lines: team and batting-order index

type scorer struct {
	box     BoxScore
	started bool
	lineups bool
	players map[domain.PlayerID]ref
	pitcher [2]domain.PlayerID
	catcher [2]domain.PlayerID

	// The current half-inning.
	half     events.Half
	halfOuts int // outs recorded so far

	// The current plate appearance and its ball in play.
	batter     domain.PlayerID
	bipFielder domain.PlayerID
	bipZone    string // where the ball in play landed, for warning-track flyouts
	// A sacrifice fly's putouts are counted when the play is over: the
	// payload doesn't say how many outs the play made.
	sacPending   bool
	sacPitcher   *PitchingLine
	playOutsFrom int // outs before the current ball in play
	// Runners thrown out on the play (E2b.4): credited on a hit, which
	// has no out event of its own; an out event's chain covers its own.
	throwOuts []events.Throw
	// paDone: the current plate appearance has an outcome. One cut short
	// by the third out (caught stealing, a pickoff) or a walk-off between
	// pitches (E2b.5) doesn't count as a plate appearance.
	paDone    bool
	paPitcher *PitchingLine
	// A batter who made an out is charged with the runners still on base
	// when his plate appearance is over.
	lobBatter *BattingLine
	lastBases events.Bases

	end *events.GameEnd
}

func newScorer() *scorer { return &scorer{players: map[domain.PlayerID]ref{}} }

func (s *scorer) bat(id domain.PlayerID) (*BattingLine, error) {
	r, ok := s.players[id]
	if !ok {
		return nil, fmt.Errorf("unknown player %q", id)
	}
	return &s.box.Batting[r.side][r.idx], nil
}

func (s *scorer) field(id domain.PlayerID) (*FieldingLine, error) {
	r, ok := s.players[id]
	if !ok {
		return nil, fmt.Errorf("unknown fielder %q", id)
	}
	return &s.box.Fielding[r.side][r.idx], nil
}

func (s *scorer) observe(ev events.Envelope) error {
	if !s.started {
		if _, ok := ev.Payload.(events.GameStart); !ok {
			return errors.New("the log doesn't start with game_start")
		}
		s.started = true
		s.box.GameID = ev.GameID
		return nil
	}
	if !s.lineups {
		la, ok := ev.Payload.(events.LineupsAnnounced)
		if !ok {
			return errors.New("no lineups_announced after game_start")
		}
		return s.setLineups(la)
	}

	bat, fld := battingSide(ev.SimTime.Half), 1-battingSide(ev.SimTime.Half)
	pit := &s.box.Pitching[fld]

	// Outs in the state so far this half (for sacrifice putouts). Pitching
	// outs are credited with the putouts instead: on a walk-off the engine
	// stops the play when the winning run scores, so the state can miss an
	// out the out payload (and a scorer) counts.
	if ev.Type != events.TypeInningStart && ev.Type != events.TypeInningEnd && ev.State.Half == s.half && ev.State.Outs > s.halfOuts {
		s.halfOuts = ev.State.Outs
	}
	if ev.Type != events.TypeInningEnd && ev.Type != events.TypeInningStart && ev.State.Half == s.half {
		s.lastBases = ev.State.Bases
	}

	switch p := ev.Payload.(type) {
	case events.InningStart:
		s.half, s.halfOuts = p.Half, 0
		s.lastBases = events.Bases{}
		s.box.LineScore[bat] = append(s.box.LineScore[bat], 0)

	case events.PlateAppearanceStart:
		s.endPlay()
		s.batter, s.bipFielder, s.bipZone, s.paDone = p.BatterID, "", "", false
		l, err := s.bat(p.BatterID)
		if err != nil {
			return err
		}
		l.PA++
		pit.BF++
		s.paPitcher = pit

	case events.Pitch:
		// The batter saw it even if the plate appearance is cut short.
		l, err := s.bat(p.BatterID)
		if err != nil {
			return err
		}
		l.PitchesSeen++
		if p.Result == events.ResultFoul {
			l.Fouls++
		}
		pit.Pitches++
		if p.Result != events.ResultBall && p.Result != events.ResultHBP {
			pit.Strikes++
		}

	case events.BallInPlay:
		// No outs are recorded by ball_in_play itself: this is the count
		// before the play.
		s.bipFielder, s.playOutsFrom, s.throwOuts = p.FielderID, s.halfOuts, nil
		s.bipZone = p.Zone
		if p.Bunt {
			l, err := s.bat(p.BatterID)
			if err != nil {
				return err
			}
			l.Bunts++
		}

	case events.Strikeout:
		s.paDone = true
		l, err := s.bat(p.BatterID)
		if err != nil {
			return err
		}
		l.AB++
		l.SO++
		pit.SO++
		s.lobBatter = l
		c, err := s.field(s.catcher[fld])
		if err != nil {
			return err
		}
		c.PO++ // the catcher catches strike three
		pit.Outs++

	case events.Walk:
		s.paDone = true
		l, err := s.bat(p.BatterID)
		if err != nil {
			return err
		}
		l.BB++
		pit.BB++

	case events.HitByPitch:
		s.paDone = true
		l, err := s.bat(p.BatterID)
		if err != nil {
			return err
		}
		l.HBP++
		pit.HBP++

	case events.Throw:
		if p.Out {
			s.throwOuts = append(s.throwOuts, p)
		}

	// The running game (E2b.5): steals, and the outs it makes outside any
	// out event: caught stealing (the catcher assists, the tagger puts him
	// out) and pickoffs (the pitcher assists, the receiver puts him out).
	case events.StolenBase:
		l, err := s.bat(p.RunnerID)
		if err != nil {
			return err
		}
		l.SB++
	case events.CaughtStealing:
		l, err := s.bat(p.RunnerID)
		if err != nil {
			return err
		}
		l.CS++
		if err := s.runningOut(p.CatcherID, p.TaggerID, pit); err != nil {
			return err
		}
	case events.PickoffAttempt:
		if p.Result == events.PickoffOut {
			if err := s.runningOut(p.PitcherID, p.ReceiverID, pit); err != nil {
				return err
			}
		}

	case events.Hit:
		s.paDone = true
		l, err := s.bat(p.BatterID)
		if err != nil {
			return err
		}
		l.AB++
		l.H++
		switch p.Kind {
		case events.Double:
			l.D2B++
		case events.Triple:
			l.D3B++
		}
		pit.H++
		s.box.Totals[bat].H++
		if err := s.creditThrowOuts(pit); err != nil {
			return err
		}

	case events.HomeRun:
		s.paDone = true
		l, err := s.bat(p.BatterID)
		if err != nil {
			return err
		}
		l.AB++
		l.H++
		l.HR++
		l.HRLongFt = max(l.HRLongFt, int(math.Round(p.Distance)))
		pit.H++
		pit.HR++
		s.box.Totals[bat].H++

	case events.Out:
		s.paDone = true
		l, err := s.bat(p.BatterID)
		if err != nil {
			return err
		}
		l.AB++ // a fielder's choice is an at-bat too
		s.lobBatter = l
		if (p.Kind == events.OutFly || p.Kind == events.OutLine) && s.bipZone == warningTrack {
			l.WTFlyouts++
		}
		if p.OutsOnPlay >= 2 {
			s.box.Team[fld].DPTurned++ // once per play, a triple play too
		}
		if err := s.creditOut(p); err != nil {
			return err
		}
		pit.Outs += max(1, p.OutsOnPlay)

	case events.Sacrifice:
		s.paDone = true
		l, err := s.bat(p.BatterID)
		if err != nil {
			return err
		}
		switch p.Kind {
		case events.SacrificeFly:
			l.SF++
			if s.bipZone == warningTrack {
				l.WTFlyouts++
			}
		default: // bunts (E2b.6)
			l.SH++
		}
		s.sacPending, s.sacPitcher = true, pit

	case events.Error:
		f, err := s.field(p.FielderID)
		if err != nil {
			return err
		}
		f.E++
		s.box.Totals[fld].E++
		// The batter reached on the error: an at-bat without a hit.
		if l, err := s.bat(s.batter); err == nil && s.bipFielder != "" {
			l.AB++
			s.paDone = true
		}

	case events.RunScored:
		l, err := s.bat(p.RunnerID)
		if err != nil {
			return err
		}
		l.R++
		if p.BatterID != "" { // the engine leaves it out on errors and GIDPs
			b, err := s.bat(p.BatterID)
			if err != nil {
				return err
			}
			b.RBI++
		}
		pit.R++
		if p.Earned {
			pit.ER++
		}
		s.box.Totals[bat].R++
		if n := len(s.box.LineScore[bat]); n > 0 {
			s.box.LineScore[bat][n-1]++
		}
		// Totals.R is the running score: the fielding team trails by this.
		behind := s.box.Totals[bat].R - s.box.Totals[fld].R
		s.box.Team[fld].MaxDeficit = max(s.box.Team[fld].MaxDeficit, behind)

	case events.WildPitch:
		pit.WP++

	case events.Custom:
		// Hooks write custom events: one that doesn't parse, or names a
		// player who isn't in the game, is skipped rather than breaking a
		// final game's stats.
		if p.Subtype == abilityTriggered {
			if a, err := events.ParseAbilityTriggered(p); err == nil {
				if l, err := s.bat(a.PlayerID); err == nil {
					l.AbilityTriggers++
				}
			}
		}

	case events.InningEnd:
		s.endPlay()
		s.box.Totals[battingSide(p.Half)].LOB += p.LeftOnBase

	case events.GameEnd:
		s.endPlay()
		end := p
		s.end = &end
		if p.WalkOff {
			s.box.Team[Away].WalkOffLoss = true // only the home team walks off
		}
	}
	return nil
}

// endPlay closes the previous plate appearance: a sacrifice's putouts and
// the LOB charged to a batter who made an out.
// runningOut credits an out between pitches: an assist to the thrower, a
// putout to the fielder who made it, an out to the pitcher.
func (s *scorer) runningOut(thrower, fielder domain.PlayerID, pit *PitchingLine) error {
	from, err := s.field(thrower)
	if err != nil {
		return err
	}
	to, err := s.field(fielder)
	if err != nil {
		return err
	}
	if from != to {
		from.A++
	}
	to.PO++
	pit.Outs++
	return nil
}

// creditThrowOuts credits runners thrown out on a hit: an assist to the
// thrower, a putout to the receiver, an out to the pitcher.
func (s *scorer) creditThrowOuts(pit *PitchingLine) error {
	for _, t := range s.throwOuts {
		from, err := s.field(t.FielderID)
		if err != nil {
			return err
		}
		to, err := s.field(t.ReceiverID)
		if err != nil {
			return err
		}
		if from != to {
			from.A++
		}
		to.PO++
		pit.Outs++
	}
	s.throwOuts = nil
	return nil
}

func (s *scorer) endPlay() {
	if s.batter != "" && !s.paDone {
		if l, err := s.bat(s.batter); err == nil {
			l.PA--
		}
		s.paPitcher.BF--
	}
	s.batter, s.paDone = "", true
	if s.sacPending {
		s.sacPending = false
		outs := max(1, s.halfOuts-s.playOutsFrom)
		if f, err := s.field(s.bipFielder); err == nil {
			f.PO += outs
		}
		s.sacPitcher.Outs += outs
	}
	if s.lobBatter != nil {
		for _, r := range s.lastBases {
			if r != "" {
				s.lobBatter.LOB++
			}
		}
		s.lobBatter = nil
	}
}

// creditOut credits putouts, assists and double plays from an out's
// fielder chain (e.g. 6-4-3 is shortstop, second baseman, first baseman):
// every fielder who threw gets an assist, the last OutsOnPlay fielders get
// a putout each (extra outs beyond the chain go to the last fielder), and
// on a double or triple play every fielder involved gets a DP.
func (s *scorer) creditOut(p events.Out) error {
	chain := p.FielderIDs
	if len(chain) == 0 {
		return errors.New("out without fielders")
	}
	outs := max(1, p.OutsOnPlay)
	lines := make([]*FieldingLine, len(chain))
	for i, id := range chain {
		f, err := s.field(id)
		if err != nil {
			return err
		}
		lines[i] = f
	}
	assisted := map[*FieldingLine]bool{}
	for _, f := range lines[:len(lines)-1] {
		if !assisted[f] {
			f.A++
			assisted[f] = true
		}
	}
	po := min(outs, len(lines))
	for _, f := range lines[len(lines)-po:] {
		f.PO++
	}
	lines[len(lines)-1].PO += outs - po
	if outs >= 2 {
		seen := map[*FieldingLine]bool{}
		for _, f := range lines {
			if !seen[f] {
				f.DP++
				seen[f] = true
			}
		}
	}
	return nil
}

func (s *scorer) setLineups(la events.LineupsAnnounced) error {
	for side, tl := range []events.TeamLineup{la.Away, la.Home} {
		if len(tl.Entries) != domain.LineupSize {
			return fmt.Errorf("%s lineup has %d batters, want %d", tl.TeamID, len(tl.Entries), domain.LineupSize)
		}
		for i, e := range tl.Entries {
			if _, dup := s.players[e.PlayerID]; dup {
				return fmt.Errorf("player %s listed twice", e.PlayerID)
			}
			s.players[e.PlayerID] = ref{side, i}
			s.box.Batting[side] = append(s.box.Batting[side], BattingLine{
				PlayerID: e.PlayerID, TeamID: tl.TeamID, BattingOrder: i + 1, Position: e.Position,
			})
			s.box.Fielding[side] = append(s.box.Fielding[side], FieldingLine{
				PlayerID: e.PlayerID, TeamID: tl.TeamID, Position: e.Position,
			})
			switch e.Position {
			case domain.PosP:
				s.pitcher[side] = e.PlayerID
			case domain.PosC:
				s.catcher[side] = e.PlayerID
			}
		}
		if s.pitcher[side] == "" || s.catcher[side] == "" {
			return fmt.Errorf("%s lineup has no pitcher or no catcher", tl.TeamID)
		}
		s.box.Pitching[side] = PitchingLine{PlayerID: s.pitcher[side], TeamID: tl.TeamID}
	}
	s.lineups = true
	return nil
}

func (s *scorer) finish() (BoxScore, error) {
	if !s.lineups {
		return BoxScore{}, fmt.Errorf("%w: no lineups", ErrMalformed)
	}
	s.endPlay()
	b := s.box
	b.Innings = max(len(b.LineScore[Away]), len(b.LineScore[Home]))
	if s.end != nil {
		b.Final, b.Innings = true, s.end.Innings
		winner := Home
		if s.end.Away > s.end.Home {
			winner = Away
		}
		b.Pitching[winner].Decision, b.Pitching[1-winner].Decision = Win, Loss
		b.Decisions = Decisions{W: b.Pitching[winner].PlayerID, L: b.Pitching[1-winner].PlayerID}
	}
	return b, nil
}
