package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/store/db"
)

// GearView is a piece as the public pages show it (E20.3): the piece, its
// type's public text, its ability's catalog entry, the players and team
// around it, and its history with names. Never a faction, an origin or an
// attribute value.
type GearView struct {
	gear.Piece
	TypeName, Description string
	Ability               *AbilityInfo // a Prototype's; nil otherwise
	Holder, MadeFor       *PlayerName  // nil: the Lost & Found / made for nobody
	HolderTeam            *TeamRef     // the team the holder got it on
	RetiredIntoName       string       // the kept piece's name, when melted
	History               []GearEventView
}

// GearEventView is one gear event with the names it refers to.
type GearEventView struct {
	gear.Event
	FromPlayer, ToPlayer *PlayerName
	FromTeam, ToTeam     *TeamRef
}

// PlayerGearViews is the pieces a player holds, slot order (bat, glove,
// kit).
func (s *Store) PlayerGearViews(ctx context.Context, player string) ([]GearView, error) {
	var out []GearView
	err := s.readTx(ctx, func(q *db.Queries) error {
		rows, err := q.ListGearByHolders(ctx, []*string{&player})
		if err != nil {
			return err
		}
		out, err = gearViews(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("store: gear of %s: %w", player, err)
	}
	slices.SortStableFunc(out, func(a, b GearView) int {
		return slices.Index(gear.Slots, a.Slot) - slices.Index(gear.Slots, b.Slot)
	})
	return out, nil
}

// GearView is one piece, melted or not; ErrNotFound for an unknown serial.
func (s *Store) GearView(ctx context.Context, serial string) (GearView, error) {
	var out GearView
	err := s.readTx(ctx, func(q *db.Queries) error {
		row, err := q.GetGear(ctx, serial)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: gear %s", ErrNotFound, serial)
		}
		if err != nil {
			return err
		}
		vs, err := gearViews(ctx, q, []db.Gear{row})
		if err != nil {
			return err
		}
		out = vs[0]
		if out.RetiredInto != "" {
			kept, err := q.GetGear(ctx, out.RetiredInto)
			if err != nil {
				return err
			}
			out.RetiredIntoName = kept.Name
		}
		return nil
	})
	if err != nil {
		return GearView{}, fmt.Errorf("store: gear: %w", err)
	}
	return out, nil
}

// LostAndFoundViews is a page of the Lost & Found by serial, and its size.
func (s *Store) LostAndFoundViews(ctx context.Context, limit, offset int) ([]GearView, int, error) {
	var out []GearView
	var total int64
	err := s.readTx(ctx, func(q *db.Queries) error {
		var err error
		if total, err = q.CountLostAndFound(ctx); err != nil {
			return err
		}
		rows, err := q.ListLostAndFoundPage(ctx, db.ListLostAndFoundPageParams{Limit: int64(limit), Offset: int64(offset)})
		if err != nil {
			return err
		}
		out, err = gearViews(ctx, q, rows)
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("store: lost and found: %w", err)
	}
	return out, int(total), nil
}

// gearViews fills the views of rows (in their order) in a few queries.
func gearViews(ctx context.Context, q *db.Queries, rows []db.Gear) ([]GearView, error) {
	out := make([]GearView, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	types, err := q.ListGearTypes(ctx)
	if err != nil {
		return nil, err
	}
	typeText := map[string][2]string{}
	for _, t := range types {
		typeText[t.ID] = [2]string{t.Name, t.Description}
	}
	teams, err := teamRefs(ctx, q)
	if err != nil {
		return nil, err
	}
	var serials, abilityIDs []string
	players := map[string]bool{}
	for _, r := range rows {
		serials = append(serials, r.Serial)
		if r.AbilityID != nil {
			abilityIDs = append(abilityIDs, *r.AbilityID)
		}
		for _, p := range []*string{r.HolderPlayerID, r.MadeForPlayerID} {
			if p != nil {
				players[*p] = true
			}
		}
	}
	events, err := q.ListGearEventsBySerials(ctx, serials)
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		for _, p := range []*string{e.FromPlayerID, e.ToPlayerID} {
			if p != nil {
				players[*p] = true
			}
		}
	}
	ids := make([]string, 0, len(players))
	for id := range players {
		ids = append(ids, id)
	}
	names := map[string]PlayerName{}
	if len(ids) > 0 {
		ns, err := q.ListPlayerNames(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, n := range ns {
			names[n.ID] = PlayerName{ID: n.ID, FirstName: n.FirstName, LastName: n.LastName, Nickname: deref(n.Nickname)}
		}
	}
	abilities := map[string]AbilityInfo{}
	if len(abilityIDs) > 0 {
		as, err := q.ListAbilitiesByIDs(ctx, abilityIDs)
		if err != nil {
			return nil, err
		}
		for _, a := range as {
			var d struct{ Polarity, Owner string }
			_ = json.Unmarshal([]byte(a.Definition), &d) // code abilities have no polarity: positive
			if d.Polarity == "" {
				d.Polarity = "positive"
			}
			abilities[a.ID] = AbilityInfo{ID: a.ID, Name: a.Name, Description: a.Description, Polarity: d.Polarity, Owner: d.Owner}
		}
	}
	name := func(p *string) *PlayerName {
		if p == nil {
			return nil
		}
		n, ok := names[*p]
		if !ok {
			n = PlayerName{ID: *p}
		}
		return &n
	}
	team := func(t *string) *TeamRef {
		if t == nil {
			return nil
		}
		ref, ok := teams[*t]
		if !ok {
			return nil
		}
		return &ref
	}
	history := map[string][]GearEventView{}
	for _, e := range events {
		history[e.Serial] = append(history[e.Serial], GearEventView{
			Event: gear.Event{Seq: int(e.Seq), SeasonNumber: int(e.SeasonNumber), Kind: e.Kind,
				FromPlayer: domain.PlayerID(deref(e.FromPlayerID)), ToPlayer: domain.PlayerID(deref(e.ToPlayerID)),
				FromTeam: domain.TeamID(deref(e.FromTeamID)), ToTeam: domain.TeamID(deref(e.ToTeamID)),
				Source: e.Source, ChangeID: e.ChangeID},
			FromPlayer: name(e.FromPlayerID), ToPlayer: name(e.ToPlayerID), FromTeam: team(e.FromTeamID), ToTeam: team(e.ToTeamID),
		})
	}
	for _, r := range rows {
		p, err := pieceFromRow(r)
		if err != nil {
			return nil, err
		}
		v := GearView{Piece: p, TypeName: typeText[p.TypeID][0], Description: typeText[p.TypeID][1],
			Holder: name(r.HolderPlayerID), MadeFor: name(r.MadeForPlayerID), History: history[p.Serial]}
		if a, ok := abilities[p.Ability]; ok {
			v.Ability = &a
		}
		if v.Holder != nil {
			// The team of the last event that brought it to its holder:
			// players never change teams.
			for i := len(v.History) - 1; i >= 0; i-- {
				if string(v.History[i].Event.ToPlayer) == string(p.Holder) {
					v.HolderTeam = v.History[i].ToTeam
					break
				}
			}
		}
		out = append(out, v)
	}
	return out, nil
}
