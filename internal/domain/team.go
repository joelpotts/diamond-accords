package domain

import "slices"

type (
	TeamID     string
	LeagueID   string
	DivisionID string
)

// A team is nine players in a fixed batting order: the eight fielders and a
// pitcher who pitches every inning of every game and bats (no DH). There are
// no substitutions, no rotation, no bullpen and no manager.
const (
	LineupSize = 9
	RosterSize = LineupSize
)

// Team is a club: identity, park and its nine players.
type Team struct {
	ID         TeamID                 `json:"id"`
	City       string                 `json:"city"`
	Name       string                 `json:"name"`
	Abbrev     string                 `json:"abbrev"` // "BCN"
	Colors     [2]string              `json:"colors"`
	LeagueID   LeagueID               `json:"leagueId"`
	DivisionID DivisionID             `json:"divisionId"`
	Park       Park                   `json:"park"`
	Roster     []PlayerID             `json:"roster"` // the nine players in the lineup
	Lineup     [LineupSize]LineupSlot `json:"lineup"` // fixed batting order, pitcher included
}

// Pitcher returns the lineup player at P (the team's only pitcher), or ""
// if there is none.
func (t Team) Pitcher() PlayerID {
	for _, s := range t.Lineup {
		if s.Position == PosP {
			return s.PlayerID
		}
	}
	return ""
}

// LineupSlot is one batting-order slot.
type LineupSlot struct {
	PlayerID PlayerID `json:"playerId"`
	Position Position `json:"position"`
}

// Clone returns a deep copy that shares no slices or maps with t.
func (t Team) Clone() Team {
	c := t // Colors and Lineup are arrays, so they are copied here
	c.Park.Dimensions.Points = slices.Clone(t.Park.Dimensions.Points)
	c.Roster = slices.Clone(t.Roster)
	return c
}
