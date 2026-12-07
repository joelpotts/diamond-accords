package dto

import "baseball-sim/internal/store"

// GrievanceSeries is a Grievance's head-to-head series (E21.1): wins from
// final games only, and the pair's games still to play.
type GrievanceSeries struct {
	PlaintiffWins int `json:"plaintiffWins"`
	DefendantWins int `json:"defendantWins"`
	Remaining     int `json:"remaining"`
}

// Grievance is one team's Grievance against a division rival (E21.1).
// Verdict is null until the Audit decides it (E21.2): "upheld" or
// "dismissed".
type Grievance struct {
	Plaintiff TeamRef         `json:"plaintiff"`
	Defendant TeamRef         `json:"defendant"`
	Stakes    string          `json:"stakes"`
	Series    GrievanceSeries `json:"series"`
	Verdict   *string         `json:"verdict"`
}

// NewGrievance converts the store's row.
func NewGrievance(g store.GrievanceRow) Grievance {
	return Grievance{
		Plaintiff: NewTeamRef(g.Plaintiff), Defendant: NewTeamRef(g.Defendant), Stakes: g.Stakes, Verdict: g.Verdict,
		Series: GrievanceSeries{PlaintiffWins: g.PlaintiffWins, DefendantWins: g.DefendantWins, Remaining: g.Remaining},
	}
}

// Grievances is GET /seasons/{id}/grievances: in division order, plaintiff
// by name; empty for a season without them.
type Grievances struct {
	Season     string      `json:"season"`
	Grievances []Grievance `json:"grievances"`
}

// NewGrievances converts a season's Grievances.
func NewGrievances(season string, rows []store.GrievanceRow) Grievances {
	out := Grievances{Season: season, Grievances: make([]Grievance, 0, len(rows))}
	for _, g := range rows {
		out.Grievances = append(out.Grievances, NewGrievance(g))
	}
	return out
}

// StandingsGrievance is a standings row's own filing (E21.1): whom the team
// sued and the series so far.
type StandingsGrievance struct {
	Defendant TeamRef `json:"defendant"`
	GrievanceSeries
}

// TeamGrievances is a team's Grievances for a season (E21.1): the one it
// filed and the one filed against it, null when there is none.
type TeamGrievances struct {
	Filed *Grievance `json:"filed"`
	Named *Grievance `json:"named"`
}

// TeamGrievancesOf picks team's two Grievances from the season's; nil when
// the season has none for it.
func TeamGrievancesOf(rows []store.GrievanceRow, team string) *TeamGrievances {
	var out TeamGrievances
	for _, g := range rows {
		if g.Plaintiff.ID == team {
			d := NewGrievance(g)
			out.Filed = &d
		}
		if g.Defendant.ID == team {
			d := NewGrievance(g)
			out.Named = &d
		}
	}
	if out.Filed == nil && out.Named == nil {
		return nil
	}
	return &out
}
