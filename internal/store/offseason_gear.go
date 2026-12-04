package store

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"baseball-sim/internal/gear"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
)

// LoadOffseasonGear loads the league's gear for an offseason (E20.2):
// every piece not melted, held or in the Lost & Found, and each type's
// next number. The Audit and the Reveal both load it, so an item the
// Audit offers is one the Reveal can apply.
func LoadOffseasonGear(ctx context.Context, q *db.Queries, cat *gear.Catalog, w gear.Weights) (*offseason.GearState, error) {
	g := &offseason.GearState{Catalog: cat, Weights: w, Pieces: map[string]*gear.Piece{}, Next: map[string]int{}}
	rows, err := q.ListActiveGear(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: offseason gear: %w", err)
	}
	for _, r := range rows {
		p, err := pieceFromRow(r)
		if err != nil {
			return nil, fmt.Errorf("store: offseason gear: %w", err)
		}
		g.Pieces[p.Serial] = &p
	}
	nums, err := q.ListGearMaxNumbers(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: offseason gear: %w", err)
	}
	for _, n := range nums {
		g.Next[n.TypeID] = int(n.MaxNumber) + 1
	}
	return g, nil
}

// SaveOffseasonGear writes what the Reveal did to the gear: new pieces
// inserted, changed ones updated, and every logged event appended with
// change_id set to its ledger row's seq. The log and the ChangeGear rows
// in changes must match one to one, in order (the Context helpers make
// one per event); a mismatch is an error and the Reveal rolls back.
//
// Moves are written in three steps because UNIQUE (holder_player_id,
// slot) is checked per statement: every touched piece's holder is cleared
// first (NULLs never collide), then each gets its final row.
func SaveOffseasonGear(ctx context.Context, q *db.Queries, g *offseason.GearState, changes []offseason.Change) error {
	if g == nil {
		return nil
	}
	var gearChanges []offseason.Change
	for _, c := range changes {
		if c.Kind == offseason.ChangeGear {
			gearChanges = append(gearChanges, c)
		}
	}
	if len(gearChanges) != len(g.Log) {
		return fmt.Errorf("store: save gear: %d gear changes, %d logged events", len(gearChanges), len(g.Log))
	}
	var touched []string
	for i, l := range g.Log {
		if t := gearChanges[i].Targets.Gear; len(t) == 0 || t[0] != l.Serial {
			return fmt.Errorf("store: save gear: change %d names %v, event %d is for %s", gearChanges[i].Seq, t, i+1, l.Serial)
		}
		if !slices.Contains(touched, l.Serial) {
			touched = append(touched, l.Serial)
		}
	}
	for _, s := range touched {
		p := g.Pieces[s]
		if p == nil {
			return fmt.Errorf("store: save gear: logged piece %s is missing", s)
		}
		if slices.Contains(g.Fresh, s) {
			bonuses, err := json.Marshal(p.Bonuses)
			if err != nil {
				return err
			}
			if err := q.InsertGear(ctx, db.InsertGearParams{
				Serial: p.Serial, TypeID: p.TypeID, Number: int64(p.Number), Name: p.Name, Slot: string(p.Slot), Rarity: string(p.Rarity),
				Bonuses: string(bonuses), AcquiredSeason: int64(p.AcquiredSeason), Source: p.Source, CreatedSeason: int64(p.CreatedSeason),
			}); err != nil {
				return fmt.Errorf("store: save gear: insert %s: %w", s, err)
			}
			continue
		}
		if err := q.ClearGearHolder(ctx, s); err != nil {
			return fmt.Errorf("store: save gear: %s: %w", s, err)
		}
	}
	for _, s := range touched {
		p := g.Pieces[s]
		bonuses, err := json.Marshal(p.Bonuses)
		if err != nil {
			return err
		}
		if err := q.UpdateGear(ctx, db.UpdateGearParams{
			Name: p.Name, Rarity: string(p.Rarity), Bonuses: string(bonuses), AbilityID: nullable(p.Ability),
			HolderPlayerID: nullable(string(p.Holder)), MadeForPlayerID: nullable(string(p.MadeFor)),
			AcquiredSeason: int64(p.AcquiredSeason), Source: p.Source, RetiredInto: nullable(p.RetiredInto), Serial: s,
		}); err != nil {
			return fmt.Errorf("store: save gear: update %s: %w", s, err)
		}
	}
	for i, l := range g.Log {
		ev := l.Event
		seq := int64(gearChanges[i].Seq)
		ev.ChangeID = &seq
		if err := insertGearEvent(ctx, q, l.Serial, ev); err != nil {
			return err
		}
	}
	return nil
}
