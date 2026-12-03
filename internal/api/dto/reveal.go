package dto

import (
	"fmt"
	"slices"
	"strings"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
)

// RevealDTO is Sunday's published Reveal (E19.6): every team in reveal
// order, last place first. Attribute changes are deltas: never the
// hidden values the ledger stores.
type RevealDTO struct {
	PublishedAt string          `json:"publishedAt"`
	Sky         *SkyDTO         `json:"sky,omitempty"` // next season's sky (E18.2)
	Teams       []RevealTeamDTO `json:"teams"`
	Hopper      any             `json:"hopper"` // null until E22.1
}

// SkyDTO is a sky colour.
type SkyDTO struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

// RevealTeamDTO is one team's part of the Reveal.
type RevealTeamDTO struct {
	Team        TeamRef          `json:"team"`
	Rank        int              `json:"rank"`
	Item        *RevealChangeDTO `json:"item"`        // null for a Hoppered team
	Settlement  *RevealChangeDTO `json:"settlement"`  // null until E21.2
	Gear        []any            `json:"gear"`        // [] until E20.2
	TeamAbility any              `json:"teamAbility"` // null until E21.3
}

// RevealChangeDTO is an item and what it changed.
type RevealChangeDTO struct {
	ItemID      string   `json:"itemId"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	DrawnFrom   []string `json:"drawnFrom"` // the team's candidates' names, slot order
	// FallbackFrom is the drawn item's name, only when it couldn't apply
	// and another candidate did.
	FallbackFrom string      `json:"fallbackFrom,omitempty"`
	Changes      []ChangeDTO `json:"changes"`
}

// ChangeDTO is one public change: a label and a delta or detail, never a
// hidden value.
type ChangeDTO struct {
	Kind   string     `json:"kind"` // attribute, ability, forget, pitch, bats, position, lineup, none
	Player *PlayerRef `json:"player,omitempty"`
	From   *ChangeSrc `json:"from,omitempty"` // the team taken or copied from
	Label  string     `json:"label"`
	Delta  *int       `json:"delta,omitempty"` // attribute changes only
	Detail string     `json:"detail,omitempty"`
}

// ChangeSrc is where a cross-team change came from.
type ChangeSrc struct {
	Team   TeamRef    `json:"team"`
	Player *PlayerRef `json:"player,omitempty"`
}

// RevealPlayerIDs lists the players a Reveal's changes name, for
// PlayerNames.
func RevealPlayerIDs(v *store.RevealView) []string {
	var ids []string
	if v == nil {
		return nil
	}
	for _, t := range v.Teams {
		for _, c := range t.Changes {
			if c.PlayerID != "" {
				ids = append(ids, string(c.PlayerID))
			}
			if c.OtherTeamID != "" && len(c.Targets.Others) > 0 {
				ids = append(ids, string(c.Targets.Others[0]))
			}
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// NewRevealDTO builds the reveal part; nil before the Reveal.
func NewRevealDTO(v *store.RevealView, names map[string]store.PlayerName) *RevealDTO {
	if v == nil {
		return nil
	}
	out := &RevealDTO{PublishedAt: v.PublishedAt, Teams: []RevealTeamDTO{}}
	if v.Sky != nil {
		out.Sky = &SkyDTO{Name: v.Sky.Name, Color: v.Sky.Hex}
	}
	for _, t := range v.Teams {
		td := RevealTeamDTO{Team: NewTeamRef(t.Team), Rank: t.Rank, Gear: []any{}}
		if !t.Hoppered && t.ItemID != "" {
			td.Item = &RevealChangeDTO{ItemID: t.ItemID, Name: t.Name, Description: t.Description,
				DrawnFrom: append([]string{}, t.DrawnFrom...), FallbackFrom: t.FallbackFrom,
				Changes: OffseasonChanges(t.Changes, v.TeamsByID, v.AbilityNames, names)}
		}
		out.Teams = append(out.Teams, td)
	}
	return out
}

// OffseasonChanges turns ledger rows into public changes (E19.6, shared
// with E23.3): one attributes row gives one entry per attribute that
// moved, with its delta; an ability row an ability entry and, when one was
// forgotten, a forget entry. Kinds the public changes don't cover (gear,
// team abilities, the Hopper) are left out: they have their own fields.
func OffseasonChanges(changes []offseason.Change, teams map[string]store.TeamRef, abilityNames map[string]string, names map[string]store.PlayerName) []ChangeDTO {
	out := []ChangeDTO{}
	for _, c := range changes {
		base := ChangeDTO{}
		if c.PlayerID != "" {
			p := NewPlayerRef(string(c.PlayerID), names)
			base.Player = &p
		}
		if c.OtherTeamID != "" {
			base.From = &ChangeSrc{Team: NewTeamRef(teams[string(c.OtherTeamID)])}
			if len(c.Targets.Others) > 0 {
				p := NewPlayerRef(string(c.Targets.Others[0]), names)
				base.From.Player = &p
			}
		}
		add := func(kind, label, detail string, delta *int) {
			d := base
			d.Kind, d.Label, d.Detail, d.Delta = kind, label, detail, delta
			out = append(out, d)
		}
		ability := func(id string) string {
			if n, ok := abilityNames[id]; ok {
				return n
			}
			return id
		}
		switch c.Kind {
		case offseason.ChangeAttributes:
			for _, def := range domain.AllAttrs() { // the attributes' own order
				after, ok := c.After.Attrs[def.Key]
				if !ok {
					continue
				}
				if delta := after - c.Before.Attrs[def.Key]; delta != 0 {
					add("attribute", def.Key, "", &delta)
				}
			}
		case offseason.ChangeAbility:
			add("ability", ability(c.Targets.Ability), "", nil)
			if forgot, ok := c.Targets.Params["forgot"].(string); ok && forgot != "" {
				add("forget", ability(forgot), "", nil)
			}
		case offseason.ChangePitch:
			// Grades are public (the player page): the new grade, and the
			// delta when the pitch was already thrown (Pitch Polish, E19.4).
			detail, before, after := "", grade(c.Before.Pitches, c.Targets.Pitch), grade(c.After.Pitches, c.Targets.Pitch)
			var delta *int
			if after > 0 {
				detail = fmt.Sprintf("grade %d", after)
			}
			if before > 0 && after > before {
				d := after - before
				delta = &d
			}
			add("pitch", c.Targets.Pitch, detail, delta)
		case offseason.ChangeBats:
			add("bats", "Bats", c.After.Bats, nil)
		case offseason.ChangePositions:
			// "from SS", and a new pitcher's repertoire (E19.4's Mound Audition).
			detail := ""
			if len(c.Before.Positions) > 0 {
				detail = "from " + c.Before.Positions[0].Position.String()
			}
			if len(c.After.Pitches) > 0 && len(c.Before.Pitches) == 0 {
				var ps []string
				for _, p := range c.After.Pitches {
					ps = append(ps, fmt.Sprintf("%s %d", p.Kind, p.Grade))
				}
				detail += "; " + strings.Join(ps, ", ")
			}
			add("position", primaryPosition(c.Before.Positions, c.After.Positions), detail, nil)
		case offseason.ChangeLineup:
			// The new order by last name when it changed (Batting Order
			// Rewrite); a position swap keeps the order.
			detail := ""
			if !sameOrder(c.Before.Lineup, c.After.Lineup) {
				var ns []string
				for _, sl := range c.After.Lineup {
					if n, ok := names[string(sl.PlayerID)]; ok {
						ns = append(ns, n.LastName)
					} else {
						ns = append(ns, string(sl.PlayerID))
					}
				}
				detail = strings.Join(ns, ", ")
			}
			add("lineup", "Batting order", detail, nil)
		case offseason.ChangeNone:
			add("none", "No change", "", nil)
		}
	}
	return out
}

// primaryPosition is the position a change gave: the first one new in
// after, else after's first.
func primaryPosition(before, after []domain.PositionRating) string {
	for _, a := range after {
		if !slices.ContainsFunc(before, func(b domain.PositionRating) bool { return b.Position == a.Position }) {
			return a.Position.String()
		}
	}
	if len(after) > 0 {
		return after[0].Position.String()
	}
	return ""
}

// grade is the grade of the pitch kind named kind in ps, 0 if absent.
func grade(ps []domain.PitchType, kind string) int {
	for _, p := range ps {
		if p.Kind.String() == kind {
			return p.Grade
		}
	}
	return 0
}

// sameOrder reports whether two lineups bat the same players in the same
// order (positions aside).
func sameOrder(a, b []domain.LineupSlot) bool {
	return slices.EqualFunc(a, b, func(x, y domain.LineupSlot) bool { return x.PlayerID == y.PlayerID })
}
