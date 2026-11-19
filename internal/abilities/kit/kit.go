// Package kit keeps abilities short and consistent (E9.2): the owner
// pre-filter, the proc roll, modifiers on the owner and the announcement.
// Data abilities (E9.1) and code abilities use the same helpers, so both
// behave the same way.
package kit

import (
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/hooks"
)

// Roles an ability's owner can be in (an ability's owner field).
const (
	RoleBatter  = "batter"
	RolePitcher = "pitcher"
	RoleFielder = "fielder"
	RoleRunner  = "runner"
	RoleAny     = "any"
)

// OwnerIs reports whether owner is in role where the hook runs:
//   - batter: at the plate;
//   - pitcher: pitching;
//   - runner: on base, or the event's runner;
//   - fielder: their team is in the field, and they're the play's fielder
//     if the play has one;
//   - any: any of those.
func OwnerIs(hc *hooks.Context, owner domain.PlayerID, role string) bool {
	a := hc.Actors
	onBase := false
	for _, r := range hc.State.Bases {
		if r.PlayerID == owner {
			onBase = true
		}
	}
	fielding := false
	for _, id := range hc.State.Defense[hc.State.Fielding()] {
		if id == owner {
			fielding = true
		}
	}
	switch role {
	case RoleBatter:
		return a.Batter == owner
	case RolePitcher:
		return a.Pitcher == owner
	case RoleRunner:
		return onBase || a.Runner == owner
	case RoleFielder:
		return fielding && (a.Fielder == "" || a.Fielder == owner)
	case RoleAny:
		return a.Batter == owner || a.Pitcher == owner || a.Runner == owner || a.Fielder == owner || onBase
	}
	return false
}

// Proc rolls a chance on the hook's own stream. It draws only when p is
// strictly between 0 and 1, so an ability that always (or never) fires
// consumes no randomness.
func Proc(hc *hooks.Context, p float64) bool {
	switch {
	case p <= 0:
		return false
	case p >= 1:
		return true
	}
	return hc.RNG.Float64() < p
}

// SideOf is the owner's team in this game: 0 away, 1 home (-1 if they're
// in neither lineup).
func SideOf(hc *hooks.Context, owner domain.PlayerID) int {
	for side, lineup := range hc.State.Lineups {
		for _, id := range lineup {
			if id == owner {
				return side
			}
		}
	}
	return -1
}

// SelfModifier is a modifier on the owner with the replace stacking
// abilities use, so a second proc doesn't pile up.
func SelfModifier(id, source string, owner domain.PlayerID, attr string, op mods.Op, amount float64, d mods.Duration) mods.Modifier {
	return mods.Modifier{
		ID: id, Target: mods.Target{Who: mods.Player(owner), Attr: attr}, Op: op, Amount: amount,
		Duration: d, Source: source, Stacking: mods.Replace,
	}
}

// Announcement is an ability saying it fired (E9.4 makes the payload
// official).
type Announcement struct {
	AbilityID    string
	Name         string
	Version      string
	Owner        domain.PlayerID
	Polarity     string // positive or negative
	Trigger      string // what fired it, e.g. "PlateAppearanceStart"
	NarrationKey string // ability.<id>.trigger
	Importance   int    // 0-3; 0 means 1
	// Effects are the modifiers it added, for the payload.
	Effects []events.AbilityEffect
}

// Announce emits an ability_triggered custom event, with the tags ability
// and ability:<id> (and negative_ability for a negative one).
func Announce(hc *hooks.Context, a Announcement) {
	side := "away"
	if SideOf(hc, a.Owner) == 1 {
		side = "home"
	}
	tags := []string{"ability", "ability:" + a.AbilityID}
	if a.Polarity == "negative" {
		tags = append(tags, "negative_ability")
	}
	effects := a.Effects
	if effects == nil {
		effects = []events.AbilityEffect{}
	}
	polarity := a.Polarity
	if polarity == "" {
		polarity = "positive"
	}
	imp := a.Importance
	if imp == 0 {
		imp = 1
	}
	hc.Emit(hooks.CustomEvent{
		Subtype: "ability_triggered", NarrationKey: a.NarrationKey, Importance: imp, Tags: tags,
		Payload: events.AbilityTriggered{
			AbilityID: a.AbilityID, AbilityName: a.Name, AbilityVersion: a.Version, PlayerID: a.Owner,
			Side: side, Polarity: polarity, Trigger: a.Trigger, Effects: effects,
		}.Fields(),
	})
}
