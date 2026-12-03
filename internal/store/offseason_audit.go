package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
)

// IsAudited reports whether season has had its Audit (E18.4).
func IsAudited(ctx context.Context, q *db.Queries, season string) (bool, error) {
	_, err := q.GetOffseasonAudit(ctx, season)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("store: audit of %s: %w", season, err)
	}
	return true, nil
}

// PreviousCategoryIDs are the categories the season before season drew
// (none for a league's first season, or before any Audit).
func PreviousCategoryIDs(ctx context.Context, q *db.Queries, season string) ([]string, error) {
	ids, err := q.ListPreviousCategoryIDs(ctx, season)
	if err != nil {
		return nil, fmt.Errorf("store: previous categories of %s: %w", season, err)
	}
	return ids, nil
}

// SaveAudit writes Saturday's Audit (E18.4): the audit row, the drawn
// categories with their winners and every team's ranks, each team's
// known-for categories and its candidates (with Saturday's preview
// targets, never served). One call per season, on the caller's
// transaction.
func SaveAudit(ctx context.Context, q *db.Queries, season string, a offseason.Audit, auditedAt time.Time, catVersion, itemVersion string) error {
	wrap := func(err error) error { return fmt.Errorf("store: save audit of %s: %w", season, err) }
	if err := q.InsertOffseasonAudit(ctx, db.InsertOffseasonAuditParams{
		SeasonID: season, AuditedAt: auditedAt.UTC().Format(time.RFC3339), CategoriesVersion: catVersion, ItemsVersion: itemVersion,
	}); err != nil {
		return wrap(err)
	}
	for _, c := range a.Categories {
		if len(c.Ranks) == 0 {
			return wrap(fmt.Errorf("category %s has no ranks", c.ID))
		}
		win := c.Ranks[0]
		ranks, err := json.Marshal(c.Ranks)
		if err != nil {
			return wrap(err)
		}
		if err := q.InsertOffseasonCategory(ctx, db.InsertOffseasonCategoryParams{
			SeasonID: season, CategoryID: c.ID, DrawOrder: int64(c.DrawOrder), Name: c.Name, Award: c.Award,
			Kind: c.Kind, Scope: c.Scope, WinnerTeamID: string(win.TeamID), WinnerPlayerID: nullable(string(win.PlayerID)),
			Value: win.Value, Display: c.Metric().Display(win.Value), Tied: b2i(win.Tied), Ranks: string(ranks),
		}); err != nil {
			return wrap(fmt.Errorf("category %s: %w", c.ID, err))
		}
	}
	for _, t := range a.Teams {
		for i, k := range t.KnownFor {
			if err := q.InsertOffseasonKnownFor(ctx, db.InsertOffseasonKnownForParams{
				SeasonID: season, TeamID: string(t.TeamID), Slot: int64(i + 1), CategoryID: k.CategoryID, Rank: int64(k.Rank),
			}); err != nil {
				return wrap(fmt.Errorf("team %s known for %s: %w", t.TeamID, k.CategoryID, err))
			}
		}
		for _, c := range t.Candidates {
			targets, err := json.Marshal(c.Targets)
			if err != nil {
				return wrap(err)
			}
			if err := q.InsertOffseasonCandidate(ctx, db.InsertOffseasonCandidateParams{
				SeasonID: season, TeamID: string(t.TeamID), Slot: int64(c.Slot), ItemID: c.ItemID, Targets: string(targets),
			}); err != nil {
				return wrap(fmt.Errorf("team %s candidate %s: %w", t.TeamID, c.ItemID, err))
			}
		}
	}
	return nil
}

// AuditView is a season's published Audit, for the API (E18.4): no
// targets, tags, metric keys, factions or origins.
type AuditView struct {
	PublishedAt string
	Results     struct{ Champion, RunnerUp, Last AuditResult }
	Categories  []AuditCategoryView
	Teams       []AuditTeamView
}

// AuditResult is one of the close's places (E18.2).
type AuditResult struct {
	Team      TeamRef
	W, L      int
	Crowns    int
	Available bool // false when the season has no such row
}

// AuditCategoryView is one drawn category and its award.
type AuditCategoryView struct {
	ID, Label, AwardName, Kind, Scope string
	Winner                            TeamRef
	WinnerPlayer                      string // player scope only
	Value                             string // the metric's display
}

// AuditTeamView is one team's Audit.
type AuditTeamView struct {
	Team       TeamRef
	Rank       int
	Crowns     int
	KnownFor   []AuditKnownFor
	Candidates []AuditCandidate
}

// AuditKnownFor is one known-for category.
type AuditKnownFor struct {
	CategoryID, Label string
	Rank              int
}

// AuditCandidate is one candidate item, without its preview targets.
type AuditCandidate struct {
	Slot                                int
	ItemID, Name, Description, Category string
}

// OffseasonAudit reads a season's published Audit: nil when the season
// exists but hasn't been audited, ErrNotFound for an unknown season.
func (s *Store) OffseasonAudit(ctx context.Context, season string) (*AuditView, error) {
	var v *AuditView
	err := s.readTx(ctx, func(q *db.Queries) error {
		if _, err := q.GetSeason(ctx, season); errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: season %s", ErrNotFound, season)
		} else if err != nil {
			return err
		}
		audit, err := q.GetOffseasonAudit(ctx, season)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		v = &AuditView{PublishedAt: audit.AuditedAt}
		teams, err := teamRefs(ctx, q)
		if err != nil {
			return err
		}
		results, err := q.ListSeasonResults(ctx, season)
		if err != nil {
			return err
		}
		crowns := map[string]int{}
		rank := map[string]int{}
		for _, r := range results {
			ar := AuditResult{Team: teams[r.TeamID], W: int(r.W), L: int(r.L), Crowns: int(r.Crowns), Available: true}
			switch {
			case r.Champion == 1:
				v.Results.Champion = ar
			case r.RunnerUp == 1:
				v.Results.RunnerUp = ar
			case r.LastPlace == 1:
				v.Results.Last = ar
			}
			crowns[r.TeamID], rank[r.TeamID] = int(r.Crowns), int(r.FinalRank)
		}
		cats, err := q.ListOffseasonCategories(ctx, season)
		if err != nil {
			return err
		}
		for _, c := range cats {
			cv := AuditCategoryView{ID: c.CategoryID, Label: c.Name, AwardName: c.Award, Kind: c.Kind, Scope: c.Scope,
				Winner: teams[c.WinnerTeamID], Value: c.Display}
			if c.WinnerPlayerID != nil {
				cv.WinnerPlayer = *c.WinnerPlayerID
			}
			v.Categories = append(v.Categories, cv)
		}
		byTeam := map[string]*AuditTeamView{}
		known, err := q.ListOffseasonKnownFor(ctx, season)
		if err != nil {
			return err
		}
		for _, k := range known {
			tv := byTeam[k.TeamID]
			if tv == nil {
				tv = &AuditTeamView{Team: teams[k.TeamID], Rank: rank[k.TeamID], Crowns: crowns[k.TeamID], Candidates: []AuditCandidate{}}
				byTeam[k.TeamID] = tv
			}
			tv.KnownFor = append(tv.KnownFor, AuditKnownFor{CategoryID: k.CategoryID, Label: k.Name, Rank: int(k.Rank)})
		}
		cands, err := q.ListOffseasonCandidates(ctx, season)
		if err != nil {
			return err
		}
		for _, c := range cands {
			if tv := byTeam[c.TeamID]; tv != nil {
				tv.Candidates = append(tv.Candidates, AuditCandidate{Slot: int(c.Slot), ItemID: c.ItemID, Name: c.Name,
					Description: c.Description, Category: c.CategoryID})
			}
		}
		// Final-rank order, champion first; a team without a result last, by ID.
		for _, r := range results {
			if tv := byTeam[r.TeamID]; tv != nil {
				v.Teams = append(v.Teams, *tv)
				delete(byTeam, r.TeamID)
			}
		}
		for _, k := range known {
			if tv := byTeam[k.TeamID]; tv != nil {
				v.Teams = append(v.Teams, *tv)
				delete(byTeam, k.TeamID)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: offseason audit: %w", err)
	}
	return v, nil
}

// teamRefs are every team's public identity, by ID.
func teamRefs(ctx context.Context, q *db.Queries) (map[string]TeamRef, error) {
	rows, err := q.ListTeams(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]TeamRef, len(rows))
	for _, r := range rows {
		t := TeamRef{ID: r.ID, Abbrev: r.Abbrev, City: r.City, Name: r.Name}
		if err := json.Unmarshal([]byte(r.Colors), &t.Colors); err != nil {
			return nil, fmt.Errorf("team %s colors: %w", r.ID, err)
		}
		out[r.ID] = t
	}
	return out, nil
}
