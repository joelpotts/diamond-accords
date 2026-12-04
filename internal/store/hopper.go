package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/league/hopper"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
)

// The Great Hopper's storage (E22.1): package-level functions on the
// caller's queries, so the reset is part of the Reveal's transaction.

// LoadHopperPool reads the pool: each player as they left (current
// attributes, pitches, abilities with their meta, generated attributes),
// with the team they left, their position then and the season they
// entered. Ordered by player ID.
func LoadHopperPool(ctx context.Context, q *db.Queries) ([]hopper.PoolEntry, error) {
	rows, err := q.ListPool(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: hopper pool: %w", err)
	}
	out := make([]hopper.PoolEntry, 0, len(rows))
	for _, r := range rows {
		row, err := q.GetPlayer(ctx, r.PlayerID)
		if err != nil {
			return nil, fmt.Errorf("store: hopper pool: player %s: %w", r.PlayerID, err)
		}
		p, err := loadPlayer(ctx, q, row)
		if err != nil {
			return nil, fmt.Errorf("store: hopper pool: %w", err)
		}
		var pos domain.Position
		if err := pos.UnmarshalText([]byte(r.Position)); err != nil {
			return nil, fmt.Errorf("store: hopper pool: player %s position %q: %w", r.PlayerID, r.Position, err)
		}
		e := hopper.PoolEntry{Player: p, LeftTeamID: domain.TeamID(r.LeftTeamID), Position: pos, EnteredSeason: int(r.EnteredSeason)}
		gen, err := q.GetGeneratedAttributes(ctx, r.PlayerID)
		if err != nil {
			return nil, fmt.Errorf("store: hopper pool: player %s generated attributes: %w", r.PlayerID, err)
		}
		if err := json.Unmarshal([]byte(gen.Attrs), &e.Generated); err != nil {
			return nil, fmt.Errorf("store: hopper pool: player %s generated attributes: %w", r.PlayerID, err)
		}
		abs, err := q.ListPlayerAbilities(ctx, r.PlayerID)
		if err != nil {
			return nil, fmt.Errorf("store: hopper pool: player %s abilities: %w", r.PlayerID, err)
		}
		for _, a := range abs {
			e.AbilityMeta = append(e.AbilityMeta, offseason.AbilityMeta{AcquiredSeason: int(a.AcquiredSeason), Source: a.Source})
		}
		out = append(out, e)
	}
	return out, nil
}

// TeamCrowns is every team's crowns now.
func TeamCrowns(ctx context.Context, q *db.Queries) (map[domain.TeamID]int, error) {
	rows, err := q.ListTeamCrowns(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: crowns: %w", err)
	}
	out := make(map[domain.TeamID]int, len(rows))
	for _, r := range rows {
		out[domain.TeamID(r.ID)] = int(r.Crowns)
	}
	return out, nil
}

// HopperCalls reports whether a team has the crowns that send it into the
// Hopper at the next Reveal (the Audit's HopperCalls, E18.4).
func HopperCalls(ctx context.Context, q *db.Queries, team domain.TeamID) (bool, error) {
	n, err := q.GetTeamCrowns(ctx, string(team))
	if err != nil {
		return false, fmt.Errorf("store: crowns of %s: %w", team, err)
	}
	return n >= hopper.Crowns, nil
}

// hopperExtra reads one key of a change snapshot's extra.
func hopperExtra(s offseason.Snapshot, key string) string {
	v, _ := s.Extra[key].(string)
	return v
}

// SaveHopper writes what the Reveal's Hopper rows say, after the league
// and the ledger: each departing player (hopper_out) enters hopper_pool
// with the team they left, their position and season; each returning
// arrival (hopper_in, source pool) leaves it; each reset team's crowns go
// back to 0. All-time titles are untouched. No Hopper rows: nothing.
func SaveHopper(ctx context.Context, q *db.Queries, season int, at time.Time, changes []offseason.Change) error {
	for _, c := range changes {
		switch c.Kind {
		case offseason.ChangeHopperOut:
			err := q.InsertPoolPlayer(ctx, db.InsertPoolPlayerParams{PlayerID: string(c.PlayerID), LeftTeamID: string(c.TeamID),
				Position: hopperExtra(c.Before, "position"), EnteredSeason: int64(season), EnteredAt: at.UTC().Format(time.RFC3339)})
			if err != nil {
				return fmt.Errorf("store: hopper: %s enters the pool: %w", c.PlayerID, err)
			}
		case offseason.ChangeHopperIn:
			if hopperExtra(c.After, "source") != "pool" {
				continue
			}
			if err := one(q.DeletePoolPlayer(ctx, string(c.PlayerID))); err != nil {
				return fmt.Errorf("store: hopper: %s leaves the pool: %w", c.PlayerID, err)
			}
		case offseason.ChangeHopperReset:
			if err := one(q.ResetCrowns(ctx, string(c.TeamID))); err != nil {
				return fmt.Errorf("store: hopper: crowns of %s: %w", c.TeamID, err)
			}
		}
	}
	return nil
}

// hopperHistory is the latest reset's players with the abilities they
// hold now (offseason.HopperHistory, for E19.3's Heirloom).
type hopperHistory struct{ players []offseason.HopperPlayer }

func (h hopperHistory) LastReset() ([]offseason.HopperPlayer, bool) {
	return h.players, len(h.players) > 0
}

// LoadHopperHistory reads the latest reset from the ledger (its hopper_out
// rows) and each of those players' abilities now; nil before the first
// reset.
func LoadHopperHistory(ctx context.Context, q *db.Queries) (offseason.HopperHistory, error) {
	rows, err := q.ListHopperLedger(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: hopper history: %w", err)
	}
	lastSeason := ""
	var ids []string
	for _, r := range rows {
		if r.Kind != string(offseason.ChangeHopperOut) || r.PlayerID == nil {
			continue
		}
		if r.SeasonID != lastSeason {
			lastSeason, ids = r.SeasonID, nil
		}
		ids = append(ids, *r.PlayerID)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var h hopperHistory
	for _, id := range ids {
		abs, err := q.ListPlayerAbilities(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("store: hopper history: %s: %w", id, err)
		}
		hp := offseason.HopperPlayer{ID: domain.PlayerID(id)}
		for _, a := range abs {
			ref := domain.AbilityRef{ID: a.AbilityID}
			if err := json.Unmarshal([]byte(a.Params), &ref.Params); err != nil {
				return nil, fmt.Errorf("store: hopper history: %s ability %s params: %w", id, a.AbilityID, err)
			}
			hp.Abilities = append(hp.Abilities, ref)
		}
		h.players = append(h.players, hp)
	}
	return h, nil
}
