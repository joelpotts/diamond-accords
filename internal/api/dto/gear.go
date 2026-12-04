package dto

import (
	"fmt"
	"maps"
	"slices"

	"baseball-sim/internal/gear"
	"baseball-sim/internal/store"
)

// GearDTO is a piece of gear on a public page (E20.3): its names, effect,
// holder and where it came from. Never a faction, an origin or an
// attribute value: bonuses are amounts, like ability effects.
type GearDTO struct {
	Serial      string      `json:"serial"`     // "piston-bat-0042"
	Name        string      `json:"name"`       // display name
	SerialName  string      `json:"serialName"` // "Piston Bat #0042"
	TypeName    string      `json:"typeName"`   // "Piston Bat"
	Description string      `json:"description"`
	Slot        string      `json:"slot"`    // bat, glove, kit
	Rarity      string      `json:"rarity"`  // standard, custom, prototype
	Bonuses     []GearBonus `json:"bonuses"` // largest first, ties by attribute
	Ability     *AbilityDTO `json:"ability,omitempty"`
	MadeFor     *PlayerRef  `json:"madeFor,omitempty"`
	Holder      *PlayerRef  `json:"holder,omitempty"` // absent: the Lost & Found
	HolderTeam  *TeamRef    `json:"holderTeam,omitempty"`
	Provenance  string      `json:"provenance"` // "Issued before Season 1", "Stolen from the Helios Blackout, Season 4"
}

// GearBonus is one bonus: an attribute key and its points.
type GearBonus struct {
	Attr   string `json:"attr"`
	Amount int    `json:"amount"`
}

// GearEventDTO is one entry of a piece's history, oldest first.
type GearEventDTO struct {
	Seq        int        `json:"seq"`
	Season     int        `json:"season"` // 0: before season 1
	Kind       string     `json:"kind"`   // the gear_events kind
	Text       string     `json:"text"`
	FromPlayer *PlayerRef `json:"fromPlayer,omitempty"`
	ToPlayer   *PlayerRef `json:"toPlayer,omitempty"`
	FromTeam   *TeamRef   `json:"fromTeam,omitempty"`
	ToTeam     *TeamRef   `json:"toTeam,omitempty"`
}

// GearPage is GET /gear/{serial}.
type GearPage struct {
	Piece   GearDTO        `json:"piece"`
	History []GearEventDTO `json:"history"`
}

func playerRef(n *store.PlayerName) *PlayerRef {
	if n == nil {
		return nil
	}
	r := NewPlayerRef(n.ID, map[string]store.PlayerName{n.ID: *n})
	return &r
}

func teamRef(t *store.TeamRef) *TeamRef {
	if t == nil {
		return nil
	}
	r := NewTeamRef(*t)
	return &r
}

// theTeam is "the Helios Blackout".
func theTeam(t *store.TeamRef) string {
	if t == nil {
		return "another team"
	}
	return "the " + t.City + " " + t.Name
}

func season(n int) string {
	if n <= 0 {
		return "before Season 1"
	}
	return fmt.Sprintf("Season %d", n)
}

// EventText is one history entry's wording, the same as a provenance line.
func EventText(e store.GearEventView, retiredIntoName string) string {
	s := season(e.SeasonNumber)
	switch e.Kind {
	case gear.EventIssued:
		return "Issued " + s
	case gear.EventMade:
		if e.Source == "sponsor_prototype" {
			return "A Sponsor Prototype, " + s
		}
		return "Made in " + s
	case gear.EventClaimed:
		return "Claimed from the Lost & Found, " + s
	case gear.EventStolen:
		return "Stolen from " + theTeam(e.FromTeam) + ", " + s
	case gear.EventSeized:
		return "Seized from " + theTeam(e.FromTeam) + ", " + s
	case gear.EventRepossessed:
		return "Repossessed from " + theTeam(e.FromTeam) + ", " + s
	case gear.EventHandedDown:
		who := "a teammate"
		if e.FromPlayer != nil {
			who = e.FromPlayer.FirstName + " " + e.FromPlayer.LastName
		}
		return "Handed down by " + who + ", " + s
	case gear.EventCrafted:
		return "Crafted in " + s
	case gear.EventUpgraded:
		return "Refitted in " + s
	case gear.EventLost:
		return "Sent to the Lost & Found, " + s
	case gear.EventMelted:
		if retiredIntoName != "" {
			return "Melted into " + retiredIntoName + ", " + s
		}
		return "Melted, " + s
	}
	return e.Kind + ", " + s
}

// Provenance is where a piece came from: its last event into its current
// holder; in the Lost & Found, since when; melted, what it went into.
func Provenance(v store.GearView) string {
	if v.RetiredInto != "" {
		name := v.RetiredIntoName
		if name == "" {
			name = v.RetiredInto
		}
		return "Melted into " + name
	}
	if v.Holder == nil {
		since := 0
		if n := len(v.History); n > 0 {
			since = v.History[n-1].SeasonNumber
		}
		return "In the Lost & Found since " + season(since)
	}
	for i := len(v.History) - 1; i >= 0; i-- {
		if e := v.History[i]; string(e.Event.ToPlayer) == v.Holder.ID {
			return EventText(e, "")
		}
	}
	return ""
}

// NewGearDTO converts a store view.
func NewGearDTO(v store.GearView) GearDTO {
	d := GearDTO{
		Serial: v.Serial, Name: v.Name, SerialName: fmt.Sprintf("%s #%04d", v.TypeName, v.Number), TypeName: v.TypeName,
		Description: v.Description, Slot: string(v.Slot), Rarity: string(v.Rarity), Bonuses: []GearBonus{},
		MadeFor: playerRef(v.MadeFor), Holder: playerRef(v.Holder), Provenance: Provenance(v),
	}
	if v.Holder != nil {
		d.HolderTeam = teamRef(v.HolderTeam)
	}
	for _, k := range slices.Sorted(maps.Keys(v.Bonuses)) {
		d.Bonuses = append(d.Bonuses, GearBonus{Attr: k, Amount: v.Bonuses[k]})
	}
	slices.SortStableFunc(d.Bonuses, func(a, b GearBonus) int { return b.Amount - a.Amount })
	if a := v.Ability; a != nil {
		d.Ability = &AbilityDTO{ID: a.ID, Name: a.Name, Description: a.Description, Polarity: a.Polarity, Owner: a.Owner}
	}
	return d
}

// NewGearPage is a piece and its history.
func NewGearPage(v store.GearView) GearPage {
	p := GearPage{Piece: NewGearDTO(v), History: []GearEventDTO{}}
	for _, e := range v.History {
		p.History = append(p.History, GearEventDTO{
			Seq: e.Seq, Season: e.SeasonNumber, Kind: e.Kind, Text: EventText(e, v.RetiredIntoName),
			FromPlayer: playerRef(e.FromPlayer), ToPlayer: playerRef(e.ToPlayer), FromTeam: teamRef(e.FromTeam), ToTeam: teamRef(e.ToTeam),
		})
	}
	return p
}
