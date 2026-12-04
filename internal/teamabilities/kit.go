package teamabilities

import (
	"math"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// TeamModifier is a modifier on a whole side for the rest of the game,
// with the replace stacking abilities use, and an optional condition
// (evaluated each time it would apply, e.g. "state.ScoreDiff < 0").
func TeamModifier(id, source string, side int, attr string, amount float64, cond string) mods.Modifier {
	return mods.Modifier{
		ID: id, Target: mods.Target{Who: mods.Side(side), Attr: attr}, Op: mods.OpAdd, Amount: amount,
		Duration: mods.ThisGame, Source: source, Stacking: mods.Replace, Condition: cond,
	}
}

// Announcement is a team ability saying it's active.
type Announcement struct {
	AbilityID string
	Meta      Meta
	Team      domain.TeamID
	Side      int
	PlayerID  domain.PlayerID // when it's about one player
	Trigger   string          // AnnouncePregame or AnnounceFirstTrigger
	Effects   []events.AbilityEffect
}

// Announce emits a team_ability_active custom event with the tags
// team_ability and team_ability:<id>.
func Announce(hc *hooks.Context, a Announcement) {
	side := "away"
	if a.Side == 1 {
		side = "home"
	}
	effects := a.Effects
	if effects == nil {
		effects = []events.AbilityEffect{}
	}
	hc.Emit(hooks.CustomEvent{
		Subtype: "team_ability_active", NarrationKey: a.Meta.NarrationKey, Importance: a.Meta.Importance,
		Tags: []string{"team_ability", "team_ability:" + a.AbilityID},
		Payload: events.TeamAbilityActive{
			AbilityID: a.AbilityID, AbilityName: a.Meta.Name, AbilityVersion: a.Meta.Version, Family: a.Meta.Family,
			TeamID: a.Team, Side: side, PlayerID: a.PlayerID, Trigger: a.Trigger, Effects: effects,
		}.Fields(),
	})
}

// EffectOf describes a team modifier for an announcement's payload.
func EffectOf(m mods.Modifier) events.AbilityEffect {
	amount := m.Amount
	if math.IsNaN(amount) {
		amount = 0
	}
	return events.AbilityEffect{Attr: m.Target.Attr, Op: m.Op.String(), Amount: amount, Duration: m.Duration.String(), Target: "team"}
}

// Base is the common shape of a team ability: at the top of the 1st's
// InningStart it adds its modifiers once (they last the game) and, when it
// announces pregame, announces. A first_trigger ability also runs at
// PhaseBeforePitch and calls FirstTrigger with whether it applies now; the
// first time it does in a game, it announces (possibly one roll late: a
// steal attempt rolled before the pitch).
type Base struct {
	ID string
	// Meta is the ability's Meta; the registered (normalized) one wins
	// when there is one, so defaults like NarrationKey and Importance apply.
	Meta      Meta
	Team      domain.TeamID
	Side      int
	Modifiers []mods.Modifier // added once at the start
	// Player is the player the announcement is about, if one (E21.5's
	// Chip on the Shoulder sets its pitcher before FirstTrigger).
	Player    domain.PlayerID
	started   bool
	announced bool
}

// Start adds the modifiers and announces a pregame ability, once, at the
// top of the 1st. It reports whether it ran now.
func (b *Base) Start(hc *hooks.Context) bool {
	if b.started || hc.Phase != hooks.PhaseInningStart || hc.State.Inning != 1 || hc.State.Half != events.Top {
		return false
	}
	b.started = true
	for _, m := range b.Modifiers {
		hc.AddModifier(m)
	}
	if b.meta().Announce == AnnouncePregame {
		b.announce(hc, AnnouncePregame)
	}
	return true
}

// FirstTrigger announces a first_trigger ability the first time holds is
// true in the game.
func (b *Base) FirstTrigger(hc *hooks.Context, holds bool) {
	if b.announced || !holds {
		return
	}
	b.announce(hc, AnnounceFirstTrigger)
}

func (b *Base) announce(hc *hooks.Context, trigger string) {
	b.announced = true
	effects := make([]events.AbilityEffect, 0, len(b.Modifiers))
	for _, m := range b.Modifiers {
		effects = append(effects, EffectOf(m))
	}
	Announce(hc, Announcement{AbilityID: b.ID, Meta: b.meta(), Team: b.Team, Side: b.Side, PlayerID: b.Player, Trigger: trigger, Effects: effects})
}

// meta is the registered Meta, else the one given.
func (b *Base) meta() Meta {
	if m, ok := Lookup(b.ID); ok {
		return m
	}
	return b.Meta
}
