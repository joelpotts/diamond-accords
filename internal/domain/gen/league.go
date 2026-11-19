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
	// Sponsors are the teams' sponsor keys, in team order: for the seed
	// command's dry-run report and tests only. Never stored or sent (lore
	// stays behind the scenes).
	Sponsors []string `json:"-"`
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
	if have := cfg.Names.Teams.mascotCount(); opts.Teams > have {
		return GeneratedLeague{}, fmt.Errorf("gen: %d teams need more mascots than content/names/teams.yaml has (%d)", opts.Teams, have)
	}
	tg, err := NewTeamGenerator(opts.Seed, cfg)
	if err != nil {
		return GeneratedLeague{}, err
	}

	var gl GeneratedLeague
	for l := range opts.Leagues {
		lg := League{ID: domain.LeagueID(fmt.Sprintf("L%d", l+1)), Name: fmt.Sprintf("League %d", l+1)}
		if l < len(cfg.Names.Teams.Leagues) {
			lg.Name = cfg.Names.Teams.Leagues[l]
		}
		gl.Leagues = append(gl.Leagues, lg)
		names, ok := cfg.Names.Teams.Divisions[opts.DivisionsPerLeague]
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

	gl.Sponsors = tg.Deal(opts.Teams)
	for i := range opts.Teams {
		t, ps, sponsor := tg.team(TeamOptions{Mode: opts.Mode, NeutralPark: opts.NeutralParks, Sponsor: gl.Sponsors[i]})
		gl.Sponsors[i] = sponsor // differs from the deal only if its mascots ran out
		div := gl.Divisions[i%nDiv]
		t.LeagueID, t.DivisionID = div.LeagueID, div.ID
		gl.Teams = append(gl.Teams, t)
		gl.Players = append(gl.Players, ps...)
	}
	return gl, nil
}
