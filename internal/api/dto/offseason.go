package dto

import "baseball-sim/internal/store"

// OffseasonDTO is GET /seasons/{id}/offseason (E18.4's Audit part, E19.6's
// Reveal). Never holds factions, origins, tags, metric keys, rank lists,
// preview targets or hidden attributes.
type OffseasonDTO struct {
	Season OffseasonSeason `json:"season"`
	Audit  *AuditDTO       `json:"audit"`  // null until the season is audited
	Reveal *RevealDTO      `json:"reveal"` // null until the Reveal
}

// OffseasonSeason names the season.
type OffseasonSeason struct {
	ID     string `json:"id"`
	Number *int   `json:"number"`
}

// AuditDTO is Saturday's published Audit.
type AuditDTO struct {
	PublishedAt string             `json:"publishedAt"`
	Results     AuditResults       `json:"results"`
	Categories  []AuditCategoryDTO `json:"categories"`
	Verdicts    []Grievance        `json:"verdicts"` // the decided Grievances (E21.2), division order
	Teams       []AuditTeamDTO     `json:"teams"`
}

// AuditResults are the close's places (E18.2); null when missing.
type AuditResults struct {
	Champion *AuditResultDTO `json:"champion"`
	RunnerUp *AuditResultDTO `json:"runnerUp"`
	Last     *AuditResultDTO `json:"last"`
}

// AuditResultDTO is one place.
type AuditResultDTO struct {
	Team   TeamRef `json:"team"`
	W      int     `json:"w"`
	L      int     `json:"l"`
	Crowns int     `json:"crowns"`
}

// AuditCategoryDTO is one drawn category and its award.
type AuditCategoryDTO struct {
	ID        string      `json:"id"`
	Label     string      `json:"label"`
	AwardName string      `json:"awardName"`
	Kind      string      `json:"kind"`
	Scope     string      `json:"scope"`
	Winner    AwardWinner `json:"winner"`
	Value     string      `json:"value"`
}

// AwardWinner is the winning team, and the player for player scope.
type AwardWinner struct {
	Team   TeamRef    `json:"team"`
	Player *PlayerRef `json:"player,omitempty"`
}

// AuditTeamDTO is one team's Audit.
type AuditTeamDTO struct {
	Team       TeamRef        `json:"team"`
	Rank       int            `json:"rank"`
	Crowns     int            `json:"crowns"`
	KnownFor   []KnownForDTO  `json:"knownFor"`
	Candidates []CandidateDTO `json:"candidates"`
}

// KnownForDTO is one known-for category.
type KnownForDTO struct {
	CategoryID string `json:"categoryId"`
	Label      string `json:"label"`
	Rank       int    `json:"rank"`
}

// CandidateDTO is one candidate item (no targets).
type CandidateDTO struct {
	Slot        int    `json:"slot"`
	ItemID      string `json:"itemId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CategoryID  string `json:"categoryId"`
}

// NewOffseasonDTO builds the response; v nil means not audited yet, rv
// nil not revealed yet. grievances are the season's (E21.2); the Audit
// lists the decided ones.
func NewOffseasonDTO(si store.SeasonInfo, v *store.AuditView, rv *store.RevealView, grievances []store.GrievanceRow, names map[string]store.PlayerName) OffseasonDTO {
	out := OffseasonDTO{Season: OffseasonSeason{ID: si.ID, Number: si.Number}, Reveal: NewRevealDTO(rv, names)}
	if v == nil {
		return out
	}
	a := &AuditDTO{PublishedAt: v.PublishedAt, Categories: []AuditCategoryDTO{}, Verdicts: []Grievance{}, Teams: []AuditTeamDTO{}}
	for _, g := range grievances {
		if g.Verdict != nil {
			a.Verdicts = append(a.Verdicts, NewGrievance(g))
		}
	}
	place := func(r store.AuditResult) *AuditResultDTO {
		if !r.Available {
			return nil
		}
		return &AuditResultDTO{Team: NewTeamRef(r.Team), W: r.W, L: r.L, Crowns: r.Crowns}
	}
	a.Results = AuditResults{Champion: place(v.Results.Champion), RunnerUp: place(v.Results.RunnerUp), Last: place(v.Results.Last)}
	for _, c := range v.Categories {
		cd := AuditCategoryDTO{ID: c.ID, Label: c.Label, AwardName: c.AwardName, Kind: c.Kind, Scope: c.Scope,
			Winner: AwardWinner{Team: NewTeamRef(c.Winner)}, Value: c.Value}
		if c.WinnerPlayer != "" {
			p := NewPlayerRef(c.WinnerPlayer, names)
			cd.Winner.Player = &p
		}
		a.Categories = append(a.Categories, cd)
	}
	for _, t := range v.Teams {
		td := AuditTeamDTO{Team: NewTeamRef(t.Team), Rank: t.Rank, Crowns: t.Crowns, KnownFor: []KnownForDTO{}, Candidates: []CandidateDTO{}}
		for _, k := range t.KnownFor {
			td.KnownFor = append(td.KnownFor, KnownForDTO{CategoryID: k.CategoryID, Label: k.Label, Rank: k.Rank})
		}
		for _, c := range t.Candidates {
			td.Candidates = append(td.Candidates, CandidateDTO{Slot: c.Slot, ItemID: c.ItemID, Name: c.Name, Description: c.Description, CategoryID: c.Category})
		}
		a.Teams = append(a.Teams, td)
	}
	out.Audit = a
	return out
}
