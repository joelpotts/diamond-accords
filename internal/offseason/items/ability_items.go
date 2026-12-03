package items

import (
	"errors"
	"math/rand/v2"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
)

// abilityItem is the shape of every ability item (E19.3, M5 plan §8.2):
// one player of the team, the first in the item's order who can receive
// anything, learns one ability, picked uniformly from what they can
// receive. Draws from the item's stream, in this order only: the order's
// shuffle (if it has one), then one IntN for the ability.
type abilityItem struct {
	offseason.Base
	// order lists the team's players in preference order; r is nil when
	// only eligibility is asked (an order that shuffles then returns the
	// members unshuffled: eligibility never depends on the order).
	order func(c *offseason.Context, team domain.TeamID, r *rand.Rand) []domain.PlayerID
	// choices are the abilities the player can receive from this item,
	// sorted (they're Receivable already).
	choices func(c *offseason.Context, p domain.PlayerID) []string
	// ref turns the chosen ability into the ref to give and the change's
	// extra fields (Heirloom copies params and names the holder). nil:
	// the ability with no params.
	ref func(c *offseason.Context, abilityID string) (domain.AbilityRef, map[string]any)
}

func (it abilityItem) Eligible(c *offseason.Context, team domain.TeamID) bool {
	for _, p := range it.order(c, team, nil) {
		if len(it.choices(c, p)) > 0 {
			return true
		}
	}
	return false
}

func (it abilityItem) ChooseTargets(c *offseason.Context, team domain.TeamID, r *rand.Rand) (offseason.Targets, error) {
	for _, p := range it.order(c, team, r) {
		if ids := it.choices(c, p); len(ids) > 0 {
			return offseason.Targets{Players: []domain.PlayerID{p}, Ability: ids[r.IntN(len(ids))]}, nil
		}
	}
	return offseason.Targets{}, offseason.ErrNoTarget
}

// Apply gives the chosen ability, or ErrNoTarget (and changes nothing)
// when the player can no longer receive it: an earlier change in the
// Reveal got there first, and the Reveal falls back.
func (it abilityItem) Apply(c *offseason.Context, _ domain.TeamID, t offseason.Targets) ([]offseason.Change, error) {
	if len(t.Players) != 1 || t.Ability == "" {
		return nil, offseason.ErrNoTarget
	}
	p := t.Players[0]
	if !slices.Contains(it.choices(c, p), t.Ability) {
		return nil, offseason.ErrNoTarget
	}
	ref, extra := domain.AbilityRef{ID: t.Ability}, map[string]any(nil)
	if it.ref != nil {
		ref, extra = it.ref(c, t.Ability)
	}
	ch, err := c.GiveAbilityRef(p, ref, it.M.ID)
	if errors.Is(err, offseason.ErrAbilityHeld) || errors.Is(err, offseason.ErrNotABoon) {
		return nil, offseason.ErrNoTarget
	}
	if err != nil {
		return nil, err
	}
	ch.After.Extra = extra
	return []offseason.Change{ch}, nil
}

// shuffledAll is all nine, shuffled from r (batting order when r is nil).
func shuffledAll(c *offseason.Context, team domain.TeamID, r *rand.Rand) []domain.PlayerID {
	all := c.Members(team, offseason.AmongAll)
	if r == nil {
		return all
	}
	return offseason.Shuffled(r, all)
}

// byStat is all nine by a player metric, seeded ties.
func byStat(stat, order string) func(*offseason.Context, domain.TeamID, *rand.Rand) []domain.PlayerID {
	return func(c *offseason.Context, team domain.TeamID, _ *rand.Rand) []domain.PlayerID {
		return c.ByStat(team, offseason.AmongAll, stat, order)
	}
}
