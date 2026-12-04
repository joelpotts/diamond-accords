package gear

import (
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/rng"
)

// StartStream is the starting-gear draw's own stream of the league seed.
const StartStream = "gear:start"

// NewPiece is a piece to insert and the team its holder plays for.
type NewPiece struct {
	Piece
	TeamID domain.TeamID
}

// Starting is the new persistent league's starting gear (E16.2's hook
// point): for each team in league-file order, for each lineup slot in
// order, one r.Float64(); below the rate, the player gets one Standard
// piece of a type they can be handed (by ID, one r.IntN). Every player gets
// at most one piece, so slots never collide; numbers per type follow this
// order. The pieces are acquired and created in season 0, source
// "starting".
func Starting(cat *Catalog, cfg Config, leagueSeed uint64, teams []domain.Team) ([]NewPiece, error) {
	r := rng.New(leagueSeed).Stream(StartStream)
	numbers := map[string]int{}
	var out []NewPiece
	for _, t := range teams {
		for _, slot := range t.Lineup {
			if r.Float64() >= cfg.StartingGear.Rate {
				continue
			}
			pitcher := slot.Position == domain.PosP
			var ids []string
			for _, id := range cat.IDs() {
				if ty := cat.types[id]; ty.Rarity == Standard && ty.HandedTo(pitcher, slot.Position) {
					ids = append(ids, id)
				}
			}
			if len(ids) == 0 {
				return nil, fmt.Errorf("gear: starting: no standard type for %s at %s", slot.PlayerID, slot.Position)
			}
			id := ids[r.IntN(len(ids))]
			numbers[id]++
			p, err := Make(cat, id, Standard, domain.Player{ID: slot.PlayerID}, numbers[id], r)
			if err != nil {
				return nil, err
			}
			p.Source = SourceStarting
			out = append(out, NewPiece{Piece: p, TeamID: t.ID})
		}
	}
	return out, nil
}
