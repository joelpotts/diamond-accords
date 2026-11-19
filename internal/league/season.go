package league

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// SeasonID names a season: the year it starts in and a number, e.g.
// "2026-S1". Game IDs build on it (E11.2).
type SeasonID = string

// Season statuses (the seasons table's check constraint).
const (
	StatusDraft     = "draft"
	StatusScheduled = "scheduled"
	StatusRunning   = "running"
	StatusPaused    = "paused"
	StatusCompleted = "completed"
)

// ErrInvalidConfig is a season config that can't be created: it fails
// validation, the stored league has another shape, or no schedule fits it.
var ErrInvalidConfig = errors.New("league: invalid season config")

// DefaultRosterSeason is the season the teams' rosters and lineups are
// copied from: the one the seed command fills.
const DefaultRosterSeason = "exhibition"

// Scheduler builds a new season's games (E11.2, E11.3) inside the same
// transaction that creates it, so a season never exists half-scheduled. It
// is an interface so this story doesn't depend on those.
type Scheduler interface {
	Schedule(ctx context.Context, q *db.Queries, season SeasonID, cfg SeasonConfig, layout Structure) error
}

// CreateOptions adjust CreateSeason.
type CreateOptions struct {
	// RosterFrom is the season whose rosters and lineups are copied (default
	// DefaultRosterSeason).
	RosterFrom string
	// Scheduler, when set, runs in the same transaction after the copy.
	Scheduler Scheduler
}

// CreateSeason validates cfg, then in one write transaction inserts the
// season (a draft, with the fully resolved config as JSON) and copies each
// team's nine-player roster and fixed lineup into it from RosterFrom. Any
// failure leaves nothing behind. The stored league structure (leagues,
// divisions, teams) must have the shape the config asks for.
func CreateSeason(ctx context.Context, st *store.Store, cfg SeasonConfig, opts CreateOptions) (SeasonID, error) {
	if err := cfg.Validate(); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	from := opts.RosterFrom
	if from == "" {
		from = DefaultRosterSeason
	}
	layout, err := LoadStructure(ctx, st)
	if err != nil {
		return "", err
	}
	if err := layout.Check(cfg); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	cfg.StartsAt = cfg.StartsAt.UTC()
	resolved, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("league: season config: %w", err)
	}
	var id SeasonID
	err = st.WriteTx(ctx, func(q *db.Queries) error {
		var err error
		if id, err = nextSeasonID(ctx, q, cfg.StartsAt); err != nil {
			return err
		}
		starts, ends := cfg.StartsAt.Format(time.RFC3339), cfg.EndsAt().Format(time.RFC3339)
		if err := q.CreateSeason(ctx, db.CreateSeasonParams{
			ID: id, Name: cfg.Name, Config: string(resolved), StartsAt: &starts, EndsAt: &ends,
		}); err != nil {
			return fmt.Errorf("league: create season %s: %w", id, err)
		}
		for _, team := range layout.Teams() {
			n, err := q.CopyRoster(ctx, db.CopyRosterParams{SeasonID: id, FromSeason: from, TeamID: team})
			if err != nil {
				return fmt.Errorf("league: roster of %s: %w", team, err)
			}
			if n != 9 {
				return fmt.Errorf("league: team %s has %d players in season %q, want 9: seed the league first", team, n, from)
			}
			if n, err = q.CopyLineup(ctx, db.CopyLineupParams{SeasonID: id, FromSeason: from, TeamID: team}); err != nil {
				return fmt.Errorf("league: lineup of %s: %w", team, err)
			} else if n != 1 {
				return fmt.Errorf("league: team %s has no lineup in season %q", team, from)
			}
		}
		if opts.Scheduler != nil {
			if err := opts.Scheduler.Schedule(ctx, q, id, cfg, layout); err != nil {
				return fmt.Errorf("league: schedule %s: %w", id, err)
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// nextSeasonID is "<year>-S<n>", n one more than the seasons of that year (and
// the first free one, if some were deleted).
func nextSeasonID(ctx context.Context, q *db.Queries, startsAt time.Time) (SeasonID, error) {
	prefix := fmt.Sprintf("%04d-S", startsAt.Year())
	count, err := q.CountSeasonsInYear(ctx, prefix)
	if err != nil {
		return "", fmt.Errorf("league: season ids: %w", err)
	}
	for n := count + 1; ; n++ {
		id := fmt.Sprintf("%s%d", prefix, n)
		taken, err := q.SeasonIDExists(ctx, id)
		if err != nil {
			return "", fmt.Errorf("league: season ids: %w", err)
		}
		if taken == 0 {
			return id, nil
		}
	}
}

// LoadConfig reads a season's stored, fully resolved config.
func LoadConfig(ctx context.Context, st *store.Store, id SeasonID) (SeasonConfig, error) {
	row, err := st.R.GetSeason(ctx, id)
	if err != nil {
		return SeasonConfig{}, fmt.Errorf("league: season %s: %w", id, err)
	}
	var c SeasonConfig
	if err := json.Unmarshal([]byte(row.Config), &c); err != nil {
		return SeasonConfig{}, fmt.Errorf("league: season %s config: %w", id, err)
	}
	return c, nil
}

// SetStatus moves a season to another status (the lifecycle is E11.7's).
func SetStatus(ctx context.Context, st *store.Store, id SeasonID, status string) error {
	return st.WriteTx(ctx, func(q *db.Queries) error {
		n, err := q.UpdateSeasonStatus(ctx, db.UpdateSeasonStatusParams{Status: status, ID: id})
		if err != nil {
			return fmt.Errorf("league: season %s status: %w", id, err)
		}
		if n == 0 {
			return fmt.Errorf("%w: season %s", store.ErrNotFound, id)
		}
		return nil
	})
}
