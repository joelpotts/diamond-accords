package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
)

// The Hopper's public views (E22.1), read back from the ledger's Hopper
// rows and hopper_pool. Never an attribute value, a faction, an origin or
// hopper.returnChance.

// HopperDeparture is a player who went into the pool in a reset.
type HopperDeparture struct {
	PlayerID string
	Order    int // batting order, 1-9
	Position string
}

// HopperArrival is who took a slot in a reset.
type HopperArrival struct {
	PlayerID         string
	Order            int
	Position         string
	FromHopper       bool    // a pool player came back
	LastTeam         TeamRef // FromHopper: the team they left
	LastSeasonNumber int     // FromHopper: the season their old team's Reveal sent them
}

// HopperResetView is one reset: the team, its crowns before, who left and
// who arrived, in batting order.
type HopperResetView struct {
	SeasonID     string
	SeasonNumber int
	Team         TeamRef
	CrownsBefore int
	Departed     []HopperDeparture
	Arrived      []HopperArrival
}

// hopperRow is a Hopper ledger row.
type hopperRow struct {
	seasonID      string
	seasonNumber  int
	teamID, kind  string
	playerID      string
	before, after map[string]any
}

func num(m map[string]any, k string) int {
	v, _ := m[k].(float64)
	return int(v)
}

func str(m map[string]any, k string) string {
	v, _ := m[k].(string)
	return v
}

func parseHopperRows(rows []db.ListHopperLedgerRow) ([]hopperRow, error) {
	out := make([]hopperRow, 0, len(rows))
	for _, r := range rows {
		h := hopperRow{seasonID: r.SeasonID, teamID: r.TeamID, kind: r.Kind, playerID: deref(r.PlayerID)}
		if r.SeasonNumber != nil {
			h.seasonNumber = int(*r.SeasonNumber)
		}
		var b, a offseason.Snapshot
		if err := json.Unmarshal([]byte(r.Before), &b); err != nil {
			return nil, fmt.Errorf("hopper row %s/%d: %w", r.SeasonID, r.Seq, err)
		}
		if err := json.Unmarshal([]byte(r.After), &a); err != nil {
			return nil, fmt.Errorf("hopper row %s/%d: %w", r.SeasonID, r.Seq, err)
		}
		h.before, h.after = b.Extra, a.Extra
		out = append(out, h)
	}
	return out, nil
}

// hopperResets groups Hopper rows into resets, oldest first.
func hopperResets(rows []hopperRow, teams map[string]TeamRef) []HopperResetView {
	var out []HopperResetView
	index := map[string]int{} // season/team -> out
	for _, r := range rows {
		key := r.seasonID + "/" + r.teamID
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			out = append(out, HopperResetView{SeasonID: r.seasonID, SeasonNumber: r.seasonNumber, Team: teams[r.teamID]})
		}
		v := &out[i]
		switch offseason.ChangeKind(r.kind) {
		case offseason.ChangeHopperReset:
			v.CrownsBefore = num(r.before, "crowns")
		case offseason.ChangeHopperOut:
			v.Departed = append(v.Departed, HopperDeparture{PlayerID: r.playerID, Order: num(r.before, "order"), Position: str(r.before, "position")})
		case offseason.ChangeHopperIn:
			a := HopperArrival{PlayerID: r.playerID, Order: num(r.after, "order"), Position: str(r.after, "position"), FromHopper: str(r.after, "source") == "pool"}
			if a.FromHopper {
				a.LastTeam, a.LastSeasonNumber = teams[str(r.after, "lastTeamId")], num(r.after, "lastSeasonNumber")
			}
			v.Arrived = append(v.Arrived, a)
		}
	}
	for i := range out {
		slices.SortStableFunc(out[i].Departed, func(a, b HopperDeparture) int { return cmp.Compare(a.Order, b.Order) })
		slices.SortStableFunc(out[i].Arrived, func(a, b HopperArrival) int { return cmp.Compare(a.Order, b.Order) })
	}
	return out
}

func loadHopperResets(ctx context.Context, q *db.Queries) ([]hopperRow, []HopperResetView, error) {
	rows, err := q.ListHopperLedger(ctx)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := parseHopperRows(rows)
	if err != nil {
		return nil, nil, err
	}
	teams, err := teamRefs(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	return parsed, hopperResets(parsed, teams), nil
}

// HopperPoolPlayer is a player waiting in the pool.
type HopperPoolPlayer struct {
	Player        PublicPlayer
	LastTeam      TeamRef
	EnteredSeason int
}

// HopperPage is GET /hopper: the pool (by entered season, then player ID)
// and every reset, newest first.
type HopperPage struct {
	Pool   []HopperPoolPlayer
	Resets []HopperResetView
}

// HopperPage reads the pool and the resets.
func (s *Store) HopperPage(ctx context.Context) (HopperPage, error) {
	var out HopperPage
	season, err := s.DefaultSeason(ctx)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return out, err
	}
	var pool []db.HopperPool
	err = s.readTx(ctx, func(q *db.Queries) error {
		var err error
		if pool, err = q.ListPool(ctx); err != nil {
			return err
		}
		teams, err := teamRefs(ctx, q)
		if err != nil {
			return err
		}
		_, resets, err := loadHopperResets(ctx, q)
		if err != nil {
			return err
		}
		slices.Reverse(resets)
		out.Resets = resets
		for _, r := range pool {
			out.Pool = append(out.Pool, HopperPoolPlayer{LastTeam: teams[r.LeftTeamID], EnteredSeason: int(r.EnteredSeason), Player: PublicPlayer{ID: r.PlayerID}})
		}
		return nil
	})
	if err != nil {
		return HopperPage{}, fmt.Errorf("store: hopper: %w", err)
	}
	for i := range out.Pool {
		p, err := s.Player(ctx, out.Pool[i].Player.ID, season)
		if err != nil {
			return HopperPage{}, err
		}
		out.Pool[i].Player = p
	}
	slices.SortStableFunc(out.Pool, func(a, b HopperPoolPlayer) int {
		return cmp.Or(cmp.Compare(a.EnteredSeason, b.EnteredSeason), cmp.Compare(a.Player.ID, b.Player.ID))
	})
	return out, nil
}

// HopperEvent is one of a player's trips: entered the pool (the team they
// left) or returned from it (the team they joined).
type HopperEvent struct {
	SeasonNumber int
	Kind         string // entered, returned
	Team         TeamRef
}

// PlayerHopper is a player's Hopper history, or nil for one never in the
// pool.
type PlayerHopper struct {
	InPool bool
	Events []HopperEvent // oldest first
}

// PlayerHopper reads a player's Hopper history from the ledger.
func (s *Store) PlayerHopper(ctx context.Context, player string) (*PlayerHopper, error) {
	var out *PlayerHopper
	err := s.readTx(ctx, func(q *db.Queries) error {
		rows, _, err := loadHopperResets(ctx, q)
		if err != nil {
			return err
		}
		teams, err := teamRefs(ctx, q)
		if err != nil {
			return err
		}
		var evs []HopperEvent
		for _, r := range rows {
			if r.playerID != player {
				continue
			}
			switch {
			case r.kind == string(offseason.ChangeHopperOut):
				evs = append(evs, HopperEvent{SeasonNumber: r.seasonNumber, Kind: "entered", Team: teams[r.teamID]})
			case r.kind == string(offseason.ChangeHopperIn) && str(r.after, "source") == "pool":
				evs = append(evs, HopperEvent{SeasonNumber: r.seasonNumber, Kind: "returned", Team: teams[r.teamID]})
			}
		}
		if len(evs) == 0 {
			return nil
		}
		pool, err := q.ListPool(ctx)
		if err != nil {
			return err
		}
		out = &PlayerHopper{Events: evs, InPool: slices.ContainsFunc(pool, func(p db.HopperPool) bool { return p.PlayerID == player })}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: hopper of %s: %w", player, err)
	}
	return out, nil
}
