package domain

import (
	"maps"
	"slices"
)

// PlayerID identifies a player, e.g. "p_1042".
type PlayerID string

// Player is a player's identity, hidden attributes and abilities.
type Player struct {
	ID        PlayerID         `json:"id"`
	FirstName string           `json:"firstName"`
	LastName  string           `json:"lastName"`
	Nickname  string           `json:"nickname,omitempty"` // used in narration occasionally
	Bats      Hand             `json:"bats"`               // L, R, S
	Throws    Hand             `json:"throws"`             // L, R
	Positions []PositionRating `json:"positions"`
	Attrs     Attributes       `json:"attrs"`
	Pitches   []PitchType      `json:"pitches"`
	Abilities []AbilityRef     `json:"abilities"`
	Traits    Traits           `json:"traits"`
}

// PositionRating is an eligible position and proficiency (1-100).
type PositionRating struct {
	Position    Position `json:"position"`
	Proficiency int      `json:"proficiency"`
}

// PitchType is one pitch in a pitcher's repertoire.
type PitchType struct {
	Kind    PitchKind `json:"kind"`
	Grade   int       `json:"grade"`   // 1-100 quality
	Usage   float64   `json:"usage"`   // base selection weight, > 0
	VeloOff float64   `json:"veloOff"` // mph relative to fastball, e.g. -8
}

// AbilityRef references an ability by ID with optional parameters.
// Param values must be JSON scalars (string, float64, bool): numbers
// always decode as float64.
type AbilityRef struct {
	ID     string         `json:"id"`
	Params map[string]any `json:"params"`
}

// Traits are batting tendencies. All values are fractions in 0..1.
type Traits struct {
	PullPct        float64 `json:"pullPct"`
	GroundBallPct  float64 `json:"groundBallPct"`
	Aggressiveness float64 `json:"aggressiveness"`
}

// CanPitch reports whether P is among the player's positions.
func (p Player) CanPitch() bool {
	return slices.ContainsFunc(p.Positions, func(r PositionRating) bool { return r.Position == PosP })
}

// Clone returns a deep copy that shares no slices or maps with p.
func (p Player) Clone() Player {
	c := p // copies every value field, including the Attrs array
	c.Positions = slices.Clone(p.Positions)
	c.Pitches = slices.Clone(p.Pitches)
	if p.Abilities != nil {
		c.Abilities = make([]AbilityRef, len(p.Abilities))
		for i, a := range p.Abilities {
			c.Abilities[i] = AbilityRef{ID: a.ID, Params: maps.Clone(a.Params)}
		}
	}
	return c
}
