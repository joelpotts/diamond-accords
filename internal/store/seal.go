package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"baseball-sim/internal/store/db"
)

// UnsealSeasonStats lifts a season's seal (E17.1) in the caller's write
// transaction: the Audit (E18.4) calls it with the rest of its writes. A
// season already unsealed is a no-op; an unknown one is ErrNotFound.
func UnsealSeasonStats(ctx context.Context, q *db.Queries, seasonID string) error {
	n, err := q.UnsealSeasonStats(ctx, seasonID)
	if err != nil {
		return fmt.Errorf("store: unseal %s: %w", seasonID, err)
	}
	if n > 0 {
		return nil
	}
	if _, err := q.GetSeason(ctx, seasonID); errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: unseal: season %s: %w", seasonID, ErrNotFound)
	} else if err != nil {
		return fmt.Errorf("store: unseal %s: %w", seasonID, err)
	}
	return nil
}

// UnsealSeasonStats is the package function in its own transaction, for
// tools and tests.
func (s *Store) UnsealSeasonStats(ctx context.Context, seasonID string) error {
	return s.WriteTx(ctx, func(q *db.Queries) error { return UnsealSeasonStats(ctx, q, seasonID) })
}
