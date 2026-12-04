package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/store/db"
)

// UpsertGearTypes writes the gear catalog's types (E20.1): name,
// description, slot, native rarity and the canonical definition, never
// the faction or origin. The server and cmd/seed run it at start, since a
// Reveal can make a piece of any type long after seeding.
func (s *Store) UpsertGearTypes(ctx context.Context, types []gear.Type) error {
	return s.WriteTx(ctx, func(q *db.Queries) error {
		for _, t := range types {
			def, err := t.Definition()
			if err != nil {
				return err
			}
			if err := q.UpsertGearType(ctx, db.UpsertGearTypeParams{
				ID: t.ID, Name: t.Name, Description: t.Description, Slot: string(t.Slot), Rarity: string(t.Rarity), Definition: string(def),
			}); err != nil {
				return fmt.Errorf("store: gear type %s: %w", t.ID, err)
			}
		}
		return nil
	})
}

// PlayerGear is the pieces each of the players holds (retired pieces
// left out), in slot order: bat, glove, kit. Players without gear aren't
// in the map.
func (s *Store) PlayerGear(ctx context.Context, ids []domain.PlayerID) (map[domain.PlayerID][]gear.Piece, error) {
	out := map[domain.PlayerID][]gear.Piece{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]*string, len(ids))
	for i, id := range ids {
		v := string(id)
		args[i] = &v
	}
	err := s.readTx(ctx, func(q *db.Queries) error {
		rows, err := q.ListGearByHolders(ctx, args)
		if err != nil {
			return err
		}
		for _, r := range rows {
			p, err := pieceFromRow(r)
			if err != nil {
				return err
			}
			out[p.Holder] = append(out[p.Holder], p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: player gear: %w", err)
	}
	for _, ps := range out {
		gear.SortPieces(ps)
	}
	return out, nil
}

// LostAndFound is the league's pieces without a holder (and not melted),
// by serial.
func (s *Store) LostAndFound(ctx context.Context) ([]gear.Piece, error) {
	var out []gear.Piece
	err := s.readTx(ctx, func(q *db.Queries) error {
		rows, err := q.ListLostAndFound(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			p, err := pieceFromRow(r)
			if err != nil {
				return err
			}
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: lost and found: %w", err)
	}
	return out, nil
}

// GearBySerial is one piece; ErrNotFound if there's none.
func (s *Store) GearBySerial(ctx context.Context, serial string) (gear.Piece, error) {
	var p gear.Piece
	err := s.readTx(ctx, func(q *db.Queries) error {
		r, err := q.GetGear(ctx, serial)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		p, err = pieceFromRow(r)
		return err
	})
	if err != nil {
		return gear.Piece{}, fmt.Errorf("store: gear %s: %w", serial, err)
	}
	return p, nil
}

// GearEvents is a piece's history, oldest first.
func (s *Store) GearEvents(ctx context.Context, serial string) ([]gear.Event, error) {
	var out []gear.Event
	err := s.readTx(ctx, func(q *db.Queries) error {
		rows, err := q.ListGearEvents(ctx, serial)
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, gear.Event{
				Seq: int(r.Seq), SeasonNumber: int(r.SeasonNumber), Kind: r.Kind,
				FromPlayer: domain.PlayerID(deref(r.FromPlayerID)), ToPlayer: domain.PlayerID(deref(r.ToPlayerID)),
				FromTeam: domain.TeamID(deref(r.FromTeamID)), ToTeam: domain.TeamID(deref(r.ToTeamID)),
				Source: r.Source, ChangeID: r.ChangeID,
			})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: gear %s events: %w", serial, err)
	}
	return out, nil
}

// InsertGear stores a new piece and its first event, inside the caller's
// write transaction (q from WriteTx or FileSeedRequest.After). The event's
// Seq is set by the database.
func InsertGear(ctx context.Context, q *db.Queries, p gear.Piece, ev gear.Event) error {
	bonuses, err := json.Marshal(p.Bonuses)
	if err != nil {
		return err
	}
	if err := q.InsertGear(ctx, db.InsertGearParams{
		Serial: p.Serial, TypeID: p.TypeID, Number: int64(p.Number), Name: p.Name, Slot: string(p.Slot), Rarity: string(p.Rarity),
		Bonuses: string(bonuses), AbilityID: nullable(p.Ability), HolderPlayerID: nullable(string(p.Holder)),
		MadeForPlayerID: nullable(string(p.MadeFor)), AcquiredSeason: int64(p.AcquiredSeason), Source: p.Source,
		RetiredInto: nullable(p.RetiredInto), CreatedSeason: int64(p.CreatedSeason),
	}); err != nil {
		return fmt.Errorf("store: gear %s: %w", p.Serial, err)
	}
	return insertGearEvent(ctx, q, p.Serial, ev)
}

func insertGearEvent(ctx context.Context, q *db.Queries, serial string, ev gear.Event) error {
	if err := q.InsertGearEvent(ctx, db.InsertGearEventParams{
		Serial: serial, SeasonNumber: int64(ev.SeasonNumber), Kind: ev.Kind,
		FromPlayerID: nullable(string(ev.FromPlayer)), ToPlayerID: nullable(string(ev.ToPlayer)),
		FromTeamID: nullable(string(ev.FromTeam)), ToTeamID: nullable(string(ev.ToTeam)),
		Source: ev.Source, ChangeID: ev.ChangeID,
	}); err != nil {
		return fmt.Errorf("store: gear %s event: %w", serial, err)
	}
	return nil
}

func pieceFromRow(r db.Gear) (gear.Piece, error) {
	p := gear.Piece{
		Serial: r.Serial, TypeID: r.TypeID, Number: int(r.Number), Name: r.Name, Slot: gear.Slot(r.Slot), Rarity: gear.Rarity(r.Rarity),
		Ability: deref(r.AbilityID), Holder: domain.PlayerID(deref(r.HolderPlayerID)), MadeFor: domain.PlayerID(deref(r.MadeForPlayerID)),
		AcquiredSeason: int(r.AcquiredSeason), Source: r.Source, RetiredInto: deref(r.RetiredInto), CreatedSeason: int(r.CreatedSeason),
	}
	if err := json.Unmarshal([]byte(r.Bonuses), &p.Bonuses); err != nil {
		return gear.Piece{}, fmt.Errorf("gear %s bonuses: %w", r.Serial, err)
	}
	return p, nil
}

// NextGearNumber is the number the next piece of a type gets, inside the
// caller's write transaction: one past the highest so far, from 1.
func NextGearNumber(ctx context.Context, q *db.Queries, typeID string) (int, error) {
	n, err := q.NextGearNumber(ctx, typeID)
	if err != nil {
		return 0, fmt.Errorf("store: next gear number %s: %w", typeID, err)
	}
	return int(n), nil
}
