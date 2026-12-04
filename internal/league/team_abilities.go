package league

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/teamabilities"
)

// AwardTeamAbilities runs the registered awarders (teamabilities.Award)
// over the closed season's results (E18.2's champion, runner-up and last
// place) and inserts their grants for the next season, idempotently: the
// Reveal (to list them) and the next-season step can both call it and get
// the same rows. A closed season without results, or a random league
// (no league_meta), grants nothing.
func AwardTeamAbilities(ctx context.Context, q *db.Queries, closed int) ([]teamabilities.Grant, error) {
	season, err := q.GetSeasonByNumber(ctx, ptr(int64(closed)))
	if err != nil {
		return nil, fmt.Errorf("league: team abilities: season %d: %w", closed, err)
	}
	results, err := q.ListSeasonResults(ctx, season.ID)
	if err != nil {
		return nil, fmt.Errorf("league: team abilities: results of %s: %w", season.ID, err)
	}
	if len(results) == 0 {
		return nil, nil
	}
	meta, err := q.GetLeagueMeta(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // a random league (no league_meta): team abilities are the persistent league's
	}
	if err != nil {
		return nil, fmt.Errorf("league: team abilities: league meta: %w", err)
	}
	in := teamabilities.AwardInput{Closed: closed}
	for _, r := range results {
		switch {
		case r.Champion == 1:
			in.Champion = domain.TeamID(r.TeamID)
		case r.RunnerUp == 1:
			in.RunnerUp = domain.TeamID(r.TeamID)
		}
		if r.LastPlace == 1 {
			in.Last = domain.TeamID(r.TeamID)
		}
	}
	grants := teamabilities.Award(in, SeasonSeed(uint64(meta.Seed), closed+1))
	for _, g := range grants {
		if err := GrantTeamAbility(ctx, q, closed+1, g); err != nil {
			return nil, err
		}
	}
	return grants, nil
}

// GrantTeamAbility inserts one grant for a season number, idempotently
// (E21.2's Injunction uses it directly).
func GrantTeamAbility(ctx context.Context, q *db.Queries, season int, g teamabilities.Grant) error {
	params := []byte("{}")
	if len(g.Params) > 0 {
		var err error
		if params, err = json.Marshal(g.Params); err != nil {
			return fmt.Errorf("league: grant %s to %s: %w", g.AbilityID, g.TeamID, err)
		}
	}
	if _, err := q.InsertTeamAbilityGrant(ctx, db.InsertTeamAbilityGrantParams{
		SeasonNumber: int64(season), TeamID: string(g.TeamID), AbilityID: g.AbilityID, Params: string(params), Source: g.Source,
	}); err != nil {
		return fmt.Errorf("league: grant %s to %s for season %d: %w", g.AbilityID, g.TeamID, season, err)
	}
	return nil
}

// TeamAbilityGrants lists a season number's grants, by team then ability.
func TeamAbilityGrants(ctx context.Context, q *db.Queries, season int) ([]teamabilities.Grant, error) {
	return store.TeamAbilityGrants(ctx, q, season)
}

// seasonGrants is what the next-season step puts in season n's config:
// it awards for the closed season n-1 (when it has results), then reads
// every grant for n. Season 1 has none.
func seasonGrants(ctx context.Context, q *db.Queries, n int) ([]teamabilities.Grant, error) {
	if n <= 1 {
		return nil, nil
	}
	if _, err := AwardTeamAbilities(ctx, q, n-1); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return TeamAbilityGrants(ctx, q, n)
}
