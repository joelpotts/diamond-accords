package league

import (
	"context"
	"fmt"
	"slices"

	"baseball-sim/internal/store"
)

// Structure is how a league is laid out: leagues, their divisions, and each
// division's teams, in a fixed order.
type Structure struct {
	Leagues []League
}

// League is a league of divisions.
type League struct {
	ID, Name  string
	Divisions []Division
}

// Division is a division and its teams (IDs, in order).
type Division struct {
	ID, LeagueID, Name string
	Teams              []string
}

// Teams lists every team, league by league and division by division.
func (s Structure) Teams() []string {
	var out []string
	for _, l := range s.Leagues {
		for _, d := range l.Divisions {
			out = append(out, d.Teams...)
		}
	}
	return out
}

// DivisionOf returns the ID of the division a team is in, "" if none.
func (s Structure) DivisionOf(team string) string {
	for _, l := range s.Leagues {
		for _, d := range l.Divisions {
			if slices.Contains(d.Teams, team) {
				return d.ID
			}
		}
	}
	return ""
}

// Assign lays teams out as the config says: sorted by ID, the first
// Teams/(Leagues×Divisions) in the first division, the next in the second,
// and so on. The same teams always give the same layout. Fewer teams than
// the config needs is an error; extra ones are left out (the first Teams by
// ID are used).
func Assign(teamIDs []string, cfg SeasonConfig) (Structure, error) {
	if err := cfg.Validate(); err != nil {
		return Structure{}, err
	}
	if len(teamIDs) < cfg.Teams {
		return Structure{}, fmt.Errorf("league: the config needs %d teams, there are %d", cfg.Teams, len(teamIDs))
	}
	ids := slices.Sorted(slices.Values(teamIDs))[:cfg.Teams]
	perDiv := cfg.Teams / (cfg.Leagues * cfg.DivisionsPerLeague)
	var s Structure
	n := 0
	for l := range cfg.Leagues {
		lg := League{ID: fmt.Sprintf("L%d", l+1), Name: fmt.Sprintf("League %d", l+1)}
		for d := range cfg.DivisionsPerLeague {
			lg.Divisions = append(lg.Divisions, Division{
				ID: fmt.Sprintf("%s-D%d", lg.ID, d+1), LeagueID: lg.ID, Name: fmt.Sprintf("Division %d", d+1),
				Teams: slices.Clone(ids[n : n+perDiv]),
			})
			n += perDiv
		}
		s.Leagues = append(s.Leagues, lg)
	}
	return s, nil
}

// LoadStructure reads the stored leagues, divisions and teams.
func LoadStructure(ctx context.Context, st *store.Store) (Structure, error) {
	rows, err := st.R.ListDivisionsWithTeams(ctx)
	if err != nil {
		return Structure{}, fmt.Errorf("league: structure: %w", err)
	}
	var s Structure
	for _, r := range rows {
		if len(s.Leagues) == 0 || s.Leagues[len(s.Leagues)-1].ID != r.LeagueID {
			s.Leagues = append(s.Leagues, League{ID: r.LeagueID, Name: r.LeagueName})
		}
		l := &s.Leagues[len(s.Leagues)-1]
		if len(l.Divisions) == 0 || l.Divisions[len(l.Divisions)-1].ID != r.DivisionID {
			l.Divisions = append(l.Divisions, Division{ID: r.DivisionID, LeagueID: r.LeagueID, Name: r.DivisionName})
		}
		d := &l.Divisions[len(l.Divisions)-1]
		d.Teams = append(d.Teams, r.TeamID)
	}
	return s, nil
}

// Check says whether the layout has the shape the config asks for: the
// leagues, the divisions in each, and the same number of teams in every
// division. The error says what differs.
func (s Structure) Check(cfg SeasonConfig) error {
	if len(s.Leagues) != cfg.Leagues {
		return fmt.Errorf("league: %d leagues stored, the config says %d", len(s.Leagues), cfg.Leagues)
	}
	perDiv := cfg.Teams / max(cfg.Leagues*cfg.DivisionsPerLeague, 1)
	for _, l := range s.Leagues {
		if len(l.Divisions) != cfg.DivisionsPerLeague {
			return fmt.Errorf("league: %s has %d divisions, the config says %d", l.ID, len(l.Divisions), cfg.DivisionsPerLeague)
		}
		for _, d := range l.Divisions {
			if len(d.Teams) != perDiv {
				return fmt.Errorf("league: division %s has %d teams, the config says %d", d.ID, len(d.Teams), perDiv)
			}
		}
	}
	return nil
}
