package store

import (
	"context"
	"encoding/json"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/teamabilities"
)

// TeamAbilityGrants lists a season number's team ability grants (E21.3),
// by team then ability, on the caller's queries.
func TeamAbilityGrants(ctx context.Context, q *db.Queries, season int) ([]teamabilities.Grant, error) {
	rows, err := q.ListTeamAbilityGrants(ctx, int64(season))
	if err != nil {
		return nil, fmt.Errorf("store: team ability grants of season %d: %w", season, err)
	}
	var out []teamabilities.Grant
	for _, r := range rows {
		g := teamabilities.Grant{AbilityID: r.AbilityID, TeamID: domain.TeamID(r.TeamID), Source: r.Source}
		if r.Params != "{}" {
			if err := json.Unmarshal([]byte(r.Params), &g.Params); err != nil {
				return nil, fmt.Errorf("store: grant %s to %s: params: %w", r.AbilityID, r.TeamID, err)
			}
		}
		out = append(out, g)
	}
	return out, nil
}
