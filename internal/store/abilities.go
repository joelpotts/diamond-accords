package store

import (
	"context"
	"fmt"

	"baseball-sim/internal/store/db"
)

// Ability is an abilities row: the catalog the API and the UI read (E9.1).
// Definition is the ability's canonical JSON.
type Ability struct {
	ID, Name, Description string
	Kind                  string // data or code
	Definition            string
	Version               int64
}

// UpsertAbilities writes the catalog in one transaction, replacing rows
// with the same ID. Running it again with the same catalog changes
// nothing.
func (s *Store) UpsertAbilities(ctx context.Context, abilities []Ability) error {
	return s.WriteTx(ctx, func(q *db.Queries) error {
		for _, a := range abilities {
			if err := q.UpsertAbility(ctx, db.UpsertAbilityParams{
				ID: a.ID, Name: a.Name, Description: a.Description, Kind: a.Kind, Definition: a.Definition, Version: a.Version,
			}); err != nil {
				return fmt.Errorf("store: ability %s: %w", a.ID, err)
			}
		}
		return nil
	})
}
