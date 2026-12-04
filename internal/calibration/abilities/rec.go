package abilities

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// Line is a batting line: what a batter did, or what batters did against a
// pitcher. Counting follows calibration.Accumulator, so a plate appearance
// that ends with the batter reaching on an error is an at-bat without a hit.
type Line struct {
	PA, AB, H, TB, BB, HBP, SF, SO, HR int
}

func (l *Line) add(o Line) {
	l.PA += o.PA
	l.AB += o.AB
	l.H += o.H
	l.TB += o.TB
	l.BB += o.BB
	l.HBP += o.HBP
	l.SF += o.SF
	l.SO += o.SO
	l.HR += o.HR
}

// Rec is one game's numbers for one ability holder (or, in log mode, one
// holder's share of a game).
type Rec struct {
	Bat Line // the holder batting
	Opp Line // batters against the holder pitching

	Outs, RA int // outs the holder recorded as the pitcher; runs charged to them

	BIP, BIPOuts int // balls hit toward the holder (not home runs) and the ones they turned into outs
	Errors       int // errors charged to the holder
	Assists      int // outfield assists
	SBAtt, SB    int // steal attempts by the holder, and the ones that worked

	Procs int // ability_triggered events

	// Active and Inactive split Bat and Opp by plate appearance: active if
	// an event in it carried the ability's ability_active tag, or the
	// ability announced itself in it.
	BatActive, BatInactive Line
	OppActive, OppInactive Line

	// Grudge Holder only: the batters the holder cursed, in the plate
	// appearances before the curse and after it (the curse plate appearance
	// itself is in neither).
	CurseBefore, CurseAfter Line

	// The holder's team.
	RunsFor, RunsAgainst int
	Win                  int // 1 if the holder's team won

	// WPA is the win probability the holder's team gained across the plate
	// appearances where the ability was active.
	WPA float64
	// ActivePAs counts those plate appearances (both teams').
	ActivePAs int
	// Complete is true if the game ended (a GameEnd was seen).
	Complete bool
}

// Holder is who carries the ability in a game, and which side they're on.
type Holder struct {
	ID   domain.PlayerID
	Home bool
}

// ActiveTag is the tag an event carries when the ability's modifiers
// changed a roll in it (docs/abilities.md).
func ActiveTag(abilityID string) string { return "ability_active:" + abilityID }

// extractor walks one game's events.
type extractor struct {
	h   Holder
	id  string
	tag string
	we  *WinExpectancy
	r   Rec

	// The current plate appearance.
	inPA          bool
	batter, pitch domain.PlayerID
	pa            Line
	paActive      bool
	startWE       float64
	startState    events.StateSnapshot
	paOuts        int
	inPlay        bool                     // a ball in play whose outcome hasn't come yet
	chance        bool                     // ... and it was hit toward the holder
	before, after map[domain.PlayerID]Line // Grudge Holder
	cursed        map[domain.PlayerID]bool
	curseNext     domain.PlayerID // the batter whose curse started in this plate appearance
	// An announcement not yet placed: one made when a plate appearance
	// starts is stored just before that plate appearance's own event, so
	// it belongs to the next one if that event comes next, else to the
	// current one (an announcement after a steal or a home run).
	announced, carry bool
	grudge           bool
}

// Extract reads one game's events for a holder of ability abilityID. we
// may be nil, which leaves WPA at 0. Events must be in order and carry the
// state after them (a stored game's do).
func Extract(evs []events.Event, h Holder, abilityID string, we *WinExpectancy) Rec {
	x := &extractor{h: h, id: abilityID, tag: ActiveTag(abilityID), we: we, grudge: abilityID == "grudge_holder"}
	if x.grudge {
		x.before, x.after, x.cursed = map[domain.PlayerID]Line{}, map[domain.PlayerID]Line{}, map[domain.PlayerID]bool{}
	}
	for i := range evs {
		x.observe(&evs[i])
	}
	if x.announced {
		x.paActive = true
	}
	x.closePA(0, nil) // a game cut short: its last plate appearance has no end
	if x.grudge {
		for b := range x.cursed {
			x.r.CurseBefore.add(x.before[b])
			x.r.CurseAfter.add(x.after[b])
		}
	}
	return x.r
}

func (x *extractor) observe(ev *events.Event) {
	if x.announced {
		x.announced = false
		if _, starts := ev.Payload.(events.PlateAppearanceStart); starts {
			x.carry = true
		} else {
			x.paActive = true
		}
	}
	for _, t := range ev.Tags {
		if t == x.tag {
			x.paActive = true
			break
		}
	}
	switch p := ev.Payload.(type) {
	case events.PlateAppearanceStart:
		x.closePA(x.lookup(ev.State), &ev.State)
		x.inPA, x.batter, x.pitch = true, p.BatterID, p.PitcherID
		x.pa, x.paActive, x.inPlay, x.chance, x.paOuts = Line{}, x.carry, false, false, 0
		x.carry = false
		x.startWE, x.startState = x.lookup(ev.State), ev.State
	case events.GameEnd:
		final := 0.0
		if p.Home > p.Away {
			final = 1
		}
		// The final state counts every out of the last plate appearance,
		// including a runner thrown out on a hit (E24.2 found one).
		x.closePA(final, &ev.State)
		x.r.Complete = true
		forAway, forHome := p.Away, p.Home
		if x.h.Home {
			x.r.RunsFor, x.r.RunsAgainst = forHome, forAway
		} else {
			x.r.RunsFor, x.r.RunsAgainst = forAway, forHome
		}
		if x.r.RunsFor > x.r.RunsAgainst {
			x.r.Win = 1
		}
	case events.Custom:
		if p.Subtype == "ability_triggered" {
			if a, err := events.ParseAbilityTriggered(p); err == nil && a.AbilityID == x.id && a.PlayerID == x.h.ID {
				x.r.Procs++
				x.announced = true
			}
		}
	case events.BallInPlay:
		x.inPlay = true
		x.chance = p.FielderID == x.h.ID
	case events.Strikeout:
		x.outcome(Line{PA: 1, AB: 1, SO: 1}, 1, false)
	case events.Walk:
		x.outcome(Line{PA: 1, BB: 1}, 0, false)
	case events.HitByPitch:
		x.outcome(Line{PA: 1, HBP: 1}, 0, false)
	case events.Hit:
		tb := map[events.HitKind]int{events.Single: 1, events.Double: 2, events.Triple: 3}[p.Kind]
		x.outcome(Line{PA: 1, AB: 1, H: 1, TB: tb}, 0, false)
	case events.HomeRun:
		x.outcome(Line{PA: 1, AB: 1, H: 1, TB: 4, HR: 1}, 0, true)
		if x.grudge && x.pitch == x.h.ID && !x.cursed[x.batter] {
			x.cursed[x.batter] = true
			x.curseNext = x.batter
		}
	case events.Out:
		if x.chance {
			x.r.BIPOuts++
		}
		x.outcome(Line{PA: 1, AB: 1}, p.OutsOnPlay, false)
	case events.Sacrifice:
		if x.chance {
			x.r.BIPOuts++
		}
		x.outcome(Line{PA: 1, SF: boolInt(p.Kind == events.SacrificeFly)}, 1, false)
	case events.Error:
		if p.FielderID == x.h.ID {
			x.r.Errors++
		}
		if x.inPlay {
			x.outcome(Line{PA: 1, AB: 1}, 0, false)
		}
	case events.Throw:
		if p.Assist && p.Out && p.FielderID == x.h.ID {
			x.r.Assists++
		}
	case events.StolenBase:
		if p.RunnerID == x.h.ID {
			x.r.SBAtt++
			x.r.SB++
		}
	case events.CaughtStealing:
		if p.RunnerID == x.h.ID {
			x.r.SBAtt++
		}
		x.pitcherOuts(1)
	case events.PickoffAttempt:
		if p.Result == events.PickoffOut {
			x.pitcherOuts(1)
		}
	case events.RunScored:
		if p.ResponsiblePitcherID == x.h.ID {
			x.r.RA++
		}
	}
}

// outcome ends a plate appearance (or, for an error, a ball in play).
func (x *extractor) outcome(l Line, outs int, homeRun bool) {
	x.pa.add(l)
	x.pitcherOuts(outs)
	if x.chance && !homeRun {
		x.r.BIP++
	}
	x.inPlay, x.chance = false, false
}

// pitcherOuts counts outs by the events of the plate appearance. They
// stand in for the state's outs only in the last plate appearance of a game
// cut short; the others use the next plate appearance's starting state, or
// game_end's (see closePA).
func (x *extractor) pitcherOuts(n int) { x.paOuts += n }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// lookup is the home win probability at a settled state.
func (x *extractor) lookup(s events.StateSnapshot) float64 {
	if x.we == nil {
		return 0
	}
	return x.we.Lookup(s)
}

// closePA finishes the current plate appearance: its line goes to the
// holder's batting or pitching, active or not, and its win probability
// change to WPA if the ability was active in it. endWE is the home win
// probability after it, and end the state the next plate appearance starts
// in (game_end's at the end of the game, nil for a game cut short).
func (x *extractor) closePA(endWE float64, end *events.StateSnapshot) {
	if !x.inPA {
		return
	}
	x.inPA = false
	if x.pitch == x.h.ID {
		switch {
		case end == nil:
			x.r.Outs += x.paOuts
		case end.Inning == x.startState.Inning && end.Half == x.startState.Half:
			x.r.Outs += end.Outs - x.startState.Outs
		default:
			x.r.Outs += 3 - x.startState.Outs
		}
	}
	if x.batter == x.h.ID {
		x.r.Bat.add(x.pa)
		if x.paActive {
			x.r.BatActive.add(x.pa)
		} else {
			x.r.BatInactive.add(x.pa)
		}
	}
	if x.pitch == x.h.ID {
		x.r.Opp.add(x.pa)
		if x.paActive {
			x.r.OppActive.add(x.pa)
		} else {
			x.r.OppInactive.add(x.pa)
		}
	}
	if x.grudge {
		if x.cursed[x.batter] && x.curseNext != x.batter {
			l := x.after[x.batter]
			l.add(x.pa)
			x.after[x.batter] = l
		} else if x.curseNext != x.batter {
			l := x.before[x.batter]
			l.add(x.pa)
			x.before[x.batter] = l
		}
		x.curseNext = ""
	}
	if x.paActive && x.we != nil {
		d := endWE - x.startWE
		if !x.h.Home {
			d = -d
		}
		x.r.WPA += d
		x.r.ActivePAs++
	}
}
