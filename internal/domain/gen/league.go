package gen

import (
	"errors"
	"fmt"

	"baseball-sim/internal/domain"
)

// LeagueOptions sizes a generated league.
type LeagueOptions struct {
	Seed               uint64
	Teams              int // must be divisible by Leagues × DivisionsPerLeague
	Leagues            int
	DivisionsPerLeague int
	Mode               Mode // ModeAllAverage + NeutralParks: calibration league
	NeutralParks       bool
}

// League is a top-level league (e.g. two leagues of 15 teams).
type League struct {
	ID   domain.LeagueID `json:"id"`
	Name string          `json:"name"`
}

// Division groups teams within a league.
type Division struct {
	ID       domain.DivisionID `json:"id"`
	LeagueID domain.LeagueID   `json:"leagueId"`
	Name     string            `json:"name"`
}

// GeneratedLeague is everything needed to seed a league.
type GeneratedLeague struct {
	Leagues   []League        `json:"leagues"`
	Divisions []Division      `json:"divisions"`
	Teams     []domain.Team   `json:"teams"`
	Players   []domain.Player `json:"players"` // every team's roster, in team order
}

var leagueNames = []string{"Atlantic League", "Pacific League", "Continental League", "Coastal League"}

// divisionNames for common division counts; others are numbered.
var divisionNames = map[int][]string{
	1: {""},
	2: {"East", "West"},
	3: {"East", "Central", "West"},
	4: {"North", "South", "East", "West"},
}

// GenerateLeague builds a complete league: leagues, divisions, and teams
// assigned round-robin to divisions, with all their players.
func GenerateLeague(opts LeagueOptions, cfg Config) (GeneratedLeague, error) {
	if opts.Teams <= 0 || opts.Leagues <= 0 || opts.DivisionsPerLeague <= 0 {
		return GeneratedLeague{}, errors.New("gen: teams, leagues and divisions per league must be positive")
	}
	nDiv := opts.Leagues * opts.DivisionsPerLeague
	if opts.Teams%nDiv != 0 {
		return GeneratedLeague{}, fmt.Errorf("gen: %d teams can't be split evenly into %d divisions", opts.Teams, nDiv)
	}
	if opts.Teams > len(cfg.Names.Cities) || opts.Teams > len(cfg.Names.Teams) {
		return GeneratedLeague{}, fmt.Errorf("gen: %d teams need at least as many cities (%d) and nicknames (%d)",
			opts.Teams, len(cfg.Names.Cities), len(cfg.Names.Teams))
	}
	tg, err := NewTeamGenerator(opts.Seed, cfg)
	if err != nil {
		return GeneratedLeague{}, err
	}

	var gl GeneratedLeague
	for l := range opts.Leagues {
		lg := League{ID: domain.LeagueID(fmt.Sprintf("L%d", l+1)), Name: fmt.Sprintf("League %d", l+1)}
		if l < len(leagueNames) {
			lg.Name = leagueNames[l]
		}
		gl.Leagues = append(gl.Leagues, lg)
		names, ok := divisionNames[opts.DivisionsPerLeague]
		for d := range opts.DivisionsPerLeague {
			name := fmt.Sprintf("Division %d", d+1)
			if ok {
				name = names[d]
			}
			gl.Divisions = append(gl.Divisions, Division{
				ID:       domain.DivisionID(fmt.Sprintf("%s-D%d", lg.ID, d+1)),
				LeagueID: lg.ID,
				Name:     name,
			})
		}
	}

	for i := range opts.Teams {
		t, ps := tg.Team(TeamOptions{Mode: opts.Mode, NeutralPark: opts.NeutralParks})
		div := gl.Divisions[i%nDiv]
		t.LeagueID, t.DivisionID = div.LeagueID, div.ID
		gl.Teams = append(gl.Teams, t)
		gl.Players = append(gl.Players, ps...)
	}
	return gl, nil
}
