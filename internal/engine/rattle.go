package engine

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
)

// rattle is one pitcher's rattle level (E24.2). Hidden: never in events,
// state snapshots or hook contexts. No randomness: it follows the events.
type rattle struct {
	level    float64 // R, 0..max
	rattled  bool    // pitcher_rattled emitted, pitcher_settled not yet
	outsSeen int     // PitcherState.OutsRecorded when last updated
}

// observe updates r after an event, for the pitcher of the fielding team.
// outsNow is that pitcher's OutsRecorded: outs come from the counter, so
// every way of getting one (a double play is two) counts once.
func (r *rattle) observe(c RattleConstants, p events.Payload, outsNow int) {
	switch p.(type) {
	case events.Hit:
		r.level += c.Hit
	case events.HomeRun:
		r.level += c.HomeRun // its runs come through run_scored
	case events.Walk, events.HitByPitch:
		r.level += c.Walk
	case events.Error:
		r.level += c.Error
	case events.RunScored:
		r.level += c.Run
	}
	if outs := outsNow - r.outsSeen; outs > 0 {
		r.level -= float64(outs) * c.OutRelief
	}
	r.outsSeen = outsNow
	r.level = min(max(r.level, 0), c.Max)
}

// halfEnd carries part of the level into the pitcher's next half-inning.
func (r *rattle) halfEnd(c RattleConstants) { r.level *= c.InningCarry }

// load is L for the current bases: runners in scoring position add risp
// only while they're on.
func (r *rattle) load(c RattleConstants, risp bool) float64 {
	l := r.level
	if risp {
		l += c.RISP
	}
	return min(l, c.Max)
}

// shield is how much of the load a pitcher feels: Composure 50 -> 1,
// 100 -> 0, 0 -> 2.
func shield(composure float64) float64 { return min(max((100-composure)/50, 0), 2) }

// rattleShift is the Control and Movement shift for a load and an
// effective Composure: calmBonus − k × load × shield. More Composure never
// lowers it, more load never raises it.
func rattleShift(c RattleConstants, load, composure float64) float64 {
	return c.CalmBonus - c.K*load*shield(composure)
}

// observeRattle feeds an event to the fielding pitcher's rattle level.
func (g *Game) observeRattle(p events.Payload) {
	f := g.s.Fielding()
	g.rattle[f].observe(g.setup.Constants.Pitch.Rattle, p, g.s.Pitcher[f].OutsRecorded)
}

// pitcherLoad is the fielding pitcher's load right now.
func (g *Game) pitcherLoad() float64 {
	risp := !g.s.Bases[1].Empty() || !g.s.Bases[2].Empty()
	return g.rattle[g.s.Fielding()].load(g.setup.Constants.Pitch.Rattle, risp)
}

// pitcherShift is the Rattled shift on the fielding pitcher's Control and
// Movement for this pitch (E24.2). Read per pitch, so Composure modifiers
// count.
func (g *Game) pitcherShift(pitcher domain.PlayerID) float64 {
	return rattleShift(g.setup.Constants.Pitch.Rattle, g.pitcherLoad(), g.roster.Eff(pitcher, domain.Composure))
}

// checkRattled emits pitcher_rattled or pitcher_settled when the fielding
// pitcher's felt load F = L × shield crosses a threshold (E24.2). The gap
// between the thresholds keeps the broadcast from flipping back and forth.
func (g *Game) checkRattled() {
	c := g.setup.Constants.Pitch.Rattle
	f, id := g.s.Fielding(), g.s.PitcherID()
	// Peek: the check changes no roll, so a Composure modifier isn't
	// "active" here (it is on the pitches, through pitcherShift).
	felt := g.pitcherLoad() * shield(g.roster.Peek(id, domain.Composure))
	switch g.rattle[f].cross(c, felt) {
	case events.TypePitcherRattled:
		g.emit(events.PitcherRattled{PitcherID: id})
	case events.TypePitcherSettled:
		g.emit(events.PitcherSettled{PitcherID: id})
	}
}

// cross updates the rattled mark for a felt load and returns the event to
// emit, if a threshold was crossed ("" if not).
func (r *rattle) cross(c RattleConstants, felt float64) events.Type {
	switch {
	case !r.rattled && felt >= c.RattledAt:
		r.rattled = true
		return events.TypePitcherRattled
	case r.rattled && felt <= c.SettledAt:
		r.rattled = false
		return events.TypePitcherSettled
	}
	return ""
}
