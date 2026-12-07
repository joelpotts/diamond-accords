package dto

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
	"baseball-sim/internal/teamabilities"
)

// RevealDTO is Sunday's published Reveal (E19.6): every team in reveal
// order, last place first. Attribute changes are deltas: never the
// hidden values the ledger stores.
type RevealDTO struct {
	PublishedAt string          `json:"publishedAt"`
	Sky         *SkyDTO         `json:"sky,omitempty"` // next season's sky (E18.2)
	Teams       []RevealTeamDTO `json:"teams"`
	Hopper      *HopperResetDTO `json:"hopper"` // the Hopper reset (E22.1), or null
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
	Settlement  *SettlementDTO   `json:"settlement"`  // the won Grievance's Settlement (E21.2), or null
	Gear        []GearChangeDTO  `json:"gear"`        // the item's and the Settlement's gear changes (E20.2), in ledger order
	TeamAbility *TeamAbilityDTO  `json:"teamAbility"` // the team's ability for next season (E21.3), or null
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

// SettlementDTO is an upheld Grievance's Settlement (E21.2): the item and
// what it changed, or, for a plaintiff the Hopper takes, Skipped "hopper"
// and no item.
type SettlementDTO struct {
	Stakes      string      `json:"stakes"`
	Defendant   TeamRef     `json:"defendant"`
	ItemID      string      `json:"itemId,omitempty"`
	Name        string      `json:"name,omitempty"`
	Description string      `json:"description,omitempty"`
	Skipped     string      `json:"skipped,omitempty"` // hopper
	Changes     []ChangeDTO `json:"changes"`
	// TeamAbility is the team ability it granted for next season (the
	// Injunction), or absent.
	TeamAbility *TeamAbilityDTO `json:"teamAbility,omitempty"`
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

// GearChangeDTO is one gear change in a team's Reveal (E20.2): a piece
// made, crafted, refitted, claimed, stolen, repossessed, handed down, or
// sent to the Lost & Found. Public facts only: never faction or origin.
type GearChangeDTO struct {
	Kind    string          `json:"kind"` // granted, crafted, upgraded, claimed, stolen, repossessed, handed_down, lost (seized: E21.2)
	Serial  string          `json:"serial"`
	Name    string          `json:"name"`
	Rarity  string          `json:"rarity"` // standard, custom, prototype
	Slot    string          `json:"slot"`   // bat, glove, kit
	To      *ChangeSrc      `json:"to,omitempty"`
	From    *ChangeSrc      `json:"from,omitempty"`
	Bonuses []GearBonusDTO  `json:"bonuses"` // largest first, ties by attribute
	Ability *AbilitySummary `json:"ability,omitempty"`
}

// GearBonusDTO is one of a piece's bonuses: the attribute and its points.
type GearBonusDTO struct {
	Label string `json:"label"`
	Delta int    `json:"delta"`
}

// AbilitySummary is an ability's ID and public name.
type AbilitySummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// gearKinds maps gear_events kinds to the public kinds; melted pieces are
// left out (the crafted piece is the change people see).
var gearKinds = map[string]string{
	"made": "granted", "crafted": "crafted", "upgraded": "upgraded", "claimed": "claimed", "stolen": "stolen",
	"seized": "seized", "repossessed": "repossessed", "handed_down": "handed_down", "lost": "lost",
}

// GearChanges turns a block's ChangeGear ledger rows into public gear
// changes, in ledger order.
func GearChanges(changes []offseason.Change, teams map[string]store.TeamRef, abilityNames map[string]string, names map[string]store.PlayerName) []GearChangeDTO {
	out := []GearChangeDTO{}
	holder := func(player, team string) *ChangeSrc {
		if player == "" {
			return nil
		}
		p := NewPlayerRef(player, names)
		return &ChangeSrc{Team: NewTeamRef(teams[team]), Player: &p}
	}
	for _, c := range changes {
		if c.Kind != offseason.ChangeGear {
			continue
		}
		after, ok := offseason.ParseGearSnapshot(c.After)
		kind := gearKinds[after.Event]
		if !ok || kind == "" {
			continue
		}
		d := GearChangeDTO{Kind: kind, Serial: after.Serial, Name: after.Name, Rarity: after.Rarity, Slot: after.Slot,
			To: holder(after.HolderPlayer, after.HolderTeam), Bonuses: []GearBonusDTO{}}
		if before, ok := offseason.ParseGearSnapshot(c.Before); ok && before.HolderPlayer != after.HolderPlayer {
			d.From = holder(before.HolderPlayer, before.HolderTeam)
		}
		for _, k := range slices.Sorted(maps.Keys(after.Bonuses)) {
			d.Bonuses = append(d.Bonuses, GearBonusDTO{Label: k, Delta: after.Bonuses[k]})
		}
		slices.SortStableFunc(d.Bonuses, func(a, b GearBonusDTO) int { return b.Delta - a.Delta })
		if after.Ability != "" {
			n := after.Ability
			if name, ok := abilityNames[after.Ability]; ok {
				n = name
			}
			d.Ability = &AbilitySummary{ID: after.Ability, Name: n}
		}
		out = append(out, d)
	}
	return out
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
		for _, c := range slices.Concat(t.Changes, t.Settlement) {
			if c.PlayerID != "" {
				ids = append(ids, string(c.PlayerID))
			}
			if c.OtherTeamID != "" && len(c.Targets.Others) > 0 {
				ids = append(ids, string(c.Targets.Others[0]))
			}
			for _, s := range []offseason.Snapshot{c.Before, c.After} { // gear holders (E20.2)
				if g, ok := offseason.ParseGearSnapshot(s); ok && g.HolderPlayer != "" {
					ids = append(ids, g.HolderPlayer)
				}
			}
		}
	}
	if v.Hopper != nil {
		ids = append(ids, HopperPlayerIDs(*v.Hopper)...)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// NewRevealDTO builds the reveal part; nil before the Reveal.
func NewRevealDTO(v *store.RevealView, names map[string]store.PlayerName) *RevealDTO {
	if v == nil {
		return nil
	}
	out := &RevealDTO{PublishedAt: v.PublishedAt, Teams: []RevealTeamDTO{}, Hopper: NewHopperResetDTO(v.Hopper, names)}
	if v.Sky != nil {
		out.Sky = &SkyDTO{Name: v.Sky.Name, Color: v.Sky.Hex}
	}
	for _, t := range v.Teams {
		td := RevealTeamDTO{Team: NewTeamRef(t.Team), Rank: t.Rank, Gear: GearChanges(slices.Concat(t.Changes, t.Settlement), v.TeamsByID, v.AbilityNames, names)}
		td.TeamAbility = revealTeamAbility(t.TeamAbilities, v.TeamsByID)
		td.Settlement = newSettlement(t, v, names)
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
// team abilities, the Hopper) are left out: they have their own fields
// (gear: RevealTeamDTO.Gear, GearChanges).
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

// newSettlement is a team's Settlement in its Reveal entry, nil for none.
// Every Settlement row carries the Grievance's stakes and defendant.
func newSettlement(t store.RevealTeamView, v *store.RevealView, names map[string]store.PlayerName) *SettlementDTO {
	if len(t.Settlement) == 0 {
		return nil
	}
	first := t.Settlement[0]
	stakes, _ := first.Targets.Params[offseason.ParamStakes].(string)
	def, _ := first.Targets.Params[offseason.ParamDefendant].(string)
	out := &SettlementDTO{Stakes: stakes, Defendant: NewTeamRef(v.TeamsByID[def]), Changes: []ChangeDTO{}}
	if first.Kind == offseason.ChangeSettlementSkipped {
		out.Skipped, _ = first.Targets.Params[offseason.ParamReason].(string)
		return out
	}
	it := v.Items[first.ItemID]
	out.ItemID, out.Name, out.Description = first.ItemID, it.Name, it.Description
	out.Changes = OffseasonChanges(t.Settlement, v.TeamsByID, v.AbilityNames, names)
	teamNames := map[string]string{}
	for id, tm := range v.TeamsByID {
		teamNames[id] = tm.City + " " + tm.Name
	}
	for _, g := range t.TeamAbilities {
		if g.Source != string(offseason.SourceSettlement) {
			continue
		}
		if d, ok := TeamAbilityBadge(g, teamNames); ok {
			out.TeamAbility = &d
			break
		}
	}
	return out
}

// revealTeamAbility is a team's ability for next season in its Reveal
// entry (E21.3): the first grant not from a Settlement (those show with
// the Settlement), by ability ID; nil for none.
func revealTeamAbility(grants []teamabilities.Grant, teams map[string]store.TeamRef) *TeamAbilityDTO {
	names := map[string]string{}
	for id, t := range teams {
		names[id] = t.City + " " + t.Name
	}
	for _, g := range grants {
		if g.Source == "settlement" {
			continue
		}
		if d, ok := TeamAbilityBadge(g, names); ok {
			return &d
		}
	}
	return nil
}
