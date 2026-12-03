package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store/db"
)

// ErrNotFound is returned (wrapped) when a requested row does not exist.
var ErrNotFound = errors.New("not found")

// SaveResult reports what SaveLeague wrote.
type SaveResult struct {
	Teams   int
	Players int
	// NewPlayers counts players saved for the first time (attributes v1).
	NewPlayers int
	// NewVersions counts existing players whose attributes or visible
	// ratings changed, so a new attributes version was added.
	NewVersions int
}

// lineupSlot is the stored JSON form of one batting-order entry.
type lineupSlot struct {
	PlayerID domain.PlayerID `json:"player_id"`
	Position domain.Position `json:"position"`
}

// SaveLeague writes a generated league in one write transaction: either all
// of it is saved or none of it. Rosters and lineups are attached to
// seasonID, which must already exist. Visible ratings are derived with w.
//
// Saving is idempotent: saving the same league again changes nothing, and a
// player whose attributes changed gets a new attributes version instead of
// an overwrite.
func (s *Store) SaveLeague(ctx context.Context, gl gen.GeneratedLeague, seasonID string, w ratings.Weights) (SaveResult, error) {
	var res SaveResult
	err := s.WriteTx(ctx, func(q *db.Queries) error {
		var err error
		res, err = saveLeague(ctx, q, gl, seasonID, w)
		return err
	})
	return res, err
}

// saveLeague does the work of SaveLeague inside an existing transaction, so
// other operations (seeding, E1.5) can include it in theirs.
func saveLeague(ctx context.Context, q *db.Queries, gl gen.GeneratedLeague, seasonID string, w ratings.Weights) (SaveResult, error) {
	res := SaveResult{Teams: len(gl.Teams), Players: len(gl.Players)}
	for _, l := range gl.Leagues {
		if err := q.UpsertLeague(ctx, db.UpsertLeagueParams{ID: string(l.ID), Name: l.Name}); err != nil {
			return res, fmt.Errorf("league %s: %w", l.ID, err)
		}
	}
	for _, d := range gl.Divisions {
		err := q.UpsertDivision(ctx, db.UpsertDivisionParams{ID: string(d.ID), LeagueID: string(d.LeagueID), Name: d.Name})
		if err != nil {
			return res, fmt.Errorf("division %s: %w", d.ID, err)
		}
	}
	for _, t := range gl.Teams {
		if err := saveTeam(ctx, q, t); err != nil {
			return res, fmt.Errorf("team %s: %w", t.ID, err)
		}
	}
	for _, p := range gl.Players {
		created, versioned, err := savePlayer(ctx, q, p, ratings.Derive(w, p))
		if err != nil {
			return res, fmt.Errorf("player %s: %w", p.ID, err)
		}
		if created {
			res.NewPlayers++
		}
		if versioned {
			res.NewVersions++
		}
	}
	// Rosters last: they reference both teams and players.
	for _, t := range gl.Teams {
		if err := saveRoster(ctx, q, t, seasonID); err != nil {
			return res, fmt.Errorf("team %s roster for season %s: %w", t.ID, seasonID, err)
		}
	}
	return res, nil
}

func saveTeam(ctx context.Context, q *db.Queries, t domain.Team) error {
	colors, err := json.Marshal(t.Colors)
	if err != nil {
		return err
	}
	park, err := json.Marshal(t.Park)
	if err != nil {
		return err
	}
	return q.UpsertTeam(ctx, db.UpsertTeamParams{
		ID: string(t.ID), City: t.City, Name: t.Name, Abbrev: t.Abbrev,
		Colors: string(colors), DivisionID: string(t.DivisionID), Park: string(park),
	})
}

// savePlayer upserts the player and replaces their pitches and abilities
// (as generated: acquired in season 0, source "generated"). Seeding must
// not run on a league that has had a Reveal (E19.6): it would drop every
// offseason ability; E16.2's boot check refuses structural reseeds.
// It adds an attributes version only when there is none yet (created) or
// the stored one differs (versioned).
func savePlayer(ctx context.Context, q *db.Queries, p domain.Player, vis ratings.Visible) (created, versioned bool, err error) {
	return savePlayerWith(ctx, q, p, vis, nil)
}

// savePlayerWith is savePlayer with each ability's meta (nil: all
// generated), for the offseason (SaveOffseasonLeague).
func savePlayerWith(ctx context.Context, q *db.Queries, p domain.Player, vis ratings.Visible, metas []offseason.AbilityMeta) (created, versioned bool, err error) {
	positions, err := json.Marshal(p.Positions)
	if err != nil {
		return false, false, err
	}
	traits, err := json.Marshal(p.Traits)
	if err != nil {
		return false, false, err
	}
	err = q.UpsertPlayer(ctx, db.UpsertPlayerParams{
		ID: string(p.ID), FirstName: p.FirstName, LastName: p.LastName, Nickname: nullable(p.Nickname),
		Bats: p.Bats.String(), Throws: p.Throws.String(),
		Positions: string(positions), Traits: string(traits),
	})
	if err != nil {
		return false, false, err
	}

	// Both JSON encodings are deterministic (attribute keys and map keys are
	// sorted), so comparing strings compares content.
	attrs, err := json.Marshal(p.Attrs)
	if err != nil {
		return false, false, err
	}
	visible, err := json.Marshal(vis)
	if err != nil {
		return false, false, err
	}
	version := int64(1)
	cur, err := q.GetCurrentAttributes(ctx, string(p.ID))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		created = true
	case err != nil:
		return false, false, err
	case cur.Attrs == string(attrs) && cur.Visible == string(visible):
		version = 0 // unchanged: write nothing
	default:
		versioned = true
		version = cur.Version + 1
	}
	if version > 0 {
		err := q.InsertPlayerAttributesVersion(ctx, db.InsertPlayerAttributesVersionParams{
			PlayerID: string(p.ID), Version: version, Attrs: string(attrs), Visible: string(visible),
		})
		if err != nil {
			return false, false, fmt.Errorf("attributes: %w", err)
		}
	}

	if err := q.DeletePlayerPitches(ctx, string(p.ID)); err != nil {
		return false, false, err
	}
	for i, pt := range p.Pitches {
		err := q.InsertPlayerPitch(ctx, db.InsertPlayerPitchParams{
			PlayerID: string(p.ID), Slot: int64(i), Kind: pt.Kind.String(),
			Grade: int64(pt.Grade), Usage: pt.Usage, VeloOff: pt.VeloOff,
		})
		if err != nil {
			return false, false, fmt.Errorf("pitch %s: %w", pt.Kind, err)
		}
	}

	if err := q.DeletePlayerAbilities(ctx, string(p.ID)); err != nil {
		return false, false, err
	}
	for i, a := range p.Abilities {
		params, err := json.Marshal(a.Params)
		if err != nil {
			return false, false, err
		}
		meta := offseason.AbilityMeta{Source: offseason.SourceGenerated}
		if i < len(metas) {
			meta = metas[i]
		}
		err = q.InsertPlayerAbility(ctx, db.InsertPlayerAbilityParams{
			PlayerID: string(p.ID), AbilityID: a.ID, Slot: int64(i), Params: string(params),
			AcquiredSeason: int64(meta.AcquiredSeason), Source: meta.Source,
		})
		if err != nil {
			return false, false, fmt.Errorf("ability %s: %w", a.ID, err)
		}
	}
	return created, versioned, nil
}

// saveRoster replaces the team's roster and lineup for the season.
func saveRoster(ctx context.Context, q *db.Queries, t domain.Team, seasonID string) error {
	if err := q.DeleteRoster(ctx, db.DeleteRosterParams{TeamID: string(t.ID), SeasonID: seasonID}); err != nil {
		return err
	}
	for i, id := range t.Roster {
		err := q.InsertRosterEntry(ctx, db.InsertRosterEntryParams{
			TeamID: string(t.ID), PlayerID: string(id), SeasonID: seasonID, Slot: int64(i),
		})
		if err != nil {
			return fmt.Errorf("player %s: %w", id, err)
		}
	}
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

// LoadTeam rebuilds a team and its nine players (in roster order) for a
// season, with each player's current attributes, or, in a numbered season
// (E16.3), the attributes version and details its roster entry pinned. All reads happen in one
// read transaction, so a concurrent save can't produce a half-old,
// half-new team.
func (s *Store) LoadTeam(ctx context.Context, teamID domain.TeamID, seasonID string) (domain.Team, []domain.Player, error) {
	var (
		t       domain.Team
		players []domain.Player
	)
	err := s.readTx(ctx, func(q *db.Queries) error {
		var err error
		t, players, err = loadTeam(ctx, q, teamID, seasonID)
		return err
	})
	if err != nil {
		return domain.Team{}, nil, fmt.Errorf("store: load team: %w", err)
	}
	// Stored data should always be valid; if not, say so here rather than
	// letting the engine trip over it later.
	if err := t.Validate(); err != nil {
		return domain.Team{}, nil, fmt.Errorf("store: load team %s: %w", teamID, err)
	}
	return t, players, nil
}

// loadTeam is LoadTeam on the caller's queries.
func loadTeam(ctx context.Context, q *db.Queries, teamID domain.TeamID, seasonID string) (domain.Team, []domain.Player, error) {
	var (
		t       domain.Team
		players []domain.Player
	)
	err := func() error {
		row, err := q.GetTeam(ctx, string(teamID))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("team %s: %w", teamID, ErrNotFound)
		}
		if err != nil {
			return err
		}
		t = domain.Team{
			ID: domain.TeamID(row.ID), City: row.City, Name: row.Name, Abbrev: row.Abbrev,
			LeagueID: domain.LeagueID(row.LeagueID), DivisionID: domain.DivisionID(row.DivisionID),
		}
		if err := json.Unmarshal([]byte(row.Colors), &t.Colors); err != nil {
			return fmt.Errorf("team %s colors: %w", teamID, err)
		}
		if err := json.Unmarshal([]byte(row.Park), &t.Park); err != nil {
			return fmt.Errorf("team %s park: %w", teamID, err)
		}

		rows, err := q.ListPlayersByTeam(ctx, db.ListPlayersByTeamParams{TeamID: string(teamID), SeasonID: seasonID})
		if err != nil {
			return err
		}
		// A numbered season's entries pin each player as they were (E16.3).
		entries, err := q.ListRosterEntries(ctx, db.ListRosterEntriesParams{TeamID: string(teamID), SeasonID: seasonID})
		if err != nil {
			return err
		}
		if len(entries) != len(rows) {
			return fmt.Errorf("team %s season %s: %d roster entries, %d players", teamID, seasonID, len(entries), len(rows))
		}
		for i, r := range rows {
			// Both row types have identical fields, so Go allows the conversion.
			p, err := loadPlayer(ctx, q, db.GetPlayerRow(r))
			if err != nil {
				return err
			}
			if err := applySnapshot(ctx, q, &p, entries[i]); err != nil { // same slot order
				return err
			}
			players = append(players, p)
			t.Roster = append(t.Roster, p.ID)
		}

		js, err := q.GetLineup(ctx, db.GetLineupParams{TeamID: string(teamID), SeasonID: seasonID})
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("team %s lineup for season %s: %w", teamID, seasonID, ErrNotFound)
		}
		if err != nil {
			return err
		}
		var slots []lineupSlot
		if err := json.Unmarshal([]byte(js), &slots); err != nil {
			return fmt.Errorf("team %s lineup: %w", teamID, err)
		}
		if len(slots) != domain.LineupSize {
			return fmt.Errorf("team %s lineup has %d slots, want %d", teamID, len(slots), domain.LineupSize)
		}
		for i, s := range slots {
			t.Lineup[i] = domain.LineupSlot{PlayerID: s.PlayerID, Position: s.Position}
		}
		return nil
	}()
	return t, players, err
}

// LoadPlayer loads one player with their current attributes.
func (s *Store) LoadPlayer(ctx context.Context, id domain.PlayerID) (domain.Player, error) {
	var p domain.Player
	err := s.readTx(ctx, func(q *db.Queries) error {
		row, err := q.GetPlayer(ctx, string(id))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("player %s: %w", id, ErrNotFound)
		}
		if err != nil {
			return err
		}
		p, err = loadPlayer(ctx, q, row)
		return err
	})
	if err != nil {
		return domain.Player{}, fmt.Errorf("store: load player: %w", err)
	}
	return p, nil
}

func loadPlayer(ctx context.Context, q *db.Queries, row db.GetPlayerRow) (domain.Player, error) {
	p := domain.Player{ID: domain.PlayerID(row.ID), FirstName: row.FirstName, LastName: row.LastName}
	if row.Nickname != nil {
		p.Nickname = *row.Nickname
	}
	wrap := func(what string, err error) error { return fmt.Errorf("player %s %s: %w", row.ID, what, err) }

	if err := p.Bats.UnmarshalText([]byte(row.Bats)); err != nil {
		return p, wrap("bats", err)
	}
	if err := p.Throws.UnmarshalText([]byte(row.Throws)); err != nil {
		return p, wrap("throws", err)
	}
	if err := json.Unmarshal([]byte(row.Positions), &p.Positions); err != nil {
		return p, wrap("positions", err)
	}
	if err := json.Unmarshal([]byte(row.Traits), &p.Traits); err != nil {
		return p, wrap("traits", err)
	}

	cur, err := q.GetCurrentAttributes(ctx, row.ID)
	if err != nil {
		return p, wrap("attributes", err)
	}
	if err := json.Unmarshal([]byte(cur.Attrs), &p.Attrs); err != nil {
		return p, wrap("attributes", err)
	}

	pitches, err := q.ListPlayerPitches(ctx, row.ID)
	if err != nil {
		return p, wrap("pitches", err)
	}
	for _, r := range pitches { // stays nil for non-pitchers, as generated
		pt := domain.PitchType{Grade: int(r.Grade), Usage: r.Usage, VeloOff: r.VeloOff}
		if err := pt.Kind.UnmarshalText([]byte(r.Kind)); err != nil {
			return p, wrap("pitches", err)
		}
		p.Pitches = append(p.Pitches, pt)
	}

	abilities, err := q.ListPlayerAbilities(ctx, row.ID)
	if err != nil {
		return p, wrap("abilities", err)
	}
	for _, r := range abilities {
		a := domain.AbilityRef{ID: r.AbilityID}
		if err := json.Unmarshal([]byte(r.Params), &a.Params); err != nil {
			return p, wrap("ability params", err)
		}
		p.Abilities = append(p.Abilities, a)
	}
	return p, nil
}

// nullable maps "" to SQL NULL.
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
