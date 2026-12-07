package store

import (
	"context"
	"fmt"
	"maps"
	"slices"
)

// The History page's read (E23.2): every audited season's results, the
// skies its Reveal announced, the Hopper's resets and the pool's size.
// A season is public here once its Audit is published (the Audit
// publishes the close, docs/league.md), so a closed but unaudited season,
// and the running one, never appear.

// HistorySeason is an audited season.
type HistorySeason struct {
	ID     string
	Number int
	Name   string
	// Sky is the sky its champion chose for the next season, once the
	// Reveal announced it; nil before.
	Sky *Sky
}

// HistoryResult is one team's close in an audited season, with its runs
// from the season's standings.
type HistoryResult struct {
	SeasonID                      string
	SeasonNumber                  int
	TeamID                        string
	Rank, W, L, RS, RA            int
	Crowns                        int // the team's crowns after this season
	Champion, RunnerUp, LastPlace bool
}

// HistoryView is everything GET /history is built from.
type HistoryView struct {
	Seasons   []HistorySeason // newest first
	Results   []HistoryResult // by season number, then rank
	Resets    []HopperResetView
	PoolCount int
	Teams     []TeamRef // every team, by ID
}

// History reads the History page's data in one read transaction.
func (s *Store) History(ctx context.Context) (HistoryView, error) {
	v, err := s.history(ctx)
	if err != nil {
		return HistoryView{}, fmt.Errorf("store: history: %w", err)
	}
	return v, nil
}

// history runs every read in one transaction: the raw SQL on tx, the
// generated queries on q.
func (s *Store) history(ctx context.Context) (HistoryView, error) {
	var v HistoryView
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return v, err
	}
	defer func() { _ = tx.Rollback() }() // a read: nothing to commit
	q := s.R.WithTx(tx)

	rows, err := tx.QueryContext(ctx, `
SELECT s.id, COALESCE(s.number, 0), s.name, s.sky_name, s.sky_hex, rev.season_id IS NOT NULL
FROM seasons s
JOIN offseason_audits a ON a.season_id = s.id
LEFT JOIN offseason_reveals rev ON rev.season_id = s.id
WHERE EXISTS (SELECT 1 FROM season_results r WHERE r.season_id = s.id)
ORDER BY COALESCE(s.number, 0) DESC, s.id DESC`)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var hs HistorySeason
		var skyName, skyHex *string
		var revealed bool
		if err := rows.Scan(&hs.ID, &hs.Number, &hs.Name, &skyName, &skyHex, &revealed); err != nil {
			return v, err
		}
		if revealed && skyName != nil && skyHex != nil {
			hs.Sky = &Sky{Name: *skyName, Hex: *skyHex}
		}
		v.Seasons = append(v.Seasons, hs)
	}
	if err := rows.Err(); err != nil {
		return v, err
	}

	res, err := tx.QueryContext(ctx, `
SELECT r.season_id, COALESCE(s.number, 0), r.team_id, r.final_rank, r.w, r.l,
       COALESCE(st.rs, 0), COALESCE(st.ra, 0), r.crowns, r.champion, r.runner_up, r.last_place
FROM season_results r
JOIN seasons s ON s.id = r.season_id
JOIN offseason_audits a ON a.season_id = r.season_id
LEFT JOIN standings st ON st.season_id = r.season_id AND st.team_id = r.team_id
ORDER BY COALESCE(s.number, 0), r.season_id, r.final_rank`)
	if err != nil {
		return v, err
	}
	defer res.Close()
	for res.Next() {
		var r HistoryResult
		if err := res.Scan(&r.SeasonID, &r.SeasonNumber, &r.TeamID, &r.Rank, &r.W, &r.L,
			&r.RS, &r.RA, &r.Crowns, &r.Champion, &r.RunnerUp, &r.LastPlace); err != nil {
			return v, err
		}
		v.Results = append(v.Results, r)
	}
	if err := res.Err(); err != nil {
		return v, err
	}

	// The ledger holds Hopper rows only for published Reveals.
	if _, v.Resets, err = loadHopperResets(ctx, q); err != nil {
		return v, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM hopper_pool`).Scan(&v.PoolCount); err != nil {
		return v, err
	}
	refs, err := teamRefs(ctx, q)
	if err != nil {
		return v, err
	}
	for _, id := range slices.Sorted(maps.Keys(refs)) {
		v.Teams = append(v.Teams, refs[id])
	}
	return v, nil
}
