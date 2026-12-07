package weekend

import (
	"context"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/league"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/teamabilities"
)

// settlementStep is the Reveal's Settlement step (E21.2): the season's
// upheld Grievances (the Audit decided them), or nil when there are none.
func settlementStep(ctx context.Context, q *db.Queries, season string, items *offseason.Registry) (offseason.TeamStep, error) {
	rows, err := q.ListUpheldGrievances(ctx, season)
	if err != nil {
		return nil, fmt.Errorf("upheld grievances: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	upheld := make(map[domain.TeamID]offseason.Grievance, len(rows))
	for _, r := range rows {
		upheld[domain.TeamID(r.PlaintiffID)] = offseason.Grievance{
			Plaintiff: domain.TeamID(r.PlaintiffID), Defendant: domain.TeamID(r.DefendantID), Stakes: r.Stakes,
		}
	}
	return &offseason.SettlementStep{Items: items, Upheld: upheld}, nil
}

// grantSettlementAbilities writes the team ability grants the Settlements
// asked for (the Injunction's ChangeTeamAbility rows) for season number
// next, source "settlement". Idempotent, like every grant.
func grantSettlementAbilities(ctx context.Context, q *db.Queries, next int, changes []offseason.Change) error {
	for _, ch := range changes {
		if ch.Source != offseason.SourceSettlement || ch.Kind != offseason.ChangeTeamAbility {
			continue
		}
		g := teamabilities.Grant{AbilityID: ch.Targets.Ability, TeamID: ch.TeamID, Params: ch.Targets.Params, Source: string(offseason.SourceSettlement)}
		// Only the grant's own params: not the Grievance's stakes.
		params := map[string]any{}
		for k, v := range g.Params {
			if k != offseason.ParamStakes && k != offseason.ParamDefendant {
				params[k] = v
			}
		}
		g.Params = params
		if err := league.GrantTeamAbility(ctx, q, next, g); err != nil {
			return err
		}
	}
	return nil
}
