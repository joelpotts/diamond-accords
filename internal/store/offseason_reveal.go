package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/teamabilities"
)

// IsRevealed reports whether season's Reveal has run (E19.6).
func IsRevealed(ctx context.Context, q *db.Queries, season string) (bool, error) {
	_, err := q.GetOffseasonReveal(ctx, season)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("store: reveal of %s: %w", season, err)
	}
	return true, nil
}

// RevealCandidates reads Saturday's candidates (E18.4) for the Reveal, one
// entry per team in l (none for a team the Audit gave none: a Hoppered
// one), slot order, with their preview targets.
func RevealCandidates(ctx context.Context, q *db.Queries, season string, l *offseason.League) ([]offseason.TeamCandidates, error) {
	rows, err := q.ListOffseasonCandidatesForReveal(ctx, season)
	if err != nil {
		return nil, fmt.Errorf("store: candidates of %s: %w", season, err)
	}
	byTeam := map[string][]offseason.Candidate{}
	for _, r := range rows {
		c := offseason.Candidate{Slot: int(r.Slot), ItemID: r.ItemID}
		if err := json.Unmarshal([]byte(r.Targets), &c.Targets); err != nil {
			return nil, fmt.Errorf("store: candidate %s of %s: %w", r.ItemID, r.TeamID, err)
		}
		byTeam[r.TeamID] = append(byTeam[r.TeamID], c)
	}
	out := make([]offseason.TeamCandidates, 0, len(l.Teams))
	for _, t := range l.Teams {
		out = append(out, offseason.TeamCandidates{TeamID: t.ID, Candidates: byTeam[string(t.ID)]})
	}
	return out, nil
}

// SaveReveal writes a Reveal on the caller's transaction: the reveal row
// (which publishes it), one draw row per team, then the ledger.
func SaveReveal(ctx context.Context, q *db.Queries, season string, res offseason.RevealResult, revealedAt time.Time, itemsVersion string) error {
	wrap := func(err error) error { return fmt.Errorf("store: save reveal of %s: %w", season, err) }
	if err := q.InsertOffseasonReveal(ctx, db.InsertOffseasonRevealParams{
		SeasonID: season, RevealedAt: revealedAt.UTC().Format(time.RFC3339), ItemsVersion: itemsVersion,
	}); err != nil {
		return wrap(err)
	}
	for _, d := range res.Draws {
		p := db.InsertOffseasonDrawParams{SeasonID: season, TeamID: string(d.TeamID), RevealOrder: int64(d.RevealOrder),
			FinalRank: int64(d.FinalRank), ItemID: nullable(d.ItemID), AppliedItemID: nullable(d.AppliedID), Hoppered: b2i(d.Hoppered)}
		if d.Slot > 0 {
			slot := int64(d.Slot)
			p.Slot = &slot
		}
		if err := q.InsertOffseasonDraw(ctx, p); err != nil {
			return wrap(fmt.Errorf("draw of %s: %w", d.TeamID, err))
		}
	}
	if err := InsertOffseasonChanges(ctx, q, season, res.Changes, revealedAt); err != nil {
		return wrap(err)
	}
	return nil
}

// RevealView is a season's published Reveal, for the API (E19.6). Ledger
// rows keep their before/after snapshots for the API to turn into deltas:
// they hold hidden values and are never served as they are.
type RevealView struct {
	PublishedAt string
	Sky         *Sky // next season's sky (E18.2); nil when not set
	Teams       []RevealTeamView
	// TeamsByID are every team's public identity (changes' other teams).
	TeamsByID map[string]TeamRef
	// AbilityNames are every ability's public name, by ID.
	AbilityNames map[string]string
	// Hopper is the Reveal's Hopper reset (E22.1), or nil.
	Hopper *HopperResetView
	// Items are every offseason item's public name and description, by ID
	// (a Settlement's item, E21.2).
	Items map[string]ItemName
}

// ItemName is an item's public name and description.
type ItemName struct{ Name, Description string }

// Sky is a season's sky colour.
type Sky struct{ Name, Hex string }

// RevealTeamView is one team's part of the Reveal, in reveal order.
type RevealTeamView struct {
	Team     TeamRef
	Rank     int // final rank in the season revealed
	Hoppered bool
	// Item is the item that applied, or the drawn one when none did;
	// empty when Hoppered.
	ItemID, Name, Description string
	FallbackFrom              string   // the drawn item's name, when a different candidate applied
	DrawnFrom                 []string // the team's candidates' names, slot order
	Changes                   []offseason.Change
	// Settlement is the block's Settlement ledger rows (E21.2): the
	// Settlement's changes, or one settlement_skipped row; nil for none.
	Settlement []offseason.Change
	// TeamAbilities are the team's grants for the next season (E21.3).
	TeamAbilities []teamabilities.Grant
}

// OffseasonReveal reads a season's published Reveal: nil before it ran,
// ErrNotFound for an unknown season. The item's own ledger rows are in
// Changes and the Settlement's (E21.2) in Settlement; the Hopper's and
// team abilities' have their own fields.
func (s *Store) OffseasonReveal(ctx context.Context, season string) (*RevealView, error) {
	var v *RevealView
	err := s.readTx(ctx, func(q *db.Queries) error {
		row, err := q.GetSeason(ctx, season)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: season %s", ErrNotFound, season)
		} else if err != nil {
			return err
		}
		seasonNumber := 0
		if row.Number != nil {
			seasonNumber = int(*row.Number)
		}
		rev, err := q.GetOffseasonReveal(ctx, season)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		teams, err := teamRefs(ctx, q)
		if err != nil {
			return err
		}
		v = &RevealView{PublishedAt: rev.RevealedAt, TeamsByID: teams, AbilityNames: map[string]string{}, Items: map[string]ItemName{}}
		items, err := q.ListOffseasonItems(ctx)
		if err != nil {
			return err
		}
		for _, it := range items {
			v.Items[it.ID] = ItemName{Name: it.Name, Description: it.Description}
		}
		closed, err := q.GetSeasonClose(ctx, season)
		if err != nil {
			return err
		}
		if closed.SkyName != nil && closed.SkyHex != nil {
			v.Sky = &Sky{Name: *closed.SkyName, Hex: *closed.SkyHex}
		}
		abs, err := q.ListAbilityNames(ctx)
		if err != nil {
			return err
		}
		for _, a := range abs {
			v.AbilityNames[a.ID] = a.Name
		}
		names, err := q.ListOffseasonCandidateNames(ctx, season)
		if err != nil {
			return err
		}
		drawnFrom := map[string][]string{}
		for _, n := range names {
			drawnFrom[n.TeamID] = append(drawnFrom[n.TeamID], n.Name)
		}
		draws, err := q.ListOffseasonDraws(ctx, season)
		if err != nil {
			return err
		}
		index := map[int64]int{} // reveal order -> team view
		for _, d := range draws {
			tv := RevealTeamView{Team: teams[d.TeamID], Rank: int(d.FinalRank), Hoppered: d.Hoppered == 1, DrawnFrom: drawnFrom[d.TeamID]}
			switch {
			case d.AppliedItemID != nil:
				tv.ItemID, tv.Name, tv.Description = *d.AppliedItemID, deref(d.AppliedName), deref(d.AppliedDescription)
				if d.ItemID != nil && *d.ItemID != *d.AppliedItemID {
					tv.FallbackFrom = deref(d.DrawnName)
				}
			case d.ItemID != nil:
				tv.ItemID, tv.Name, tv.Description = *d.ItemID, deref(d.DrawnName), deref(d.DrawnDescription)
			}
			index[d.RevealOrder] = len(v.Teams)
			v.Teams = append(v.Teams, tv)
		}
		ledger, err := q.ListOffseasonLedger(ctx, season)
		if err != nil {
			return err
		}
		for _, r := range ledger {
			if r.Source != string(offseason.SourceItem) && r.Source != string(offseason.SourceSettlement) {
				continue
			}
			// By block, not team: a takeover's loss (E19.5) is on the
			// source's team, in the receiver's block.
			i, ok := index[r.RevealOrder]
			if !ok {
				continue
			}
			c := offseason.Change{Seq: int(r.Seq), RevealOrder: int(r.RevealOrder), Source: offseason.Source(r.Source),
				TeamID: domain.TeamID(r.TeamID), Kind: offseason.ChangeKind(r.Kind), ItemID: deref(r.ItemID),
				PlayerID: domain.PlayerID(deref(r.PlayerID)), OtherTeamID: domain.TeamID(deref(r.OtherTeamID))}
			for _, f := range []struct {
				raw string
				v   any
			}{{r.Targets, &c.Targets}, {r.Before, &c.Before}, {r.After, &c.After}} {
				if err := json.Unmarshal([]byte(f.raw), f.v); err != nil {
					return fmt.Errorf("change %d: %w", r.Seq, err)
				}
			}
			if c.Source == offseason.SourceSettlement {
				v.Teams[i].Settlement = append(v.Teams[i].Settlement, c)
			} else {
				v.Teams[i].Changes = append(v.Teams[i].Changes, c)
			}
		}
		if n := seasonNumber; n > 0 {
			grants, err := TeamAbilityGrants(ctx, q, n+1)
			if err != nil {
				return err
			}
			for i := range v.Teams {
				for _, g := range grants {
					if string(g.TeamID) == v.Teams[i].Team.ID {
						v.Teams[i].TeamAbilities = append(v.Teams[i].TeamAbilities, g)
					}
				}
			}
		}
		_, resets, err := loadHopperResets(ctx, q)
		if err != nil {
			return err
		}
		for i := range resets {
			if resets[i].SeasonID == season {
				v.Hopper = &resets[i]
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: offseason reveal: %w", err)
	}
	return v, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
