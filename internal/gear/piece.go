package gear

import (
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"strings"

	"baseball-sim/internal/domain"
)

// MaxNumber is the highest serial number a type can reach.
const MaxNumber = 9999

// Source of a starting piece (gear.source, gear_events.source); other
// pieces name the item that brought them (E20.2).
const SourceStarting = "starting"

// Piece is one made piece of gear (a row of gear). Its serial never
// changes; its name changes only when it's upgraded, never when it moves.
type Piece struct {
	Serial         string          // "piston-bat-0042"
	TypeID         string          // "piston_bat"
	Number         int             // per type, from 1
	Name           string          // display name (Name, Make, Upgrade)
	Slot           Slot            //
	Rarity         Rarity          // its own, at least its type's
	Bonuses        map[string]int  // attribute key -> points
	Ability        string          // Prototype only
	Holder         domain.PlayerID // "": the Lost & Found
	MadeFor        domain.PlayerID // Custom and Prototype pieces made for someone
	AcquiredSeason int             // season number the holder got it; 0 = before season 1
	Source         string          // how the holder got it: SourceStarting or an item ID
	RetiredInto    string          // the serial it was melted into (E20.2); "" while it exists
	CreatedSeason  int
}

// Clone copies p, bonuses included.
func (p Piece) Clone() Piece {
	p.Bonuses = maps.Clone(p.Bonuses)
	return p
}

// Total is the sum of the piece's bonuses.
func (p Piece) Total() int { return Total(p.Bonuses) }

// Serial is a piece's serial slug: the type ID with hyphens, then its
// number in four digits ("piston-bat-0042").
func Serial(typeID string, number int) (string, error) {
	if number < 1 || number > MaxNumber {
		return "", fmt.Errorf("gear: %s: number %d out of 1-%d", typeID, number, MaxNumber)
	}
	return fmt.Sprintf("%s-%04d", strings.ReplaceAll(typeID, "_", "-"), number), nil
}

// SerialName is a piece's serial as people read it: "Piston Bat #0042".
func SerialName(t Type, number int) string { return fmt.Sprintf("%s #%04d", t.Name, number) }

// Owner is how a Custom name calls a player: their nickname, else their
// last name.
func Owner(p domain.Player) string {
	if p.Nickname != "" {
		return p.Nickname
	}
	return p.LastName
}

// possessive is narration.Possessive: "Jones'" and "Hot Sauce's".
func possessive(name string) string {
	if strings.HasSuffix(name, "s") || strings.HasSuffix(name, "S") {
		return name + "'"
	}
	return name + "'s"
}

// CustomName is "<Owner>'s <Word> <Noun>", the word drawn with one
// r.IntN from the catalog's words.
func (c *Catalog) CustomName(t Type, holder domain.Player, r *rand.Rand) string {
	return fmt.Sprintf("%s %s %s", possessive(Owner(holder)), c.words[r.IntN(len(c.words))], t.Noun)
}

// PrototypeName is "<type name> <suffix>", the suffix drawn with one
// r.IntN.
func (c *Catalog) PrototypeName(t Type, r *rand.Rand) string {
	return t.Name + " " + c.suffixes[r.IntN(len(c.suffixes))]
}

// Make makes piece number of a type, at rarity, for holder. At the type's
// native rarity it copies the type's bonuses and ability; asked for a
// higher one it applies the upgrade rule once or twice. A rarity below the
// native one is an error. Names draw from r: a native Custom piece one
// word, a native Prototype one suffix, each upgrade its own.
func Make(cat *Catalog, typeID string, rarity Rarity, holder domain.Player, number int, r *rand.Rand) (Piece, error) {
	t, ok := cat.Type(typeID)
	if !ok {
		return Piece{}, fmt.Errorf("gear: make: no type %q", typeID)
	}
	if rarity.Rank() < t.Rarity.Rank() {
		return Piece{}, fmt.Errorf("gear: make %s: rarity %s is below its native %s", typeID, rarity, t.Rarity)
	}
	serial, err := Serial(typeID, number)
	if err != nil {
		return Piece{}, err
	}
	p := Piece{
		Serial: serial, TypeID: typeID, Number: number, Slot: t.Slot, Rarity: t.Rarity,
		Bonuses: maps.Clone(t.Bonuses), Ability: t.Ability, Holder: holder.ID,
	}
	switch t.Rarity {
	case Standard:
		p.Name = SerialName(t, number)
	case Custom:
		p.Name, p.MadeFor = cat.CustomName(t, holder, r), holder.ID
	case Prototype:
		p.Name, p.MadeFor = cat.PrototypeName(t, r), holder.ID
	}
	for p.Rarity != rarity {
		if p, err = cat.Upgrade(p, holder, r); err != nil {
			return Piece{}, err
		}
	}
	return p, nil
}

// ErrMaxRarity is an upgrade of a Prototype.
var ErrMaxRarity = errors.New("gear: a prototype can't be upgraded")

// Upgrade raises a piece one rarity (E20.2's Custom Fitting and Workshop):
//   - Standard to Custom: its bonus becomes 4 (it stays 4 if it was) and
//     the type's upgrade.attr is added at +2; it gets a Custom name for
//     holder and is made for them.
//   - Custom to Prototype: the bonuses stay, it gains the type's
//     upgrade.ability and a Prototype name; made-for stays.
//
// A Prototype can't be upgraded (ErrMaxRarity). The serial never changes.
func (c *Catalog) Upgrade(p Piece, holder domain.Player, r *rand.Rand) (Piece, error) {
	t, ok := c.Type(p.TypeID)
	if !ok {
		return Piece{}, fmt.Errorf("gear: upgrade %s: no type %q", p.Serial, p.TypeID)
	}
	p = p.Clone()
	switch p.Rarity {
	case Standard:
		if len(p.Bonuses) != 1 || t.Upgrade.Attr == "" {
			return Piece{}, fmt.Errorf("gear: upgrade %s: a standard piece has one bonus and its type an upgrade.attr", p.Serial)
		}
		for k := range p.Bonuses {
			p.Bonuses[k] = max(p.Bonuses[k], 4)
		}
		p.Bonuses[t.Upgrade.Attr] += 2
		p.Rarity, p.Name, p.MadeFor = Custom, c.CustomName(t, holder, r), holder.ID
	case Custom:
		if t.Upgrade.Ability == "" {
			return Piece{}, fmt.Errorf("gear: upgrade %s: type %s has no upgrade.ability", p.Serial, t.ID)
		}
		p.Rarity, p.Ability, p.Name = Prototype, t.Upgrade.Ability, c.PrototypeName(t, r)
	default:
		return Piece{}, fmt.Errorf("%w (%s)", ErrMaxRarity, p.Serial)
	}
	return p, nil
}

// Stronger reports whether a is the stronger piece: higher rarity, then a
// higher bonus total, then having an ability, then the lower serial. The
// weaker of two goes to the Lost & Found (E20.2).
func Stronger(a, b Piece) bool {
	if ra, rb := a.Rarity.Rank(), b.Rarity.Rank(); ra != rb {
		return ra > rb
	}
	if ta, tb := a.Total(), b.Total(); ta != tb {
		return ta > tb
	}
	if ha, hb := a.Ability != "", b.Ability != ""; ha != hb {
		return ha
	}
	return a.Serial < b.Serial
}

// RollRarity draws a new piece's rarity with one r.IntN over the weights'
// total.
func RollRarity(r *rand.Rand, w Weights) Rarity {
	n := r.IntN(w.total())
	if n < w.Standard {
		return Standard
	}
	if n < w.Standard+w.Custom {
		return Custom
	}
	return Prototype
}

// Kinds of gear_events rows. E20.1 writes only EventIssued; the rest are
// E20.2's.
const (
	EventIssued      = "issued"
	EventMade        = "made"
	EventClaimed     = "claimed"
	EventStolen      = "stolen"
	EventSeized      = "seized"
	EventRepossessed = "repossessed"
	EventHandedDown  = "handed_down"
	EventUpgraded    = "upgraded"
	EventCrafted     = "crafted"
	EventMelted      = "melted"
	EventLost        = "lost"
)

// Event is one thing that happened to a piece (a gear_events row): its
// history, readable by serial (E20.3).
type Event struct {
	Seq          int // per piece, from 1; set when stored
	SeasonNumber int // 0 = before season 1
	Kind         string
	FromPlayer   domain.PlayerID
	ToPlayer     domain.PlayerID
	FromTeam     domain.TeamID
	ToTeam       domain.TeamID
	Source       string // SourceStarting or the item ID
	ChangeID     *int64 // the E19.1 ledger row, when there is one (E20.2)
}
