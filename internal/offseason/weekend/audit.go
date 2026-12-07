package weekend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/league"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// ErrNotClosed: the Audit needs a closed season (E18.2).
var ErrNotClosed = errors.New("weekend: the season isn't closed yet")

// Auditor runs Saturday's Audit (E18.4).
type Auditor struct {
	Store        *store.Store // Run only; RunTx uses the caller's queries
	Categories   *offseason.CategoryPool
	Items        *offseason.Registry
	Abilities    *abilities.Registry
	Weights      ratings.Weights
	RosterSeason string           // the current-league roster season (league.CurrentRosterSeason)
	Now          func() time.Time // recorded as audited_at; nil: time.Now
	// HopperCalls reports whether team's title this season was its third
	// crown (E22.1 sets it from E18.2's crowns). nil: never.
	HopperCalls func(ctx context.Context, q *db.Queries, season string, team domain.TeamID) (bool, error)
	// Gear is the gear catalog (E20.2), loaded as the Revealer loads it so
	// a gear item is offered only when the Reveal could apply it; nil: no
	// gear items.
	Gear        *gear.Catalog
	GearWeights gear.Weights
	Log         *slog.Logger
}

// Run audits season in its own write transaction. Inside another
// transaction (the weekly cycle) use RunTx or Step: a second transaction
// would wait forever on SQLite's single writer.
func (a *Auditor) Run(ctx context.Context, season string) error {
	return a.Store.WriteTx(ctx, func(q *db.Queries) error { return a.RunTx(ctx, q, season) })
}

// Step is RunTx as the weekly cycle's audit step (league.CycleSteps.Audit):
// audited_at is the step's due time, so a rerun writes the same rows.
func (a *Auditor) Step() league.StepFunc {
	return func(ctx context.Context, sc league.StepContext) error {
		b := *a
		b.Now = func() time.Time { return sc.At }
		if sc.Log != nil {
			b.Log = sc.Log
		}
		return b.RunTx(ctx, sc.Q, sc.Season.ID)
	}
}

// fault, when set (tests), is called after the audit is saved and before
// the stats unseal; an error it returns aborts the transaction.
var fault func() error

// RunTx audits season on the caller's transaction: decides its
// Grievances (E21.2), draws the week's categories, ranks every team, picks
// each team's known-for categories and candidates (offseason.RunAudit),
// stores them with the item registry (SaveAudit, UpsertOffseasonItems)
// and unseals the season's stats (E17.1). Idempotent: an audited season returns nil and changes nothing.
// A season that isn't closed returns ErrNotClosed.
func (a *Auditor) RunTx(ctx context.Context, q *db.Queries, season string) error {
	start := time.Now()
	log := a.Log
	if log == nil {
		log = slog.Default()
	}
	now := a.Now
	if now == nil {
		now = time.Now
	}
	wrap := func(err error) error { return fmt.Errorf("weekend: audit %s: %w", season, err) }
	done, err := store.IsAudited(ctx, q, season)
	if err != nil || done {
		return err
	}
	closed, err := q.GetSeasonClose(ctx, season)
	if errors.Is(err, sql.ErrNoRows) {
		return wrap(store.ErrNotFound)
	}
	if err != nil {
		return wrap(err)
	}
	if closed.ClosedAt == nil {
		return fmt.Errorf("%w: %s", ErrNotClosed, season)
	}

	row, err := q.GetSeason(ctx, season)
	if err != nil {
		return wrap(err)
	}
	var cfg struct {
		Seed league.Seed `json:"seed"`
	} // only the seed: the Audit reads nothing else of the config
	if err := json.Unmarshal([]byte(row.Config), &cfg); err != nil {
		return wrap(fmt.Errorf("config: %w", err))
	}
	stats, err := store.LoadOffseasonStats(ctx, q, season)
	if err != nil {
		return wrap(err)
	}
	l, err := store.LoadOffseasonLeague(ctx, q, a.RosterSeason)
	if err != nil {
		return wrap(err)
	}
	results, err := q.ListSeasonResults(ctx, season)
	if err != nil {
		return wrap(err)
	}
	for _, r := range results {
		if t := l.Team(domain.TeamID(r.TeamID)); t != nil {
			t.FinalRank = int(r.FinalRank)
		}
	}
	if a.Gear != nil {
		if l.Gear, err = store.LoadOffseasonGear(ctx, q, a.Gear, a.GearWeights); err != nil {
			return wrap(err)
		}
	}
	last, err := store.PreviousCategoryIDs(ctx, q, season)
	if err != nil {
		return wrap(err)
	}
	polished, err := store.PitchPolished(ctx, q)
	if err != nil {
		return wrap(err)
	}
	history, err := store.LoadHopperHistory(ctx, q)
	if err != nil {
		return wrap(err)
	}
	c := &offseason.Context{Season: season, Seed: uint64(cfg.Seed), League: l, Stats: stats, Abilities: a.Abilities,
		Weights: a.Weights, Caps: offseason.DefaultCaps, Polished: polished, Hopper: history}
	if row.Number != nil {
		c.SeasonNumber = int(*row.Number)
	}
	var hopper func(domain.TeamID) bool
	var hopperErr error
	if a.HopperCalls != nil {
		hopper = func(team domain.TeamID) bool {
			calls, err := a.HopperCalls(ctx, q, season, team)
			if err != nil && hopperErr == nil {
				hopperErr = err
			}
			return calls
		}
	}
	audit, err := offseason.RunAudit(c, a.Categories, a.Items, last, hopper)
	if err == nil {
		err = hopperErr
	}
	if err != nil {
		return wrap(err)
	}
	verdicts, err := league.DecideGrievances(ctx, q, season, now())
	if err != nil {
		return wrap(err)
	}
	if err := store.UpsertOffseasonItems(ctx, q, a.Items); err != nil {
		return wrap(err)
	}
	if err := store.SaveAudit(ctx, q, season, audit, now(), a.Categories.Version(), a.Items.Version()); err != nil {
		return err
	}
	if fault != nil {
		if err := fault(); err != nil {
			return err
		}
	}
	if err := store.UnsealSeasonStats(ctx, q, season); err != nil {
		return wrap(err)
	}
	short := 0
	var drawn []string
	for _, cat := range audit.Categories {
		drawn = append(drawn, cat.ID)
	}
	for _, t := range audit.Teams {
		if !t.HopperCalls && len(t.Candidates) < offseason.CandidatesPerTeam {
			short++
		}
	}
	if short > 0 {
		log.Warn("audit: teams with fewer than 3 candidates (a small item pool)", "season", season, "teams", short)
	}
	log.Info("season audited", "season", season, "categories", drawn, "teams", len(audit.Teams), "verdicts", verdicts, "took", time.Since(start))
	return nil
}
