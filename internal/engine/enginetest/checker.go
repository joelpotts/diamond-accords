package enginetest

import (
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
)

// Checker verifies a game's invariants after every event (§17, E2.9).
//
// It keeps its own copy of the game state, folded directly from event
// payloads (D3: state is a fold over events), and compares it with every
// event's snapshot. It deliberately shares no code with the engine's rules
// (internal/engine/state): a bug there must show up as a disagreement here.
type Checker struct {
	// From the setup.
	lineups    [2][domain.LineupSize]domain.PlayerID
	pitchers   [2]domain.PlayerID
	teams      [2]domain.TeamID
	innings    int
	autoRunner bool

	// The folded state.
	seq            int64
	started, done  bool
	inning         int
	half           events.Half
	outs           int
	balls, strikes int
	bases          [3]domain.PlayerID
	score          [2]int
	pitchCount     [2]int
	nextSlot       [2]int          // next lineup slot due per team
	atBat          domain.PlayerID // batter of the open plate appearance
	paOpen         bool            // between plate_appearance_start and the PA's end
	paOver         bool            // the PA's deciding pitch has been thrown
	lastPitch      events.PitchResult
	halfRuns       int
	halfHits       int
	pendingRun     domain.PlayerID // runner who reached home, awaiting run_scored
	lastType       events.Type     // the last engine event's: hooks' custom events sit between them (E10.6)
	halfStartScore [2]int          // score when the current half began
	inningsStarted int
	wind           *events.Wind // the last weather_report's (E10.1)
	rattled        [2]bool      // per fielding side: pitcher_rattled seen, pitcher_settled not yet (E24.2)
	pendingPA      bool         // a pitcher_rattled/settled awaits its plate_appearance_start (PA-start hooks' custom events may come between)
}

// NewChecker returns a checker for a game built from s.
func NewChecker(s engine.Setup) *Checker {
	c := &Checker{innings: s.Rules.Innings, autoRunner: s.Rules.ExtraInningRunner, inning: 1, half: events.Top}
	for side, ts := range []engine.TeamSnapshot{s.Away, s.Home} {
		for i, slot := range ts.Lineup() {
			c.lineups[side][i] = slot.PlayerID
		}
		c.pitchers[side] = ts.Pitcher()
		c.teams[side] = ts.Team.ID
	}
	return c
}

// Done reports whether game_end was seen.
func (c *Checker) Done() bool { return c.done }

func (c *Checker) batting() int {
	if c.half == events.Bottom {
		return 1
	}
	return 0
}

// Check folds one event and returns the first violation, naming its seq.
func (c *Checker) Check(ev events.Event) error {
	if err := c.check(ev); err != nil {
		return fmt.Errorf("seq %d %s: %w", ev.Seq, ev.Type, err)
	}
	return nil
}

func (c *Checker) check(ev events.Event) error {
	switch {
	case c.done:
		return fmt.Errorf("event after game_end")
	case ev.Seq != c.seq+1:
		return fmt.Errorf("seq follows %d: not contiguous", c.seq)
	case !c.started && ev.Type != events.TypeGameStart:
		return fmt.Errorf("the first event must be game_start")
	}
	c.seq = ev.Seq
	if c.pendingRun != "" && ev.Type != events.TypeRunScored {
		return fmt.Errorf("%s crossed home but no run_scored followed", c.pendingRun)
	}

	if c.pendingPA && ev.Type != events.TypePlateAppearanceStart && ev.Type != events.TypeCustom {
		return fmt.Errorf("pitcher_rattled/settled not followed by plate_appearance_start")
	}
	if err := c.apply(ev); err != nil {
		return err
	}
	if ev.Type != events.TypeCustom {
		c.lastType = ev.Type
	}

	// Range checks on the folded state (which the snapshot must equal).
	if c.outs < 0 || c.outs > 3 {
		return fmt.Errorf("%d outs", c.outs)
	}
	maxBalls, maxStrikes := 3, 2
	if c.paOver {
		maxBalls, maxStrikes = 4, 3 // only between the deciding pitch and the next PA
	}
	if c.balls > maxBalls || c.strikes > maxStrikes {
		return fmt.Errorf("count %d-%d", c.balls, c.strikes)
	}
	if c.inning < 1 {
		return fmt.Errorf("inning %d", c.inning)
	}
	return c.compare(ev.State)
}

// apply folds one event into the state, checking event-specific rules.
func (c *Checker) apply(ev events.Event) error {
	bat, fld := c.batting(), 1-c.batting()
	switch p := ev.Payload.(type) {
	case events.WeatherReport:
		if !c.started {
			return fmt.Errorf("weather_report before game_start")
		}
		if p.Dome && (p.WindDir != domain.WindCalm || p.WindMph != 0) {
			return fmt.Errorf("wind %v mph %s under a dome", p.WindMph, p.WindDir)
		}
		c.wind = &events.Wind{Mph: p.WindMph, Dir: p.WindDir}
	case events.GameStart:
		if c.started {
			return fmt.Errorf("second game_start")
		}
		c.started = true
		if p.AwayTeamID != c.teams[0] || p.HomeTeamID != c.teams[1] {
			return fmt.Errorf("teams %s at %s, want %s at %s", p.AwayTeamID, p.HomeTeamID, c.teams[0], c.teams[1])
		}

	case events.LineupsAnnounced:
		for side, tl := range []events.TeamLineup{p.Away, p.Home} {
			if len(tl.Entries) != domain.LineupSize {
				return fmt.Errorf("team %d lineup has %d entries", side, len(tl.Entries))
			}
			for i, e := range tl.Entries {
				if e.PlayerID != c.lineups[side][i] {
					return fmt.Errorf("team %d slot %d is %s, want %s", side, i+1, e.PlayerID, c.lineups[side][i])
				}
				if (e.Position == domain.PosP) != (e.PlayerID == c.pitchers[side]) {
					return fmt.Errorf("team %d: the pitcher must bat in his own slot at P", side)
				}
			}
		}

	case events.InningStart:
		c.paOpen = false
		wantInning, wantHalf := 1, events.Top
		if c.inningsStarted > 0 {
			wantInning, wantHalf = c.inning, events.Bottom
			if c.half == events.Bottom {
				wantInning, wantHalf = c.inning+1, events.Top
			}
			if c.lastType != events.TypeInningEnd {
				return fmt.Errorf("inning_start without the previous half ending")
			}
		}
		if p.Inning != wantInning || p.Half != wantHalf {
			return fmt.Errorf("%s %d, want %s %d: halves must alternate", p.Half, p.Inning, wantHalf, wantInning)
		}
		c.inningsStarted++
		c.inning, c.half = p.Inning, p.Half
		c.outs, c.balls, c.strikes, c.halfRuns, c.halfHits = 0, 0, 0, 0, 0
		c.halfStartScore = c.score
		if c.autoRunner && c.inning > c.innings {
			b := c.batting()
			c.bases[1] = c.lineups[b][(c.nextSlot[b]+domain.LineupSize-1)%domain.LineupSize]
		}

	// Rattled (E24.2): between plate appearances, right before the next
	// one (only the PA-start hooks' custom events between), alternating per
	// pitcher. The engine has reset the count.
	case events.PitcherRattled, events.PitcherSettled:
		rattled := ev.Type == events.TypePitcherRattled
		if c.paOpen && !c.paOver {
			return fmt.Errorf("inside an open plate appearance")
		}
		if id := pitcherOf(ev.Payload); id != c.pitchers[fld] {
			return fmt.Errorf("pitcher %s, want the fielding team's pitcher %s", id, c.pitchers[fld])
		}
		if c.rattled[fld] == rattled {
			return fmt.Errorf("two in a row for %s", c.pitchers[fld])
		}
		c.rattled[fld] = rattled
		c.paOpen, c.paOver, c.balls, c.strikes = false, false, 0, 0
		c.pendingPA = true

	case events.PlateAppearanceStart:
		c.pendingPA = false
		want := c.lineups[bat][c.nextSlot[bat]]
		if p.BatterID != want || p.LineupSlot != c.nextSlot[bat]+1 {
			return fmt.Errorf("batter %s in slot %d, want %s in slot %d: batting order", p.BatterID, p.LineupSlot, want, c.nextSlot[bat]+1)
		}
		if p.PitcherID != c.pitchers[fld] {
			return fmt.Errorf("pitcher %s, want %s", p.PitcherID, c.pitchers[fld])
		}
		c.nextSlot[bat] = (c.nextSlot[bat] + 1) % domain.LineupSize
		c.atBat, c.paOpen, c.paOver = p.BatterID, true, false
		c.balls, c.strikes = 0, 0
		for _, r := range c.bases {
			if r == p.BatterID {
				return fmt.Errorf("batter %s is also on base", r)
			}
		}

	case events.Pitch:
		if !c.paOpen || c.paOver {
			return fmt.Errorf("pitch outside an open plate appearance")
		}
		if p.PitcherID != c.pitchers[fld] {
			return fmt.Errorf("pitch by %s, want the fielding team's pitcher %s", p.PitcherID, c.pitchers[fld])
		}
		if p.BatterID != c.atBat {
			return fmt.Errorf("pitch to %s, but %s is batting", p.BatterID, c.atBat)
		}
		if p.CountBefore.Balls != c.balls || p.CountBefore.Strikes != c.strikes {
			return fmt.Errorf("count before %d-%d, want %d-%d", p.CountBefore.Balls, p.CountBefore.Strikes, c.balls, c.strikes)
		}
		b, s := c.balls, c.strikes
		switch p.Result {
		case events.ResultBall:
			b++
		case events.ResultCalledStrike, events.ResultSwingingStrike:
			s++
		case events.ResultFoul:
			if s < 2 || p.Bunt { // a foul bunt with two strikes is strike three (E2b.6)
				s++
			}
		case events.ResultInPlay, events.ResultHBP:
		default:
			return fmt.Errorf("unknown result %q", p.Result)
		}
		if p.CountAfter.Balls != b || p.CountAfter.Strikes != s {
			return fmt.Errorf("%s at %d-%d gives %d-%d, not %d-%d", p.Result, c.balls, c.strikes, b, s, p.CountAfter.Balls, p.CountAfter.Strikes)
		}
		c.balls, c.strikes, c.lastPitch = b, s, p.Result
		c.pitchCount[fld]++
		c.paOver = b == 4 || s == 3 || p.Result == events.ResultInPlay || p.Result == events.ResultHBP

	case events.Strikeout:
		if c.strikes != 3 {
			return fmt.Errorf("strikeout at %d strikes", c.strikes)
		}
		c.outs++
	case events.Walk:
		if c.balls != 4 {
			return fmt.Errorf("walk at %d balls", c.balls)
		}
	case events.HitByPitch:
		if c.lastPitch != events.ResultHBP {
			return fmt.Errorf("hit_by_pitch after a %s", c.lastPitch)
		}
	case events.Hit, events.HomeRun:
		c.halfHits++

	case events.RunnerAdvance:
		if p.From == 0 {
			if p.RunnerID != c.atBat {
				return fmt.Errorf("batter-runner %s, but %s is batting", p.RunnerID, c.atBat)
			}
		} else {
			if p.From < 1 || p.From > 3 || c.bases[p.From-1] != p.RunnerID {
				return fmt.Errorf("%s moves from base %d, where %q is", p.RunnerID, p.From, c.baseAt(p.From))
			}
			c.bases[p.From-1] = ""
		}
		switch {
		case p.Out:
			c.outs++
		case p.To >= 1 && p.To <= 3:
			if c.bases[p.To-1] != "" {
				return fmt.Errorf("%s moves to base %d, occupied by %s: a runner on two bases", p.RunnerID, p.To, c.bases[p.To-1])
			}
			c.bases[p.To-1] = p.RunnerID
		case p.To == 4:
			c.pendingRun = p.RunnerID
		default:
			return fmt.Errorf("move to base %d", p.To)
		}
		for _, r := range c.bases {
			if r != "" && !c.onTeam(bat, r) {
				return fmt.Errorf("%s is on base but doesn't bat for this team", r)
			}
		}

	case events.RunScored:
		if p.RunnerID != c.pendingRun {
			return fmt.Errorf("run_scored for %s, but %q crossed home", p.RunnerID, c.pendingRun)
		}
		c.pendingRun = ""
		c.score[bat]++
		c.halfRuns++

	case events.InningEnd:
		if c.paOpen && !c.paOver {
			// The third out came between pitches (caught stealing, a
			// pickoff; E2b.5): this batter leads off next time.
			c.nextSlot[c.batting()] = (c.nextSlot[c.batting()] + domain.LineupSize - 1) % domain.LineupSize
		}
		c.paOpen = false
		if p.Inning != c.inning || p.Half != c.half {
			return fmt.Errorf("inning_end for %s %d during %s %d", p.Half, p.Inning, c.half, c.inning)
		}
		if c.outs != 3 {
			return fmt.Errorf("half ends with %d outs", c.outs)
		}
		lob := 0
		for _, r := range c.bases {
			if r != "" {
				lob++
			}
		}
		if p.Runs != c.halfRuns || p.Hits != c.halfHits || p.LeftOnBase != lob {
			return fmt.Errorf("line score runs %d hits %d LOB %d, events give %d, %d, %d", p.Runs, p.Hits, p.LeftOnBase, c.halfRuns, c.halfHits, lob)
		}
		c.bases = [3]domain.PlayerID{}
		c.balls, c.strikes = 0, 0

	case events.GameEnd:
		c.paOpen = false
		c.balls, c.strikes = 0, 0
		if err := c.legalEnd(p); err != nil {
			return err
		}
		c.done = true
	}
	return nil
}

// legalEnd: the game may end only after the top of the last regulation
// inning or later with the home team ahead, after a bottom half from then
// on with a leader, or on a walk-off.
func (c *Checker) legalEnd(p events.GameEnd) error {
	away, home := c.score[0], c.score[1]
	afterHalf := c.lastType == events.TypeInningEnd
	// A walk-off: the home team took the lead in this (bottom) half.
	tookLead := c.half == events.Bottom && home > away && c.halfStartScore[1] <= c.halfStartScore[0]
	switch {
	case away == home:
		return fmt.Errorf("game ended tied %d-%d", away, home)
	case c.inning < c.innings:
		return fmt.Errorf("game ended in inning %d of %d", c.inning, c.innings)
	case afterHalf && c.half == events.Top && home < away:
		return fmt.Errorf("game ended after the top half with the visitors ahead")
	case !afterHalf && !tookLead:
		return fmt.Errorf("game ended mid-inning without a walk-off")
	}
	walkOff := !afterHalf
	winner := c.teams[0]
	if home > away {
		winner = c.teams[1]
	}
	if p.Away != away || p.Home != home || p.Innings != c.inning || p.WinnerTeamID != winner || p.WalkOff != walkOff {
		return fmt.Errorf("game_end %+v, events give %d-%d in %d, winner %s, walk-off %v", p, away, home, c.inning, winner, walkOff)
	}
	return nil
}

func pitcherOf(p events.Payload) domain.PlayerID {
	if r, ok := p.(events.PitcherRattled); ok {
		return r.PitcherID
	}
	return p.(events.PitcherSettled).PitcherID
}

// compare checks the event's snapshot against the folded state.
func (c *Checker) compare(s events.StateSnapshot) error {
	bat, fld := c.batting(), 1-c.batting()
	batter := c.lineups[bat][c.nextSlot[bat]]
	if c.paOpen {
		batter = c.atBat
	}
	want := events.StateSnapshot{
		Inning: c.inning, Half: c.half, Outs: c.outs, Balls: c.balls, Strikes: c.strikes,
		Bases: events.Bases(c.bases), Score: events.Score{Away: c.score[0], Home: c.score[1]},
		BatterID: batter, PitcherID: c.pitchers[fld], PitchCount: c.pitchCount[fld],
	}
	// The wind is a pointer: compare what it points to.
	if (s.Wind == nil) != (c.wind == nil) || s.Wind != nil && *s.Wind != *c.wind {
		return fmt.Errorf("state.wind %+v, but the last weather_report says %+v", s.Wind, c.wind)
	}
	s.Wind = nil
	if s != want {
		return fmt.Errorf("state %+v, but the events give %+v", s, want)
	}
	return nil
}

func (c *Checker) onTeam(side int, id domain.PlayerID) bool {
	for _, p := range c.lineups[side] {
		if p == id {
			return true
		}
	}
	return false
}

func (c *Checker) baseAt(b int) domain.PlayerID {
	if b < 1 || b > 3 {
		return ""
	}
	return c.bases[b-1]
}
