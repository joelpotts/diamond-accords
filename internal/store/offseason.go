package store

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
)

// The offseason's league state (E19.1): package-level functions on the
// caller's queries, so the Reveal (E19.6) does everything in one write
// transaction.

// LoadOffseasonLeague reads every team with a roster in rosterSeason (the
// league's current rosters and lineups, league.CurrentRosterSeason), and
// each player with current and generated attributes, pitches, and
// abilities with their meta. Teams are sorted by ID; FinalRank is left 0
// for the caller.
func LoadOffseasonLeague(ctx context.Context, q *db.Queries, rosterSeason string) (*offseason.League, error) {
	teams, err := q.ListTeams(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: offseason league: %w", err)
	}
	l := &offseason.League{Players: map[domain.PlayerID]*offseason.Player{}}
	ids := make([]string, 0, len(teams))
	for _, t := range teams {
		ids = append(ids, t.ID)
	}
	slices.Sort(ids)
	for _, id := range ids {
		roster, err := q.ListRoster(ctx, db.ListRosterParams{TeamID: id, SeasonID: rosterSeason})
		if err != nil {
			return nil, fmt.Errorf("store: offseason league: %w", err)
		}
		if len(roster) == 0 {
			continue // not in this league's rosters
		}
		t, players, err := loadTeam(ctx, q, domain.TeamID(id), rosterSeason)
		if err != nil {
			return nil, fmt.Errorf("store: offseason league: %w", err)
		}
		l.Teams = append(l.Teams, &offseason.Team{Team: t})
		for _, p := range players {
			gen, err := q.GetGeneratedAttributes(ctx, string(p.ID))
			if err != nil {
				return nil, fmt.Errorf("store: offseason league: player %s generated attributes: %w", p.ID, err)
			}
			op := &offseason.Player{Player: p, TeamID: t.ID}
			if err := json.Unmarshal([]byte(gen.Attrs), &op.Generated); err != nil {
				return nil, fmt.Errorf("store: offseason league: player %s generated attributes: %w", p.ID, err)
			}
			abs, err := q.ListPlayerAbilities(ctx, string(p.ID))
			if err != nil {
				return nil, fmt.Errorf("store: offseason league: player %s abilities: %w", p.ID, err)
			}
			for _, a := range abs {
				op.AbilityMeta = append(op.AbilityMeta, offseason.AbilityMeta{AcquiredSeason: int(a.AcquiredSeason), Source: a.Source})
			}
			l.Players[p.ID] = op
		}
	}
	return l, nil
}

// SaveOffseasonResult counts what SaveOffseasonLeague wrote.
type SaveOffseasonResult struct{ Players, AttributeVersions, Teams int }

// SaveOffseasonLeague writes what's dirty: for each dirty player the
// player row (bats, positions), one new attributes version (with visible
// ratings from w) when the attributes or visible ratings changed, pitches,
// and abilities with their meta; for each dirty team its lineup in
// rosterSeason (which the next season copies, E16.3). One attributes
// version per player per call, however many changes they had. Season N's
// own rosters and lineups are never touched, so old games stay as they
// were.
func SaveOffseasonLeague(ctx context.Context, q *db.Queries, l *offseason.League, rosterSeason string, w ratings.Weights) (SaveOffseasonResult, error) {
	var res SaveOffseasonResult
	for _, t := range l.Teams {
		for _, id := range t.Roster {
			p := l.Players[id]
			if p == nil || !p.Dirty {
				continue
			}
			_, versioned, err := savePlayerWith(ctx, q, p.Player, ratings.Derive(w, p.Player), p.AbilityMeta)
			if err != nil {
				return res, fmt.Errorf("store: save offseason player %s: %w", id, err)
			}
			res.Players++
			if versioned {
				res.AttributeVersions++
			}
		}
		if t.RosterChanged {
			// The Hopper (E22.1): new players, so the roster entries too.
			if err := saveRoster(ctx, q, t.Team, rosterSeason); err != nil {
				return res, fmt.Errorf("store: save offseason roster of %s: %w", t.ID, err)
			}
			res.Teams++
		} else if t.Dirty {
			if err := saveLineup(ctx, q, t.Team, rosterSeason); err != nil {
				return res, fmt.Errorf("store: save offseason lineup of %s: %w", t.ID, err)
			}
			res.Teams++
		}
	}
	return res, nil
}

// saveLineup writes a team's lineup for a season (its roster is unchanged:
// no item moves players between teams).
func saveLineup(ctx context.Context, q *db.Queries, t domain.Team, seasonID string) error {
	slots := make([]lineupSlot, len(t.Lineup))
	for i, s := range t.Lineup {
		slots[i] = lineupSlot{PlayerID: s.PlayerID, Position: s.Position}
	}
	js, err := json.Marshal(slots)
	if err != nil {
		return err
	}
	return q.UpsertLineup(ctx, db.UpsertLineupParams{TeamID: string(t.ID), SeasonID: seasonID, Slots: string(js)})
}

// InsertOffseasonChanges writes ledger rows for season's offseason; kinds
// and sources must be known (offseason.ChangeKinds, offseason.Sources).
func InsertOffseasonChanges(ctx context.Context, q *db.Queries, season string, changes []offseason.Change, revealedAt time.Time) error {
	at := revealedAt.UTC().Format(time.RFC3339)
	for _, c := range changes {
		if !c.Kind.Valid() {
			return fmt.Errorf("store: offseason change %d: unknown kind %q", c.Seq, c.Kind)
		}
		if !c.Source.Valid() {
			return fmt.Errorf("store: offseason change %d: unknown source %q", c.Seq, c.Source)
		}
		targets, err := json.Marshal(c.Targets)
		if err != nil {
			return err
		}
		before, err := json.Marshal(c.Before)
		if err != nil {
			return err
		}
		after, err := json.Marshal(c.After)
		if err != nil {
			return err
		}
		if err := q.InsertOffseasonChange(ctx, db.InsertOffseasonChangeParams{
			SeasonID: season, Seq: int64(c.Seq), RevealOrder: int64(c.RevealOrder), TeamID: string(c.TeamID),
			Source: string(c.Source), ItemID: nullable(c.ItemID), Kind: string(c.Kind), PlayerID: nullable(string(c.PlayerID)),
			OtherTeamID: nullable(string(c.OtherTeamID)), Targets: string(targets), Before: string(before), After: string(after),
			RevealedAt: at,
		}); err != nil {
			return fmt.Errorf("store: offseason change %d: %w", c.Seq, err)
		}
	}
	return nil
}

// OffseasonChanges reads a season's ledger in Reveal order (admin and the
// Reveal's own readers; public views serve deltas, never the values).
func OffseasonChanges(ctx context.Context, q *db.Queries, season string) ([]offseason.Change, error) {
	rows, err := q.ListOffseasonChangesBySeason(ctx, season)
	if err != nil {
		return nil, fmt.Errorf("store: offseason changes of %s: %w", season, err)
	}
	out := make([]offseason.Change, len(rows))
	for i, r := range rows {
		c := offseason.Change{Seq: int(r.Seq), RevealOrder: int(r.RevealOrder), Source: offseason.Source(r.Source),
			TeamID: domain.TeamID(r.TeamID), Kind: offseason.ChangeKind(r.Kind)}
		if r.ItemID != nil {
			c.ItemID = *r.ItemID
		}
		if r.PlayerID != nil {
			c.PlayerID = domain.PlayerID(*r.PlayerID)
		}
		if r.OtherTeamID != nil {
			c.OtherTeamID = domain.TeamID(*r.OtherTeamID)
		}
		for _, f := range []struct {
			raw string
			v   any
		}{{r.Targets, &c.Targets}, {r.Before, &c.Before}, {r.After, &c.After}} {
			if err := json.Unmarshal([]byte(f.raw), f.v); err != nil {
				return nil, fmt.Errorf("store: offseason change %d: %w", r.Seq, err)
			}
		}
		out[i] = c
	}
	return out, nil
}

// UpsertOffseasonItems writes the registry's items (name, description,
// kind, impl, version), so old ledger rows keep a name. Never the faction
// or origin.
func UpsertOffseasonItems(ctx context.Context, q *db.Queries, r *offseason.Registry) error {
	for _, id := range r.IDs() {
		it, _ := r.Get(id)
		m := it.Meta()
		if err := q.UpsertOffseasonItem(ctx, db.UpsertOffseasonItemParams{
			ID: id, Name: m.Name, Description: m.Description, Kind: string(m.Kind), Impl: r.Impl(id), Version: int64(m.Version),
		}); err != nil {
			return fmt.Errorf("store: offseason item %s: %w", id, err)
		}
	}
	return nil
}

// PitchPolished sums, by pitcher and pitch kind, the grade Pitch Polish
// (E19.4) added in every offseason so far: its +15 growth cap.
func PitchPolished(ctx context.Context, q *db.Queries) (map[domain.PlayerID]map[domain.PitchKind]int, error) {
	rows, err := q.ListPitchPolishChanges(ctx)
	if err != nil {
		return nil, fmt.Errorf("store: pitch polish history: %w", err)
	}
	out := map[domain.PlayerID]map[domain.PitchKind]int{}
	for _, r := range rows {
		var t offseason.Targets
		var before, after offseason.Snapshot
		for _, f := range []struct {
			raw string
			v   any
		}{{r.Targets, &t}, {r.Before, &before}, {r.After, &after}} {
			if err := json.Unmarshal([]byte(f.raw), f.v); err != nil {
				return nil, fmt.Errorf("store: pitch polish history: %w", err)
			}
		}
		var kind domain.PitchKind
		if err := kind.UnmarshalText([]byte(t.Pitch)); err != nil {
			return nil, fmt.Errorf("store: pitch polish history: %w", err)
		}
		grade := func(ps []domain.PitchType) int {
			for _, p := range ps {
				if p.Kind == kind {
					return p.Grade
				}
			}
			return 0
		}
		id := domain.PlayerID(deref(r.PlayerID))
		if out[id] == nil {
			out[id] = map[domain.PitchKind]int{}
		}
		out[id][kind] += grade(after.Pitches) - grade(before.Pitches)
	}
	return out, nil
}
