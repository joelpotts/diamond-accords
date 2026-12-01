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
	"baseball-sim/internal/store/db"
)

// League sources in league_meta (E16.2).
const (
	SourceRandom = "random" // cmd/seed --teams
	SourceFile   = "file"   // config/league.yaml
)

// FileSeedRequest seeds the league from config/league.yaml (E16.2).
type FileSeedRequest struct {
	League     gen.GeneratedLeague // from gen.GenerateFromFile
	Seed       uint64
	ConfigHash string // hex SHA-256 of the file's bytes
	SeasonID   string // rosters go here; default "exhibition"
	SeasonName string // default "Exhibition"
	Weights    ratings.Weights
	Reset      bool // delete whatever league is stored first
	// After runs last, inside the same transaction: starting gear (E20.1).
	// nil: nothing.
	After func(ctx context.Context, q *db.Queries) error
}

// SeedFileLeague stores a league generated from a league file, in one write
// transaction (After included): a failure leaves the database as it was.
// A database that already holds a league is refused with ErrLeagueExists
// (saying which kind) unless Reset is set.
func (s *Store) SeedFileLeague(ctx context.Context, req FileSeedRequest) (SaveResult, error) {
	if req.SeasonID == "" {
		req.SeasonID, req.SeasonName = "exhibition", "Exhibition"
	}
	if req.SeasonName == "" {
		req.SeasonName = req.SeasonID
	}
	teams, leagues, divs := len(req.League.Teams), len(req.League.Leagues), 0
	if leagues > 0 {
		divs = len(req.League.Divisions) / leagues
	}
	// The shape only: no sponsors, no names.
	options, err := json.Marshal(map[string]int{"teams": teams, "leagues": leagues, "divisionsPerLeague": divs})
	if err != nil {
		return SaveResult{}, err
	}
	var res SaveResult
	err = s.writeTx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if req.Reset {
			if err := resetReferenceData(ctx, tx); err != nil {
				return err
			}
		} else {
			meta, err := leagueMeta(ctx, q)
			if err != nil {
				return err
			}
			if meta.Source != "" {
				return fmt.Errorf("%w (%s)", ErrLeagueExists, meta.describe())
			}
		}
		if err := q.EnsureSeason(ctx, db.EnsureSeasonParams{ID: req.SeasonID, Name: req.SeasonName, Status: "draft"}); err != nil {
			return fmt.Errorf("season %s: %w", req.SeasonID, err)
		}
		if res, err = saveLeague(ctx, q, req.League, req.SeasonID, req.Weights); err != nil {
			return err
		}
		hash := req.ConfigHash
		if err := q.UpsertFileLeagueMeta(ctx, db.UpsertFileLeagueMetaParams{Seed: int64(req.Seed), Options: string(options), ConfigHash: &hash}); err != nil {
			return err
		}
		if req.After != nil {
			return req.After(ctx, q)
		}
		return nil
	})
	if err != nil {
		return SaveResult{}, fmt.Errorf("store: seed file league: %w", err)
	}
	return res, nil
}

// LeagueMeta says what kind of league the database holds (E16.2).
type LeagueMeta struct {
	// Source is "" for an empty database (no league_meta row, no teams),
	// SourceRandom or SourceFile. Teams without a row (a league older than
	// league_meta) count as random.
	Source     string
	Seed       uint64
	ConfigHash string // file leagues only
	Teams      int
}

func (m LeagueMeta) describe() string {
	if m.Source == SourceFile {
		return fmt.Sprintf("a league from a league file, seed %d, %d teams; cmd/seed --league manages it", m.Seed, m.Teams)
	}
	return fmt.Sprintf("a random league, %d teams; cmd/seed --teams made it", m.Teams)
}

// LeagueMeta reads what kind of league the database holds.
func (s *Store) LeagueMeta(ctx context.Context) (LeagueMeta, error) {
	var m LeagueMeta
	err := s.readTx(ctx, func(q *db.Queries) error {
		var err error
		m, err = leagueMeta(ctx, q)
		return err
	})
	if err != nil {
		return LeagueMeta{}, fmt.Errorf("store: league meta: %w", err)
	}
	return m, nil
}

func leagueMeta(ctx context.Context, q *db.Queries) (LeagueMeta, error) {
	n, err := q.CountTeams(ctx)
	if err != nil {
		return LeagueMeta{}, err
	}
	m := LeagueMeta{Teams: int(n)}
	row, err := q.GetLeagueMeta(ctx)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if n > 0 {
			m.Source = SourceRandom
		}
		return m, nil
	case err != nil:
		return LeagueMeta{}, err
	}
	m.Source, m.Seed = row.Source, uint64(row.Seed)
	if row.ConfigHash != nil {
		m.ConfigHash = *row.ConfigHash
	}
	return m, nil
}

// StoredLeague is the stored league's structure and team identities, for
// the boot check (E16.2).
type StoredLeague struct {
	Seed      uint64
	Leagues   []StoredName     // by ID
	Divisions []StoredDivision // by ID
	Teams     []StoredTeam     // by ID
}

// StoredName is an ID and its name.
type StoredName struct{ ID, Name string }

// StoredDivision is a stored division.
type StoredDivision struct{ ID, LeagueID, Name string }

// StoredTeam is a stored team's identity: everything a league file sets.
type StoredTeam struct {
	ID, City, Name, Abbrev string
	Colors                 [2]string
	Park                   domain.Park
	DivisionID, LeagueID   string
}

// ReadStoredLeague reads the stored league's structure and teams.
func (s *Store) ReadStoredLeague(ctx context.Context) (StoredLeague, error) {
	var out StoredLeague
	err := s.readTx(ctx, func(q *db.Queries) error {
		meta, err := leagueMeta(ctx, q)
		if err != nil {
			return err
		}
		out.Seed = meta.Seed
		divs, err := q.ListDivisionsAll(ctx)
		if err != nil {
			return err
		}
		for _, d := range divs {
			out.Divisions = append(out.Divisions, StoredDivision{ID: d.ID, LeagueID: d.LeagueID, Name: d.Name})
			if !containsName(out.Leagues, d.LeagueID) {
				out.Leagues = append(out.Leagues, StoredName{ID: d.LeagueID, Name: d.LeagueName})
			}
		}
		teams, err := q.ListTeamIdentities(ctx)
		if err != nil {
			return err
		}
		for _, t := range teams {
			st := StoredTeam{ID: t.ID, City: t.City, Name: t.Name, Abbrev: t.Abbrev, DivisionID: t.DivisionID, LeagueID: t.LeagueID}
			if err := json.Unmarshal([]byte(t.Colors), &st.Colors); err != nil {
				return fmt.Errorf("team %s colors: %w", t.ID, err)
			}
			if err := json.Unmarshal([]byte(t.Park), &st.Park); err != nil {
				return fmt.Errorf("team %s park: %w", t.ID, err)
			}
			out.Teams = append(out.Teams, st)
		}
		return nil
	})
	if err != nil {
		return StoredLeague{}, fmt.Errorf("store: read league: %w", err)
	}
	return out, nil
}

func containsName(ns []StoredName, id string) bool {
	for _, n := range ns {
		if n.ID == id {
			return true
		}
	}
	return false
}

// LeagueChanges are a league file's cosmetic edits (E16.2).
type LeagueChanges struct {
	Leagues   []StoredName // new names
	Divisions []StoredName // new names
	Teams     []TeamCosmetics
}

// TeamCosmetics is a team's new cosmetic identity.
type TeamCosmetics struct {
	ID, City, Name, Abbrev string
	Colors                 [2]string
	ParkName               string
}

// Empty reports whether there is nothing to change.
func (c LeagueChanges) Empty() bool {
	return len(c.Leagues) == 0 && len(c.Divisions) == 0 && len(c.Teams) == 0
}

// ApplyLeagueChanges applies a league file's cosmetic edits and records
// the file's hash, in one write transaction. Abbreviations are UNIQUE, so
// every changed team first gets a placeholder ("~" + ID): two teams can
// swap abbreviations without failing halfway.
func (s *Store) ApplyLeagueChanges(ctx context.Context, c LeagueChanges, configHash string) error {
	err := s.WriteTx(ctx, func(q *db.Queries) error {
		for _, l := range c.Leagues {
			if err := one(q.UpdateLeagueName(ctx, db.UpdateLeagueNameParams{Name: l.Name, ID: l.ID})); err != nil {
				return fmt.Errorf("league %s: %w", l.ID, err)
			}
		}
		for _, d := range c.Divisions {
			if err := one(q.UpdateDivisionName(ctx, db.UpdateDivisionNameParams{Name: d.Name, ID: d.ID})); err != nil {
				return fmt.Errorf("division %s: %w", d.ID, err)
			}
		}
		for _, t := range c.Teams {
			if err := one(q.SetTeamAbbrev(ctx, db.SetTeamAbbrevParams{Abbrev: "~" + t.ID, ID: t.ID})); err != nil {
				return fmt.Errorf("team %s: %w", t.ID, err)
			}
		}
		for _, t := range c.Teams {
			colors, err := json.Marshal(t.Colors)
			if err != nil {
				return err
			}
			err = one(q.UpdateTeamCosmetics(ctx, db.UpdateTeamCosmeticsParams{
				City: t.City, Name: t.Name, Abbrev: t.Abbrev, Colors: string(colors), ParkName: t.ParkName, ID: t.ID,
			}))
			if err != nil {
				return fmt.Errorf("team %s: %w", t.ID, err)
			}
		}
		h := configHash
		if _, err := q.SetLeagueConfigHash(ctx, &h); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("store: apply league changes: %w", err)
	}
	return nil
}

// one turns an :execrows result into an error unless exactly one row changed.
func one(n int64, err error) error {
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("%w (%d rows)", ErrNotFound, n)
	}
	return nil
}
