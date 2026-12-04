package engine

import (
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
)

// PlayerForm is one player's daily form in a game (E24.3). Hidden: it is
// never in events, snapshots or the API; Game.Form and simcli game --form
// show it to developers.
type PlayerForm struct {
	PlayerID    domain.PlayerID
	Side        int     // 0 away, 1 home
	Slot        int     // batting order, 1-9
	Consistency int     // from the setup
	SD          float64 // maxSD × (1 − Consistency/100)
	Offset      int     // added to every attribute in formAttrs
}

// formOffset turns a standard normal draw into an offset: z × sd, clamped
// to ±clampSDs × sd, rounded.
func formOffset(z, maxSD, clampSDs float64, consistency int) (sd float64, off int) {
	sd = maxSD * (1 - float64(consistency)/100)
	f := min(max(z*sd, -clampSDs*sd), clampSDs*sd)
	return sd, int(math.Round(f))
}

// formAttrs are the attributes the offset applies to: the engine-read
// attributes on the 1-100 scale. An explicit allow-list: not the platoon
// splits (−15..15, a ±5 offset would swamp them), not Consistency (it sets
// the spread), not Leadership, Stamina or Durability (never read by the
// engine; abilities scale with their game-start values).
var formAttrs = func() [domain.NumAttrs]bool {
	var a [domain.NumAttrs]bool
	for _, id := range []domain.AttrID{
		domain.Contact, domain.Power, domain.Eye, domain.AvoidK, domain.Gap, domain.Bunting, domain.Clutch,
		domain.Speed, domain.BaseRunning, domain.Stealing,
		domain.Range, domain.Reaction, domain.Hands, domain.ArmStrength, domain.ArmAccuracy, domain.Framing, domain.Blocking,
		domain.Velocity, domain.Movement, domain.Control, domain.Composure, domain.Holding,
	} {
		a[id] = true
	}
	return a
}()

// drawForm draws every lineup player's offset from the form stream: one
// normal each, away slots 1-9 then home 1-9, always 18 draws (even at
// sd 0), so one player's Consistency changes only their own offset.
// Consistency is read here, from the setup, once: the only direct
// attribute read in the engine.
func (g *Game) drawForm() {
	c := g.setup.Constants.Form
	s := g.rng.Stream(rng.Form)
	g.form = g.form[:0]
	for side, ts := range g.teams {
		for i, slot := range ts.Lineup() {
			z := s.NormFloat64()
			cons := ts.Players[slot.PlayerID].Attrs.Get(domain.Consistency)
			sd, off := formOffset(z, c.MaxSD, c.ClampSDs, cons)
			g.roster.players[slot.PlayerID].form = off
			g.form = append(g.form, PlayerForm{PlayerID: slot.PlayerID, Side: side, Slot: i + 1, Consistency: cons, SD: sd, Offset: off})
		}
	}
}

// Form is every lineup player's daily form (E24.3), away lineup order then
// home. A copy. Hidden: for developers and admin tools only.
func (g *Game) Form() []PlayerForm { return append([]PlayerForm(nil), g.form...) }

// base is a player's attribute before modifiers: the setup's value plus
// the daily form for the attributes it applies to, clamped to the range.
func (e *rosterEntry) base(attr domain.AttrID) int {
	b := e.p.Attrs.Get(attr)
	if e.form != 0 && formAttrs[attr] {
		b = attr.Def().Clamp(b + e.form)
	}
	return b
}
