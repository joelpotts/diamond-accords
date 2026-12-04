package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/store/db"
)

// ErrLeagueExists means the database already holds a league generated with
// different options; replacing it needs an explicit reset.
var ErrLeagueExists = errors.New("database already holds a different league")

// SeedRequest describes one run of the seed command.
type SeedRequest struct {
	Options    gen.LeagueOptions // how League was generated, Seed included
	League     gen.GeneratedLeague
	SeasonID   string // created as a draft season if missing
	SeasonName string
	Weights    ratings.Weights // for visible ratings
	Reset      bool            // delete the existing league first
}

// SeedLeague stores a generated league, all in one write transaction, so a
// failure (including a refused or failed reset) leaves the database as it
// was.
//
//   - Same options as the stored league: an idempotent re-save (SaveLeague).
//   - Different options, or a league saved without metadata: ErrLeagueExists,
//     unless Reset is set, in which case the old league is deleted first.
func (s *Store) SeedLeague(ctx context.Context, req SeedRequest) (SaveResult, error) {
	options, err := json.Marshal(req.Options)
	if err != nil {
		return SaveResult{}, err
	}
	var res SaveResult
	err = s.writeTx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if !req.Reset {
			if err := checkSameLeague(ctx, q, req.Options); err != nil {
				return err
			}
		} else if err := resetReferenceData(ctx, tx); err != nil {
			return err
		}

		err := q.EnsureSeason(ctx, db.EnsureSeasonParams{ID: req.SeasonID, Name: req.SeasonName, Status: "draft"})
		if err != nil {
			return fmt.Errorf("season %s: %w", req.SeasonID, err)
		}
		if res, err = saveLeague(ctx, q, req.League, req.SeasonID, req.Weights); err != nil {
			return err
		}
		// SQLite INTEGER is signed: store the seed's bits as an int64.
		// database/sql would reject a uint64 >= 2^63 outright.
		return q.UpsertLeagueMeta(ctx, db.UpsertLeagueMetaParams{Seed: int64(req.Options.Seed), Options: string(options)})
	})
	if err != nil {
		return SaveResult{}, fmt.Errorf("store: seed league: %w", err)
	}
	return res, nil
}

// checkSameLeague returns ErrLeagueExists unless the database is empty or
// holds a league generated with exactly these options.
func checkSameLeague(ctx context.Context, q *db.Queries, want gen.LeagueOptions) error {
	meta, err := q.GetLeagueMeta(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		n, err := q.CountTeams(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%w (%d teams, generation options unknown)", ErrLeagueExists, n)
		}
		return nil // empty database
	}
	if err != nil {
		return err
	}
	if meta.Source == SourceFile {
		return fmt.Errorf("%w (a league from a league file; cmd/seed --league manages it)", ErrLeagueExists)
	}
	var have gen.LeagueOptions
	if err := json.Unmarshal([]byte(meta.Options), &have); err != nil {
		return fmt.Errorf("league_meta options: %w", err)
	}
	have.Seed = uint64(meta.Seed) // the column is the source of truth for the seed
	if have != want {
		return fmt.Errorf("%w (seed %d, %d teams, %d leagues, %d divisions per league, mode %s)",
			ErrLeagueExists, have.Seed, have.Teams, have.Leagues, have.DivisionsPerLeague, have.Mode)
	}
	return nil
}

// resetReferenceData deletes the league: teams, players and everything
// hanging off them, children first so foreign keys never block a delete.
// Seasons and ability definitions are kept; they aren't generated data.
func resetReferenceData(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{
		"gear_events", "gear", "hopper_pool", "lineups", "roster_entries", "player_abilities", "player_pitches", "player_attributes",
		"players", "teams", "divisions", "leagues", "league_meta",
	} {
		// table comes from the fixed list above, never from input.
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			return fmt.Errorf("reset %s: %w", table, err)
		}
	}
	return nil
}
