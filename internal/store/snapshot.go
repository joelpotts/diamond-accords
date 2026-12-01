package store

import (
	"context"
	"encoding/json"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/store/db"
)

// rosterSnapshot is what a numbered season's roster entry pins about a
// player beyond their attributes version (E16.3): everything an offseason
// item can change that isn't versioned. Names aren't in it: nothing renames
// a player. Gear joins it in E20.1. The JSON forms are the domain types'
// (the same ones games' setup snapshots use), so encoding is deterministic.
type rosterSnapshot struct {
	Bats      domain.Hand             `json:"bats"`
	Throws    domain.Hand             `json:"throws"`
	Positions []domain.PositionRating `json:"positions"`
	Traits    domain.Traits           `json:"traits"`
	Pitches   []domain.PitchType      `json:"pitches"`
	Abilities []domain.AbilityRef     `json:"abilities"`
}

// SnapshotRoster copies a team's roster from season from into season to,
// pinning each player's newest attributes version and a snapshot of the
// rest as they are now (E16.3). It runs in the caller's write transaction
// and returns how many entries it wrote.
func SnapshotRoster(ctx context.Context, q *db.Queries, teamID, from, to string) (int, error) {
	entries, err := q.ListRosterEntries(ctx, db.ListRosterEntriesParams{TeamID: teamID, SeasonID: from})
	if err != nil {
		return 0, fmt.Errorf("store: snapshot roster of %s: %w", teamID, err)
	}
	for _, e := range entries {
		row, err := q.GetPlayer(ctx, e.PlayerID)
		if err != nil {
			return 0, fmt.Errorf("store: snapshot player %s: %w", e.PlayerID, err)
		}
		p, err := loadPlayer(ctx, q, row)
		if err != nil {
			return 0, fmt.Errorf("store: snapshot: %w", err)
		}
		cur, err := q.GetCurrentAttributes(ctx, e.PlayerID)
		if err != nil {
			return 0, fmt.Errorf("store: snapshot player %s attributes: %w", e.PlayerID, err)
		}
		js, err := json.Marshal(rosterSnapshot{Bats: p.Bats, Throws: p.Throws, Positions: p.Positions, Traits: p.Traits, Pitches: p.Pitches, Abilities: p.Abilities})
		if err != nil {
			return 0, err
		}
		snap, version := string(js), cur.Version
		err = q.InsertRosterSnapshot(ctx, db.InsertRosterSnapshotParams{
			TeamID: teamID, PlayerID: e.PlayerID, SeasonID: to, Slot: e.Slot, AttributesVersion: &version, Snapshot: &snap,
		})
		if err != nil {
			return 0, fmt.Errorf("store: snapshot player %s: %w", e.PlayerID, err)
		}
	}
	return len(entries), nil
}

// applySnapshot replaces p's live, unversioned fields and attributes with
// what the season's roster entry pinned. Entries without a snapshot (the
// exhibition season, random-league seasons) leave p as loaded.
func applySnapshot(ctx context.Context, q *db.Queries, p *domain.Player, e db.ListRosterEntriesRow) error {
	if e.Snapshot == nil || e.AttributesVersion == nil {
		return nil
	}
	var s rosterSnapshot
	if err := json.Unmarshal([]byte(*e.Snapshot), &s); err != nil {
		return fmt.Errorf("player %s snapshot: %w", p.ID, err)
	}
	p.Bats, p.Throws, p.Positions, p.Traits, p.Pitches, p.Abilities = s.Bats, s.Throws, s.Positions, s.Traits, s.Pitches, s.Abilities
	v, err := q.GetAttributesVersion(ctx, db.GetAttributesVersionParams{PlayerID: string(p.ID), Version: *e.AttributesVersion})
	if err != nil {
		return fmt.Errorf("player %s attributes v%d: %w", p.ID, *e.AttributesVersion, err)
	}
	p.Attrs = domain.Attributes{}
	if err := json.Unmarshal([]byte(v.Attrs), &p.Attrs); err != nil {
		return fmt.Errorf("player %s attributes v%d: %w", p.ID, *e.AttributesVersion, err)
	}
	return nil
}
