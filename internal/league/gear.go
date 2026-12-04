package league

import (
	"context"
	"fmt"

	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// StartingGear is BootDeps.StartingGear (and FileSeedRequest.After for
// cmd/seed --league --reset): it inserts the new league's starting gear
// (gear.Starting) inside the seed transaction, each piece with one
// "issued" event. The gear types must already be upserted.
func StartingGear(cat *gear.Catalog, cfg gear.Config, leagueSeed uint64) func(ctx context.Context, q *db.Queries, gl gen.GeneratedLeague) error {
	return func(ctx context.Context, q *db.Queries, gl gen.GeneratedLeague) error {
		pieces, err := gear.Starting(cat, cfg, leagueSeed, gl.Teams)
		if err != nil {
			return err
		}
		for _, p := range pieces {
			ev := gear.Event{Kind: gear.EventIssued, ToPlayer: p.Holder, ToTeam: p.TeamID, Source: gear.SourceStarting}
			if err := store.InsertGear(ctx, q, p.Piece, ev); err != nil {
				return fmt.Errorf("league: starting gear: %w", err)
			}
		}
		return nil
	}
}
