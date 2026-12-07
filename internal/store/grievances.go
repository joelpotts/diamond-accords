package store

import (
	"context"
	"encoding/json"
	"fmt"
)

// GrievanceRow is a season's Grievance (E21.1) with its series so far:
// head-to-head wins from final games only (HeadToHead), and Remaining, the
// pair's games still to play. Verdict is nil until the Audit decides it
// (E21.2): "upheld" or "dismissed".
type GrievanceRow struct {
	Plaintiff, Defendant         TeamRef
	Stakes                       string
	PlaintiffWins, DefendantWins int
	Remaining                    int
	Verdict                      *string
}

// SeasonGrievances returns a season's Grievances in division order
// (league, division), plaintiff by name; none for a season without them.
func (s *Store) SeasonGrievances(ctx context.Context, season string) ([]GrievanceRow, error) {
	rows, err := s.R.ListSeasonGrievances(ctx, season)
	if err != nil {
		return nil, fmt.Errorf("store: grievances of %s: %w", season, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	recs, err := s.HeadToHead(ctx, season)
	if err != nil {
		return nil, err
	}
	wins := make(map[[2]string]int, len(recs))
	for _, r := range recs {
		wins[[2]string{r.TeamID, r.OpponentID}] = r.W
	}
	out := make([]GrievanceRow, 0, len(rows))
	for _, r := range rows {
		g := GrievanceRow{
			Plaintiff: TeamRef{ID: r.PlaintiffID, Abbrev: r.PAbbrev, City: r.PCity, Name: r.PName},
			Defendant: TeamRef{ID: r.DefendantID, Abbrev: r.DAbbrev, City: r.DCity, Name: r.DName},
			Stakes:    r.Stakes, Verdict: r.Verdict, Remaining: int(r.Remaining),
			PlaintiffWins: wins[[2]string{r.PlaintiffID, r.DefendantID}],
			DefendantWins: wins[[2]string{r.DefendantID, r.PlaintiffID}],
		}
		if err := json.Unmarshal([]byte(r.PColors), &g.Plaintiff.Colors); err != nil {
			return nil, fmt.Errorf("store: team %s colors: %w", r.PlaintiffID, err)
		}
		if err := json.Unmarshal([]byte(r.DColors), &g.Defendant.Colors); err != nil {
			return nil, fmt.Errorf("store: team %s colors: %w", r.DefendantID, err)
		}
		out = append(out, g)
	}
	return out, nil
}
