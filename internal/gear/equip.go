package gear

import (
	"maps"
	"slices"

	"baseball-sim/internal/domain"
)

// InPlay is one piece as a game used it (setup_snapshot.gear).
type InPlay struct {
	Serial         string         `json:"serial"`
	Name           string         `json:"name"`
	TypeID         string         `json:"typeId"`
	Slot           Slot           `json:"slot"`
	Rarity         Rarity         `json:"rarity"`
	Bonuses        map[string]int `json:"bonuses"`
	Ability        string         `json:"ability,omitempty"`        // attached: plans a hook this game
	DormantAbility string         `json:"dormantAbility,omitempty"` // carried, but not usable by this holder here
	Source         string         `json:"source"`                   // how the holder got it (E20.3 reads it)
}

// Usable reports whether a holder may use an ability in a game: the
// lineup's pitcher draws from the pitcher group, everyone else from the
// position group (games.Builder asks the ability registry).
type Usable func(abilityID string, pitcher bool) bool

// SortPieces orders pieces by slot: bat, glove, kit.
func SortPieces(pieces []Piece) {
	slices.SortStableFunc(pieces, func(a, b Piece) int { return a.Slot.order() - b.Slot.order() })
}

// Equip is a player as they play one game with their pieces: a clone of p
// with every piece's bonuses added (each attribute clamped to its range)
// and each Prototype ability appended to Abilities, after the player's
// own, in slot order, if usable says so and the player doesn't already
// have it (natively or from another piece). Otherwise the ability is
// recorded as dormant. Bonuses always apply. Without pieces p comes back
// unchanged and the list is nil.
func Equip(p domain.Player, pitcher bool, pieces []Piece, usable Usable) (domain.Player, []InPlay) {
	if len(pieces) == 0 {
		return p, nil
	}
	pieces = slices.Clone(pieces)
	SortPieces(pieces)
	c := p.Clone()
	out := make([]InPlay, 0, len(pieces))
	for _, piece := range pieces {
		for _, k := range slices.Sorted(maps.Keys(piece.Bonuses)) {
			if d, ok := domain.AttrByKey(k); ok {
				c.Attrs.Set(d.ID, c.Attrs.Get(d.ID)+piece.Bonuses[k])
			}
		}
		ip := InPlay{
			Serial: piece.Serial, Name: piece.Name, TypeID: piece.TypeID, Slot: piece.Slot, Rarity: piece.Rarity,
			Bonuses: maps.Clone(piece.Bonuses), Source: piece.Source,
		}
		if a := piece.Ability; a != "" {
			has := slices.ContainsFunc(c.Abilities, func(r domain.AbilityRef) bool { return r.ID == a })
			if !has && usable != nil && usable(a, pitcher) {
				c.Abilities = append(c.Abilities, domain.AbilityRef{ID: a})
				ip.Ability = a
			} else {
				ip.DormantAbility = a
			}
		}
		out = append(out, ip)
	}
	return c, out
}
