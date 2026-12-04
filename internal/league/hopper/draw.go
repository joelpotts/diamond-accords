// Package hopper is the Great Hopper (E22.1): the Hopper Draw, the one
// function that supplies every new player the league needs, and the reset
// step that sends a three-crown team's nine into the pool at the end of
// Sunday's Reveal. It is pure: the Revealer loads the pool and saves what
// the step changed (internal/offseason/weekend, internal/store).
package hopper

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/offseason"
)

// Crowns is how many crowns send a team into the Hopper (M5 plan §11.1):
// three titles in total, not in a row.
const Crowns = 3

// DefaultReturnChance is hopper.returnChance when a season's config has
// none (seasons created before E22.1).
const DefaultReturnChance = 0.05

// Slot is one place in a team's lineup that needs a player.
type Slot struct {
	TeamID   domain.TeamID
	Order    int             // 1-9, batting order
	Position domain.Position // where the arrival will play
}

// PoolEntry is a player waiting in the pool, as they left: attributes,
// abilities (with their meta) and pitches.
type PoolEntry struct {
	Player        domain.Player
	Generated     domain.Attributes // attributes version 1, the growth cap's base (E19.1)
	AbilityMeta   []offseason.AbilityMeta
	LeftTeamID    domain.TeamID
	Position      domain.Position // their lineup position when they left: P makes a former pitcher
	EnteredSeason int             // the season number whose Reveal sent them
}

// Arrival is who fills a slot.
type Arrival struct {
	Slot     Slot
	Player   domain.Player // a pool player as they left (positions set to the slot's), or a new one
	FromPool *PoolEntry    // nil for a newly generated player
}

// Generate makes a new player for a slot from a seed (E16.2's league
// player generator, wrapped). The ID is set by the caller.
type Generate func(seed uint64, slot Slot) (domain.Player, error)

// SlotStream is the stream a slot draws from: hopper:<team>:<order>, so a
// slot's draw never depends on another's.
func SlotStream(slot Slot) string {
	return "hopper:" + string(slot.TeamID) + ":" + strconv.Itoa(slot.Order)
}

// GenSeed is the generator seed of a slot's new player.
func GenSeed(seasonSeed uint64, slot Slot) uint64 {
	return rng.Hash64(seasonSeed, "hopper", string(slot.TeamID), strconv.Itoa(slot.Order))
}

// IDFor is a new arrival's ID: "p_" and 12 hex digits of
// rng.Hash64(seasonSeed, "hopper-player-id", team, order), like E16.2's
// league IDs, so it names no team (a player can leave through the Hopper)
// and never collides with a random league's p_<n>.
func IDFor(seasonSeed uint64, slot Slot) domain.PlayerID {
	return domain.PlayerID(fmt.Sprintf("p_%012x", rng.Hash64(seasonSeed, "hopper-player-id", string(slot.TeamID), strconv.Itoa(slot.Order))>>16))
}

// Draw fills slots in order. For each slot, from its own stream: one
// Float64 (always drawn); below returnChance, and with an eligible pool
// player (entered before season, not drawn earlier in this call, a former
// pitcher for the pitcher slot and a former position player for a field
// slot; sorted by player ID), one IntN picks the returning player, who
// plays the slot's position with their old proficiency. Otherwise gen makes
// a new player from GenSeed (its ID set by IDFor). Same inputs, same
// arrivals.
func Draw(seasonSeed uint64, season int, returnChance float64, slots []Slot, pool []PoolEntry, gen Generate) ([]Arrival, error) {
	sorted := slices.Clone(pool)
	slices.SortFunc(sorted, func(a, b PoolEntry) int { return cmp.Compare(a.Player.ID, b.Player.ID) })
	drawn := map[domain.PlayerID]bool{}
	out := make([]Arrival, 0, len(slots))
	for _, slot := range slots {
		r := rng.New(seasonSeed).Stream(SlotStream(slot))
		var eligible []int
		for i, e := range sorted {
			pitcher := e.Position == domain.PosP
			if e.EnteredSeason < season && !drawn[e.Player.ID] && pitcher == (slot.Position == domain.PosP) {
				eligible = append(eligible, i)
			}
		}
		u := r.Float64()
		if u < returnChance && len(eligible) > 0 {
			e := sorted[eligible[r.IntN(len(eligible))]]
			drawn[e.Player.ID] = true
			p := e.Player.Clone()
			if slot.Position != domain.PosP {
				p.Positions = []domain.PositionRating{{Position: slot.Position, Proficiency: proficiency(e)}}
			}
			entry := e
			out = append(out, Arrival{Slot: slot, Player: p, FromPool: &entry})
			continue
		}
		p, err := gen(GenSeed(seasonSeed, slot), slot)
		if err != nil {
			return nil, fmt.Errorf("hopper: generate %s slot %d: %w", slot.TeamID, slot.Order, err)
		}
		p.ID = IDFor(seasonSeed, slot)
		out = append(out, Arrival{Slot: slot, Player: p})
	}
	return out, nil
}

// proficiency is a returning fielder's proficiency at the position they
// left playing (their only one, as generated), else their best.
func proficiency(e PoolEntry) int {
	best := 0
	for _, r := range e.Player.Positions {
		if r.Position == e.Position {
			return r.Proficiency
		}
		best = max(best, r.Proficiency)
	}
	return best
}
