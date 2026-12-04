package offseason

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"baseball-sim/internal/domain"
)

// League is the current league, in memory, for one offseason. Items change
// it only through the Context helpers, which mark what's dirty.
type League struct {
	Teams   []*Team                     // sorted by ID: iterate this
	Players map[domain.PlayerID]*Player // lookup only: never iterate
	// Gear is the league's gear (E20.2); nil when it isn't loaded, and
	// then gear items are never eligible.
	Gear *GearState `json:",omitempty"`
}

// Team is one team of the league.
type Team struct {
	domain.Team      // the current Roster and Lineup
	FinalRank   int  // in the season just audited: 1 = champion (E18.2); 0 = unknown
	Dirty       bool // lineup or roster changed
	// RosterChanged: its players changed (the Hopper, E22.1), so the save
	// rewrites its roster entries too, not only its lineup.
	RosterChanged bool
}

// Player is one player of the league.
type Player struct {
	domain.Player
	TeamID      domain.TeamID
	Generated   domain.Attributes // attributes version 1: the base of the growth cap
	AbilityMeta []AbilityMeta     // one per Player.Abilities entry, same order
	Dirty       bool
}

// AbilityMeta is how and when a player gained an ability.
type AbilityMeta struct {
	AcquiredSeason int    `json:"acquiredSeason"` // season number whose offseason gave it; 0 = generated
	Source         string `json:"source"`         // "generated" or the item ID
}

// SourceGenerated is AbilityMeta.Source for abilities the generator gave.
const SourceGenerated = "generated"

// Team returns a team, or nil.
func (l *League) Team(id domain.TeamID) *Team {
	i, ok := slices.BinarySearchFunc(l.Teams, id, func(t *Team, id domain.TeamID) int { return cmp.Compare(t.ID, id) })
	if !ok {
		return nil
	}
	return l.Teams[i]
}

// Player returns a player, or nil.
func (l *League) Player(id domain.PlayerID) *Player { return l.Players[id] }

// Clone is a deep copy (tests, the Audit's dry runs).
func (l *League) Clone() *League {
	c := &League{Teams: make([]*Team, len(l.Teams)), Players: make(map[domain.PlayerID]*Player, len(l.Players))}
	for i, t := range l.Teams {
		ct := *t
		ct.Team = t.Clone()
		c.Teams[i] = &ct
	}
	for id, p := range l.Players {
		cp := *p
		cp.Player = p.Clone()
		cp.AbilityMeta = slices.Clone(p.AbilityMeta)
		c.Players[id] = &cp
	}
	c.Gear = l.Gear.Clone()
	return c
}

// Caps are the growth limits (M5 plan §11.2).
type Caps struct{ AttrGrowth, Abilities, Pitches int }

// DefaultCaps: +15 per attribute above the generated value, 3 abilities,
// 5 pitches.
var DefaultCaps = Caps{AttrGrowth: 15, Abilities: 3, Pitches: 5}

// Validate checks every team (domain.Team.Validate, its nine players in
// the league and on it) and every player's ability and pitch caps and
// attribute ranges. The growth cap isn't checked here: a swap can bring a
// value above it (offseasontest.Apply checks raises).
func (l *League) Validate(caps Caps) error {
	var errs []error
	if !slices.IsSortedFunc(l.Teams, func(a, b *Team) int { return cmp.Compare(a.ID, b.ID) }) {
		errs = append(errs, errors.New("teams not sorted by ID"))
	}
	for _, t := range l.Teams {
		if err := t.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("team %s: %w", t.ID, err))
		}
		if len(t.Roster) != domain.RosterSize {
			errs = append(errs, fmt.Errorf("team %s: %d players", t.ID, len(t.Roster)))
		}
		for _, id := range t.Roster {
			p := l.Players[id]
			switch {
			case p == nil:
				errs = append(errs, fmt.Errorf("team %s: player %s isn't in the league", t.ID, id))
				continue
			case p.TeamID != t.ID:
				errs = append(errs, fmt.Errorf("player %s: on team %s, says %s", id, t.ID, p.TeamID))
			}
			if len(p.Abilities) > caps.Abilities {
				errs = append(errs, fmt.Errorf("player %s: %d abilities, cap %d", id, len(p.Abilities), caps.Abilities))
			}
			if len(p.AbilityMeta) != len(p.Abilities) {
				errs = append(errs, fmt.Errorf("player %s: %d abilities, %d ability metas", id, len(p.Abilities), len(p.AbilityMeta)))
			}
			if len(p.Pitches) > caps.Pitches {
				errs = append(errs, fmt.Errorf("player %s: %d pitches, cap %d", id, len(p.Pitches), caps.Pitches))
			}
			if err := p.Attrs.Validate(); err != nil {
				errs = append(errs, fmt.Errorf("player %s: %w", id, err))
			}
		}
	}
	return errors.Join(errs...)
}
