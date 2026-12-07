package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/store/db"
)

// NewFacesDays are the game-days of the first season after a team's Hopper
// reset on which narration says "nine brand-new faces" (E23.4): the team's
// first three games on a league where every team plays every game-day.
const NewFacesDays = 3

// TeamLegacy reads what narration knows about team's history for a game of
// season on gameDay (E23.4), to freeze into the game's setup: its crowns
// now (E18.2), whether it won the previous season (E16.3's link), whether
// the previous season's Reveal sent it into the Hopper (only on game-days
// 1-NewFacesDays) and who it got back from the Hopper pool (E22.1). nil
// when all of that is empty. Crowns change only at the close and the
// Reveal, when no season game is built, so this is stable for a season.
func (s *Store) TeamLegacy(ctx context.Context, teamID, season string, gameDay int) (*domain.TeamLegacy, error) {
	var out *domain.TeamLegacy
	err := s.readTx(ctx, func(q *db.Queries) error {
		row, err := q.GetSeason(ctx, season)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("season %s: %w", season, ErrNotFound)
		} else if err != nil {
			return err
		}
		prev := ""
		if row.PreviousSeasonID != nil {
			prev = *row.PreviousSeasonID
		}
		lg, err := q.GetTeamLegacy(ctx, db.GetTeamLegacyParams{PreviousSeasonID: prev, TeamID: teamID})
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("team %s: %w", teamID, ErrNotFound)
		} else if err != nil {
			return err
		}
		l := &domain.TeamLegacy{Crowns: int(lg.Crowns), Defending: lg.Defending == 1, NewFaces: lg.Hoppered == 1 && gameDay <= NewFacesDays}
		if prev != "" {
			ids, err := q.ListHopperReturns(ctx, db.ListHopperReturnsParams{SeasonID: prev, TeamID: teamID})
			if err != nil {
				return err
			}
			for _, id := range ids {
				l.Returned = append(l.Returned, domain.PlayerID(*id))
			}
		}
		if !l.IsZero() {
			out = l
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: legacy of %s in %s: %w", teamID, season, err)
	}
	return out, nil
}
