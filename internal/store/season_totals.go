package store

import (
	"context"
	"fmt"

	"baseball-sim/internal/stats"
	"baseball-sim/internal/store/db"
)

// applySeasonTotals adds one finished game's batting and pitching lines to
// the season summary tables (E12.1). FinishGame runs it in the same
// transaction as the lines and standings, so the totals can't drift from
// the lines: they commit or roll back together.
func applySeasonTotals(ctx context.Context, q *db.Queries, seasonID string, box stats.BoxScore) error {
	for side := range 2 {
		for _, l := range box.Batting[side] {
			if err := q.AddSeasonBatting(ctx, db.AddSeasonBattingParams{
				SeasonID: seasonID, PlayerID: string(l.PlayerID), TeamID: string(l.TeamID),
				Pa: int64(l.PA), Ab: int64(l.AB), R: int64(l.R), H: int64(l.H), D2b: int64(l.D2B), D3b: int64(l.D3B),
				Hr: int64(l.HR), Rbi: int64(l.RBI), Bb: int64(l.BB), So: int64(l.SO), Hbp: int64(l.HBP),
				Sb: int64(l.SB), Cs: int64(l.CS), Sf: int64(l.SF), Sh: int64(l.SH), Lob: int64(l.LOB),
				PitchesSeen: int64(l.PitchesSeen), Fouls: int64(l.Fouls), Bunts: int64(l.Bunts),
				WtFlyouts: int64(l.WTFlyouts), HrLongFt: int64(l.HRLongFt), AbilityTriggers: int64(l.AbilityTriggers),
			}); err != nil {
				return fmt.Errorf("store: season batting of %s: %w", l.PlayerID, err)
			}
		}
		p := box.Pitching[side]
		var w, l int64
		switch p.Decision {
		case stats.Win:
			w = 1
		case stats.Loss:
			l = 1
		}
		if err := q.AddSeasonPitching(ctx, db.AddSeasonPitchingParams{
			SeasonID: seasonID, PlayerID: string(p.PlayerID), TeamID: string(p.TeamID),
			Outs: int64(p.Outs), Bf: int64(p.BF), H: int64(p.H), R: int64(p.R), Er: int64(p.ER), Bb: int64(p.BB),
			So: int64(p.SO), Hbp: int64(p.HBP), Hr: int64(p.HR), W: w, L: l, Pitches: int64(p.Pitches), Wp: int64(p.WP),
		}); err != nil {
			return fmt.Errorf("store: season pitching of %s: %w", p.PlayerID, err)
		}
	}
	return nil
}

// RecomputeSeasonTotals rebuilds a season's summary tables from the stat
// lines of its final games, in one transaction: what cmd/recompute-stats
// runs after rewriting lines, and what to run after a restore. The result
// equals what FinishGame maintains game by game.
func (s *Store) RecomputeSeasonTotals(ctx context.Context, seasonID string) error {
	return s.WriteTx(ctx, func(q *db.Queries) error {
		err := q.DeleteSeasonBatting(ctx, seasonID)
		if err == nil {
			err = q.DeleteSeasonPitching(ctx, seasonID)
		}
		if err == nil {
			err = q.RebuildSeasonBatting(ctx, &seasonID)
		}
		if err == nil {
			err = q.RebuildSeasonPitching(ctx, &seasonID)
		}
		if err != nil {
			return fmt.Errorf("store: season totals of %s: %w", seasonID, err)
		}
		return nil
	})
}
