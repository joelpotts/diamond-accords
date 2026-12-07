package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// SeasonResult is one team's final place in a closed season (E18.2).
type SeasonResult struct {
	TeamID                        string
	Rank, W, L                    int
	Crowns                        int // the team's crowns after this season
	Champion, RunnerUp, LastPlace bool
	Tiebreak                      string // "", "head_to_head" or "coin_flip"
}

// SeasonResults returns a closed season's results by rank, or ErrNotFound
// when the season isn't closed.
func (s *Store) SeasonResults(ctx context.Context, season string) ([]SeasonResult, error) {
	rows, err := s.R.ListSeasonResults(ctx, season)
	if err != nil {
		return nil, fmt.Errorf("store: results of %s: %w", season, err)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("store: results of %s: %w", season, ErrNotFound)
	}
	out := make([]SeasonResult, len(rows))
	for i, r := range rows {
		out[i] = SeasonResult{TeamID: r.TeamID, Rank: int(r.FinalRank), W: int(r.W), L: int(r.L), Crowns: int(r.Crowns),
			Champion: r.Champion == 1, RunnerUp: r.RunnerUp == 1, LastPlace: r.LastPlace == 1}
		if r.Tiebreak != nil {
			out[i].Tiebreak = *r.Tiebreak
		}
	}
	return out, nil
}

// SeasonCloseInfo is when a season closed and the sky its champion chose
// for the next season.
type SeasonCloseInfo struct {
	ClosedAt, SkyName, SkyHex string // empty while not closed
}

// SeasonClose returns a season's close; ErrNotFound for an unknown season.
func (s *Store) SeasonClose(ctx context.Context, season string) (SeasonCloseInfo, error) {
	r, err := s.R.GetSeasonClose(ctx, season)
	if errors.Is(err, sql.ErrNoRows) {
		return SeasonCloseInfo{}, fmt.Errorf("store: season %s: %w", season, ErrNotFound)
	}
	if err != nil {
		return SeasonCloseInfo{}, fmt.Errorf("store: close of %s: %w", season, err)
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	return SeasonCloseInfo{ClosedAt: deref(r.ClosedAt), SkyName: deref(r.SkyName), SkyHex: deref(r.SkyHex)}, nil
}

// Honours are a team's crowns (since the last Hopper, E22.1) and all-time
// titles (counted from season_results, so they can't drift).
type Honours struct{ Crowns, Titles int }

// TeamHonours returns every team's honours by team id.
func (s *Store) TeamHonours(ctx context.Context) (map[string]Honours, error) {
	rows, err := s.R.ListTeamHonours(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: honours: %w", err)
	}
	out := make(map[string]Honours, len(rows))
	for _, r := range rows {
		out[r.ID] = Honours{Crowns: int(r.Crowns), Titles: int(r.Titles)}
	}
	return out, nil
}

// Places are a closed season's champion, runner-up and last place.
type Places struct{ Champion, RunnerUp, LastPlace string }

// PreviousSeasonPlaces returns the places of the season before season
// (E16.3's previous-season link), for the Grudge and the Underdog (E21.4,
// E21.5). ok is false for a league's first season or when the season
// before isn't closed.
func (s *Store) PreviousSeasonPlaces(ctx context.Context, season string) (p Places, ok bool, err error) {
	row, err := s.R.GetSeason(ctx, season)
	if errors.Is(err, sql.ErrNoRows) {
		return Places{}, false, fmt.Errorf("store: season %s: %w", season, ErrNotFound)
	}
	if err != nil {
		return Places{}, false, fmt.Errorf("store: season %s: %w", season, err)
	}
	if row.PreviousSeasonID == nil {
		return Places{}, false, nil
	}
	results, err := s.SeasonResults(ctx, *row.PreviousSeasonID)
	if errors.Is(err, ErrNotFound) {
		return Places{}, false, nil
	}
	if err != nil {
		return Places{}, false, err
	}
	for _, r := range results {
		switch {
		case r.Champion:
			p.Champion = r.TeamID
		case r.RunnerUp:
			p.RunnerUp = r.TeamID
		case r.LastPlace:
			p.LastPlace = r.TeamID
		}
	}
	return p, true, nil
}

// AllTime is a team's record over its closed seasons (E23.3).
type AllTime struct{ W, L, Seasons int }

// TeamAllTime sums a team's wins and losses over the closed seasons
// (season_results); zero for a team that hasn't finished one.
func (s *Store) TeamAllTime(ctx context.Context, team string) (AllTime, error) {
	var a AllTime
	err := s.reader.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(w), 0), COALESCE(SUM(l), 0), COUNT(*) FROM season_results WHERE team_id = ?`, team).Scan(&a.W, &a.L, &a.Seasons)
	if err != nil {
		return AllTime{}, fmt.Errorf("store: all-time record of %s: %w", team, err)
	}
	return a, nil
}
