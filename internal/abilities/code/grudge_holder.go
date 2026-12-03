package code

import (
	"baseball-sim/internal/abilities"
	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// Grudge Holder (E9.3): a pitcher who never forgets. A batter who homers
// off the owner has lower Contact and Power for the rest of the game, and
// the owner lets everyone know at that batter's next plate appearance.
//
// It's code because it targets an opponent picked from the event and
// keeps per-batter bookkeeping for its once-per-batter announcement.
const grudgeHolderID = "grudge_holder"

// Grudge Holder's numbers: the curse on a batter.
const (
	grudgeContact = -15
	grudgePower   = -10
)

func init() {
	abilities.Register(grudgeHolderID, newGrudgeHolder, abilities.Meta{
		Name:         "Grudge Holder",
		Description:  "Batters who homer off this pitcher struggle for the rest of the game.",
		Faction:      "unaffiliated",
		Origin:       "Everyone in the Sprawl has a grudge from the Takeover Wars. This one never lets go.",
		Version:      "1",
		Owner:        abilities.OwnerPitcher,
		NarrationKey: "ability.grudge_holder.trigger",
	})
}

func newGrudgeHolder(owner domain.PlayerID, _ int, _ map[string]any, _ kit.Scaled) (abilities.CodeHook, error) {
	return &grudgeHolder{owner: owner, cursed: map[domain.PlayerID]bool{}}, nil
}

// grudgeHolder keeps, per game, the batters it has cursed and whether
// each has been announced. A recovery rebuilds it and replays the game
// from the start, so this comes back the same.
type grudgeHolder struct {
	owner  domain.PlayerID
	cursed map[domain.PlayerID]bool // batter -> announced yet
}

func (*grudgeHolder) Phases() []hooks.Phase {
	return []hooks.Phase{hooks.PhasePlateAppearanceStart, hooks.PhaseOnEvent}
}

// EventTypes: home runs, to find who to curse.
func (*grudgeHolder) EventTypes() []string { return []string{string(events.TypeHomeRun)} }

func (h *grudgeHolder) Handle(hc *hooks.Context) error {
	if !kit.OwnerIs(hc, h.owner, kit.RolePitcher) {
		return nil // a home run off someone else curses nobody
	}
	switch hc.Phase {
	case hooks.PhaseOnEvent:
		if hr, ok := hc.Event.Payload.(events.HomeRun); ok {
			h.curse(hc, hr.BatterID)
		}
	case hooks.PhasePlateAppearanceStart:
		if announced, ok := h.cursed[hc.Actors.Batter]; ok && !announced {
			h.cursed[hc.Actors.Batter] = true
			h.announce(hc)
		}
	}
	return nil
}

// curse lowers the batter's Contact and Power for the rest of the game.
// Max stacking: a second home run by the same batter doesn't deepen it.
func (h *grudgeHolder) curse(hc *hooks.Context, batter domain.PlayerID) {
	id := grudgeHolderID + ":" + string(h.owner)
	src := "ability:" + grudgeHolderID
	for _, m := range []struct {
		attr   string
		amount float64
	}{{"Contact", grudgeContact}, {"Power", grudgePower}} {
		hc.AddModifier(mods.Modifier{
			ID: id + ":" + m.attr, Target: mods.Target{Who: mods.Player(batter), Attr: m.attr},
			Op: mods.OpAdd, Amount: m.amount, Duration: mods.ThisGame, Stacking: mods.Max, Source: src,
		})
	}
	if _, ok := h.cursed[batter]; !ok {
		h.cursed[batter] = false
	}
}

func (h *grudgeHolder) announce(hc *hooks.Context) {
	kit.Announce(hc, kit.Announcement{
		AbilityID: grudgeHolderID, Name: "Grudge Holder", Version: "1", Owner: h.owner, Polarity: "positive",
		Trigger: "PlateAppearanceStart", NarrationKey: "ability.grudge_holder.trigger", Importance: 1,
		Effects: []events.AbilityEffect{
			{Attr: "Contact", Op: "add", Amount: grudgeContact, Duration: "ThisGame", Target: "opponent"},
			{Attr: "Power", Op: "add", Amount: grudgePower, Duration: "ThisGame", Target: "opponent"},
		},
	})
}
