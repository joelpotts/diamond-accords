// Package gear is the things players carry (E20.1): a bat, a glove and a
// kit piece each at most, every piece giving attribute bonuses while it's
// carried and, on a Prototype, an ability. It holds the catalog
// (content/gear), the rules for rarity, names and serials, how a piece is
// made and upgraded, how gear joins a player for one game (Equip) and the
// new league's starting gear.
//
// Everything here is pure except LoadDir: randomness comes from the
// *rand.Rand the caller passes. Factions and origins are design data:
// they stay in the YAML and never reach the database, the API or events
// (lore.md §0.3).
package gear

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
)

// Slot is where a player carries a piece: one piece per slot.
type Slot string

// The three slots, in the order a player's pieces are listed.
const (
	SlotBat   Slot = "bat"
	SlotGlove Slot = "glove"
	SlotKit   Slot = "kit"
)

// Slots lists the slots in their order: bat, glove, kit.
var Slots = []Slot{SlotBat, SlotGlove, SlotKit}

func (s Slot) order() int { return slices.Index(Slots, s) }

// Rarity is a piece's rarity, lowest first.
type Rarity string

// The rarities.
const (
	Standard  Rarity = "standard"
	Custom    Rarity = "custom"
	Prototype Rarity = "prototype"
)

// Rarities lists the rarities, lowest first.
var Rarities = []Rarity{Standard, Custom, Prototype}

// Rank is the rarity's place, 0 for Standard; -1 for an unknown one.
func (r Rarity) Rank() int { return slices.Index(Rarities, r) }

// Who a type is handed to (Type.For).
const (
	ForAny      = "any"
	ForPosition = "position"
	ForPitcher  = "pitcher"
)

// MaxTotal is the most a single piece may add, all attributes together.
const MaxTotal = 8

// Factions a gear type can come from: the ability factions and the ten
// minor signatories (E16.1). Internal design data: never stored or served.
var Factions = append(slices.Clone(abilities.Factions),
	"Glamwave", "PingPoint", "Safe-T Mutual", "Arcadia", "Dreamdeck", "Litigrate",
	"Maglev Transit", "Deepcore", "Sanitron", "Petronix")

// InertAttrs are the attributes the engine never reads (Leadership,
// Stamina and Durability: domain.AbilityOnlyAttrs, guarded by
// internal/engine/abilityonly_test.go). A piece may carry one only as a
// secondary bonus on a Prototype whose ability scales with it (E24.4).
var InertAttrs = func() []string {
	var keys []string
	for _, d := range domain.AbilityOnlyAttrs() {
		keys = append(keys, d.Key)
	}
	return keys
}()

// Upgrade is what a type's pieces gain when they move up a rarity.
type Upgrade struct {
	Attr    string `yaml:"attr" json:"attr,omitempty"`       // Standard to Custom: the second attribute, at +2
	Ability string `yaml:"ability" json:"ability,omitempty"` // to Prototype: the ability it gains
}

// Type is one catalog entry (content/gear/*.yaml): a kind of piece, with
// its native rarity. Pieces are made from it.
type Type struct {
	ID          string         `yaml:"id" json:"id"`
	Name        string         `yaml:"name" json:"name"`
	Noun        string         `yaml:"noun" json:"noun"`
	Description string         `yaml:"description" json:"description"`
	Slot        Slot           `yaml:"slot" json:"slot"`
	Rarity      Rarity         `yaml:"rarity" json:"rarity"`
	Bonuses     map[string]int `yaml:"bonuses" json:"bonuses"`
	For         string         `yaml:"for" json:"for"`
	Positions   []string       `yaml:"positions" json:"positions,omitempty"`
	Ability     string         `yaml:"ability" json:"ability,omitempty"`
	Upgrade     Upgrade        `yaml:"upgrade" json:"upgrade"`
	// Faction and Origin are behind-the-scenes design data: left out of
	// the canonical JSON (gear_types.definition).
	Faction string `yaml:"faction" json:"-"`
	Origin  string `yaml:"origin" json:"-"`
}

// Definition is the type's canonical JSON, without faction or origin:
// what gear_types.definition stores.
func (t Type) Definition() (json.RawMessage, error) {
	b, err := json.Marshal(t)
	if err != nil {
		return nil, fmt.Errorf("gear: %s: %w", t.ID, err)
	}
	return b, nil
}

// Total is the sum of bonuses.
func Total(bonuses map[string]int) int {
	n := 0
	for _, v := range bonuses {
		n += v
	}
	return n
}

// Primary is the largest bonus's attribute; ties go to the first in key
// order. "" without bonuses.
func Primary(bonuses map[string]int) string {
	best := ""
	for _, k := range slices.Sorted(maps.Keys(bonuses)) {
		if best == "" || bonuses[k] > bonuses[best] {
			best = k
		}
	}
	return best
}

// HandedTo reports whether a type's pieces may be handed to a player:
// the lineup's pitcher, or a fielder at pos.
func (t Type) HandedTo(pitcher bool, pos domain.Position) bool {
	switch t.For {
	case ForPitcher:
		return pitcher
	case ForPosition:
		return !pitcher && (len(t.Positions) == 0 || slices.Contains(t.Positions, pos.String()))
	default:
		return true
	}
}

// Catalog is the loaded, validated gear types and name lists.
type Catalog struct {
	types    map[string]Type
	words    []string // custom-words.txt, in file order
	suffixes []string // model-suffixes.txt, in file order
}

// Type looks a type up by ID.
func (c *Catalog) Type(id string) (Type, bool) {
	t, ok := c.types[id]
	return t, ok
}

// IDs lists every type ID, sorted.
func (c *Catalog) IDs() []string { return slices.Sorted(maps.Keys(c.types)) }

// Types lists every type, by ID.
func (c *Catalog) Types() []Type {
	out := make([]Type, 0, len(c.types))
	for _, id := range c.IDs() {
		out = append(out, c.types[id])
	}
	return out
}

// Words are the Custom-name words, in file order (picks are by index).
func (c *Catalog) Words() []string { return slices.Clone(c.words) }

// Suffixes are the Prototype model suffixes, in file order.
func (c *Catalog) Suffixes() []string { return slices.Clone(c.suffixes) }
