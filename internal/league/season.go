package league

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/teamabilities"
)

// SeasonID names a season. Random-league seasons are the year they start
// in and a number, e.g. "2026-S1"; persistent-league seasons are "S<N>"
// (E16.3). Game IDs build on it (E11.2).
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

// ErrSeasonNumber is a numbered season that can't be created yet (E16.3):
// the wrong number, or the season before isn't completed.
var ErrSeasonNumber = errors.New("league: season number")

// DefaultRosterSeason is the season the teams' rosters and lineups are
// copied from: the one the seed command fills.
const DefaultRosterSeason = "exhibition"

// CurrentRosterSeason holds the league's current rosters and lineups
// (E16.3): the rows offseason items edit (position swaps, lineup rewrites,
// the Hopper) and the ones each new numbered season copies. Nothing ever
// edits a numbered season's own rows after it is created.
const CurrentRosterSeason = DefaultRosterSeason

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
	// Numbered makes a persistent-league season (E16.3): ID "S<N>", the
	// number and the link stored, and rosters copied with a snapshot of
	// each player. nil: a random-league season, as before.
	Numbered *NumberedSeason
	// SealStats hides the season's cumulative stats from the public API
	// until its Audit unseals them (E17.1). UnsealsAt is the planned Audit,
	// shown to fans; nil: not shown. Admin and tool seasons leave both unset.
	SealStats bool
	UnsealsAt *time.Time
	// Stakes, when set, files the season's Grievances (E21.1) in the same
	// transaction, after the schedule: content/grievances/stakes.txt as
	// LoadStakes returns it. nil: no Grievances (tests, old callers).
	Stakes []string
}

// NumberedSeason is a persistent-league season's number and the season
// before it ("" for season 1).
type NumberedSeason struct {
	Number   int
	Previous SeasonID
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
	layout, err := LoadStructure(ctx, st)
	if err != nil {
		return "", err
	}
	if err := layout.Check(cfg); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	var id SeasonID
	err = st.WriteTx(ctx, func(q *db.Queries) error {
		var err error
		id, err = CreateSeasonTx(ctx, q, cfg, layout, opts)
		return err
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// CreateSeasonTx does CreateSeason's work in an existing write transaction.
// cfg must be valid and layout must fit it.
func CreateSeasonTx(ctx context.Context, q *db.Queries, cfg SeasonConfig, layout Structure, opts CreateOptions) (SeasonID, error) {
	from := opts.RosterFrom
	if from == "" {
		from = DefaultRosterSeason
	}
	cfg.StartsAt = cfg.StartsAt.UTC()
	resolved, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("league: season config: %w", err)
	}
	starts, ends := cfg.StartsAt.Format(time.RFC3339), cfg.EndsAt().Format(time.RFC3339)
	var sealed int64
	if opts.SealStats {
		sealed = 1
	}
	var unseals *string
	if opts.UnsealsAt != nil {
		u := opts.UnsealsAt.UTC().Format(time.RFC3339)
		unseals = &u
	}

	var id SeasonID
	if n := opts.Numbered; n != nil {
		id = NumberedSeasonID(n.Number)
		number := int64(n.Number)
		var prev *string
		if n.Previous != "" {
			prev = &n.Previous
		}
		if err := q.CreateNumberedSeason(ctx, db.CreateNumberedSeasonParams{
			ID: id, Name: cfg.Name, Config: string(resolved), Number: &number, PreviousSeasonID: prev,
			StartsAt: &starts, EndsAt: &ends, StatsSealed: sealed, UnsealsAt: unseals,
		}); err != nil {
			return "", fmt.Errorf("league: create season %s: %w", id, err)
		}
	} else {
		if id, err = nextSeasonID(ctx, q, cfg.StartsAt); err != nil {
			return "", err
		}
		if err := q.CreateSeason(ctx, db.CreateSeasonParams{
			ID: id, Name: cfg.Name, Config: string(resolved), StartsAt: &starts, EndsAt: &ends,
			StatsSealed: sealed, UnsealsAt: unseals,
		}); err != nil {
			return "", fmt.Errorf("league: create season %s: %w", id, err)
		}
	}
	for _, team := range layout.Teams() {
		var n int64
		if opts.Numbered != nil {
			c, err := store.SnapshotRoster(ctx, q, team, from, id)
			if err != nil {
				return "", fmt.Errorf("league: roster of %s: %w", team, err)
			}
			n = int64(c)
		} else if n, err = q.CopyRoster(ctx, db.CopyRosterParams{SeasonID: id, FromSeason: from, TeamID: team}); err != nil {
			return "", fmt.Errorf("league: roster of %s: %w", team, err)
		}
		if n != 9 {
			return "", fmt.Errorf("league: team %s has %d players in season %q, want 9: seed the league first", team, n, from)
		}
		if n, err = q.CopyLineup(ctx, db.CopyLineupParams{SeasonID: id, FromSeason: from, TeamID: team}); err != nil {
			return "", fmt.Errorf("league: lineup of %s: %w", team, err)
		} else if n != 1 {
			return "", fmt.Errorf("league: team %s has no lineup in season %q", team, from)
		}
	}
	if opts.Scheduler != nil {
		if err := opts.Scheduler.Schedule(ctx, q, id, cfg, layout); err != nil {
			return "", fmt.Errorf("league: schedule %s: %w", id, err)
		}
	}
	if opts.Stakes != nil {
		if err := fileGrievancesTx(ctx, q, id, layout, uint64(cfg.Seed), opts.Stakes); err != nil {
			return "", err
		}
	}
	return id, nil
}

// NextSeasonSpec decides season N of the persistent league (E16.3).
type NextSeasonSpec struct {
	LeagueSeed uint64
	Number     int       // the new season's number: 1, or one more than the newest
	StartsAt   time.Time // UTC; must be a playing slot boundary
	// Base is config/season.default.yaml with the cycle's season overrides
	// (E16.4). Name, Seed, StartsAt and the league's shape are replaced.
	Base      SeasonConfig
	Scheduler Scheduler // ScheduleWith(schedule.Games, logger)
	// UnsealsAt is the season's Audit time (E16.4's CycleTimes.AuditAt),
	// shown to fans while its stats are sealed (E17.1).
	UnsealsAt *time.Time
	// Stakes files the season's Grievances (E21.1); nil: none.
	Stakes []string
}

// CreatedSeason is a season CreateNextSeasonTx made.
type CreatedSeason struct {
	ID       SeasonID
	Number   int
	Seed     uint64
	Previous SeasonID // "" for season 1
	Config   SeasonConfig
}

// CreateNextSeasonTx creates season spec.Number in an existing write
// transaction: numbered, seeded with SeasonSeed, linked to the season
// before, rosters and lineups copied from CurrentRosterSeason with a
// snapshot, and scheduled. It is left "scheduled"; the cycle (E16.4) starts
// it. Errors wrap ErrSeasonNumber (the wrong number, or the season before
// isn't completed) or ErrInvalidConfig; the league must be a file league.
func CreateNextSeasonTx(ctx context.Context, q *db.Queries, layout Structure, spec NextSeasonSpec) (CreatedSeason, error) {
	meta, err := q.GetLeagueMeta(ctx)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && meta.Source != store.SourceFile) {
		return CreatedSeason{}, errors.New("league: numbered seasons need the persistent league (config/league.yaml)")
	}
	if err != nil {
		return CreatedSeason{}, fmt.Errorf("league: league meta: %w", err)
	}
	maxN, err := q.MaxSeasonNumber(ctx)
	if err != nil {
		return CreatedSeason{}, fmt.Errorf("league: season numbers: %w", err)
	}
	if next := int(maxN) + 1; spec.Number != next {
		return CreatedSeason{}, fmt.Errorf("%w: season %d requested, the next is %d", ErrSeasonNumber, spec.Number, next)
	}
	out := CreatedSeason{Number: spec.Number, Seed: SeasonSeed(spec.LeagueSeed, spec.Number)}
	if spec.Number > 1 {
		prev, err := q.GetSeasonByNumber(ctx, ptr(int64(spec.Number-1)))
		if err != nil {
			return CreatedSeason{}, fmt.Errorf("league: season %d: %w", spec.Number-1, err)
		}
		if prev.Status != StatusCompleted {
			return CreatedSeason{}, fmt.Errorf("%w: season %d is %s, not completed", ErrSeasonNumber, spec.Number-1, prev.Status)
		}
		out.Previous = prev.ID
	}

	cfg := spec.Base
	cfg.Name = fmt.Sprintf("Season %d", spec.Number)
	cfg.Seed = Seed(out.Seed)
	cfg.StartsAt = spec.StartsAt.UTC()
	cfg.Teams, cfg.Leagues = len(layout.Teams()), len(layout.Leagues)
	if len(layout.Leagues) > 0 {
		cfg.DivisionsPerLeague = len(layout.Leagues[0].Divisions)
	}
	// Team abilities (E21.3): award for the closed season, then copy every
	// grant for this one into its config, where they stay.
	if cfg.TeamAbilities, err = seasonGrants(ctx, q, spec.Number); err != nil {
		return CreatedSeason{}, err
	}
	teams := make([]domain.TeamID, 0, len(layout.Teams()))
	for _, t := range layout.Teams() {
		teams = append(teams, domain.TeamID(t))
	}
	if err := teamabilities.Validate(cfg.TeamAbilities, teams); err != nil {
		return CreatedSeason{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	if err := cfg.Validate(); err != nil {
		return CreatedSeason{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	if err := layout.Check(cfg); err != nil {
		return CreatedSeason{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	out.Config = cfg
	out.ID, err = CreateSeasonTx(ctx, q, cfg, layout, CreateOptions{
		RosterFrom: CurrentRosterSeason, Scheduler: spec.Scheduler,
		Numbered: &NumberedSeason{Number: spec.Number, Previous: out.Previous},
		// A persistent-league season's stats are sealed until its Audit (E17.1).
		SealStats: true, UnsealsAt: spec.UnsealsAt, Stakes: spec.Stakes,
	})
	if err != nil {
		return CreatedSeason{}, err
	}
	return out, nil
}

// CreateNextSeason is CreateNextSeasonTx in its own transaction (tools,
// tests). A failure leaves nothing behind.
func CreateNextSeason(ctx context.Context, st *store.Store, spec NextSeasonSpec) (CreatedSeason, error) {
	layout, err := LoadStructure(ctx, st)
	if err != nil {
		return CreatedSeason{}, err
	}
	var out CreatedSeason
	err = st.WriteTx(ctx, func(q *db.Queries) error {
		var err error
		out, err = CreateNextSeasonTx(ctx, q, layout, spec)
		return err
	})
	return out, err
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
