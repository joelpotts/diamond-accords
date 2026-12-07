package weekend

import (
	"context"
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

// ErrNotAudited: the Reveal needs Saturday's Audit (E18.4).
var ErrNotAudited = errors.New("weekend: the season hasn't been audited")

// StateExtension loads and saves state a later story adds to the League,
// inside the Reveal's transaction. (Gear, E20.2, is loaded and saved by
// the Revealer itself: its events need the ledger rows' seq.)
type StateExtension interface {
	Name() string
	Load(ctx context.Context, q *db.Queries, l *offseason.League) error
	Save(ctx context.Context, q *db.Queries, season string, l *offseason.League) error
}

// Revealer runs Sunday's Reveal (E19.6).
type Revealer struct {
	Store        *store.Store // Run only; RunTx uses the caller's queries
	Items        *offseason.Registry
	Abilities    *abilities.Registry
	Weights      ratings.Weights
	RosterSeason string           // the current-league roster season (league.CurrentRosterSeason)
	Now          func() time.Time // recorded as revealed_at; nil: time.Now
	// Steps builds the extension steps for this Reveal from the DB (E21.2
	// verdicts, E18.2 standings and crowns). nil: no steps.
	Steps      func(ctx context.Context, q *db.Queries, season string, c *offseason.Context) (offseason.Steps, error)
	Extensions []StateExtension
	// Gear is the gear catalog (E20.2); nil: gear isn't loaded and gear
	// items are never eligible. GearWeights roll new pieces' rarity.
	Gear        *gear.Catalog
	GearWeights gear.Weights
	// HopperOnly reveals nothing but the Hopper (Steps' Hopper step): no
	// items, Settlements, team abilities or draws. It is E22.2's baseline
	// (`simcli seasons --offseason off`), never the server's.
	HopperOnly bool
	Log        *slog.Logger
}

// Run reveals season in its own write transaction. Inside another
// transaction (the weekly cycle) use RunTx or Step.
func (r *Revealer) Run(ctx context.Context, season string) error {
	return r.Store.WriteTx(ctx, func(q *db.Queries) error { return r.RunTx(ctx, q, season) })
}

// Step is RunTx as the weekly cycle's reveal step (league.CycleSteps.Reveal):
// revealed_at is the step's due time, so a rerun writes the same rows.
func (r *Revealer) Step() league.StepFunc {
	return func(ctx context.Context, sc league.StepContext) error {
		b := *r
		b.Now = func() time.Time { return sc.At }
		if sc.Log != nil {
			b.Log = sc.Log
		}
		return b.RunTx(ctx, sc.Q, sc.Season.ID)
	}
}

// RunTx reveals season on the caller's transaction: it loads the current
// league, the audited season's stats and final ranks and Saturday's
// candidates, runs offseason.Reveal, and saves the league (next season's
// players and lineups, in RosterSeason), each extension's state, the draws
// and the ledger. Idempotent: a revealed season returns nil and changes
// nothing. A season without an Audit returns ErrNotAudited. Any error
// leaves nothing behind once the caller rolls back.
func (r *Revealer) RunTx(ctx context.Context, q *db.Queries, season string) error {
	start := time.Now()
	log := r.Log
	if log == nil {
		log = slog.Default()
	}
	now := r.Now
	if now == nil {
		now = time.Now
	}
	wrap := func(err error) error { return fmt.Errorf("weekend: reveal %s: %w", season, err) }
	done, err := store.IsRevealed(ctx, q, season)
	if err != nil || done {
		return err
	}
	audited, err := store.IsAudited(ctx, q, season)
	if err != nil {
		return err
	}
	if !audited {
		return fmt.Errorf("%w: %s", ErrNotAudited, season)
	}

	row, err := q.GetSeason(ctx, season)
	if err != nil {
		return wrap(err)
	}
	var cfg struct {
		Seed league.Seed `json:"seed"`
	}
	if err := json.Unmarshal([]byte(row.Config), &cfg); err != nil {
		return wrap(fmt.Errorf("config: %w", err))
	}
	stats, err := store.LoadOffseasonStats(ctx, q, season)
	if err != nil {
		return wrap(err)
	}
	l, err := store.LoadOffseasonLeague(ctx, q, r.RosterSeason)
	if err != nil {
		return wrap(err)
	}
	results, err := q.ListSeasonResults(ctx, season)
	if err != nil {
		return wrap(err)
	}
	for _, res := range results {
		if t := l.Team(domain.TeamID(res.TeamID)); t != nil {
			t.FinalRank = int(res.FinalRank)
		}
	}
	if r.Gear != nil {
		if l.Gear, err = store.LoadOffseasonGear(ctx, q, r.Gear, r.GearWeights); err != nil {
			return wrap(err)
		}
	}
	for _, ext := range r.Extensions {
		if err := ext.Load(ctx, q, l); err != nil {
			return wrap(fmt.Errorf("%s: load: %w", ext.Name(), err))
		}
	}
	var cands []offseason.TeamCandidates
	if !r.HopperOnly {
		if cands, err = store.RevealCandidates(ctx, q, season, l); err != nil {
			return wrap(err)
		}
	}
	polished, err := store.PitchPolished(ctx, q)
	if err != nil {
		return wrap(err)
	}
	history, err := store.LoadHopperHistory(ctx, q)
	if err != nil {
		return wrap(err)
	}
	c := &offseason.Context{Season: season, Seed: uint64(cfg.Seed), League: l, Stats: stats, Abilities: r.Abilities,
		Weights: r.Weights, Caps: offseason.DefaultCaps, Polished: polished, Hopper: history}
	if row.Number != nil {
		c.SeasonNumber = int(*row.Number)
	}
	var steps offseason.Steps
	if r.Steps != nil {
		if steps, err = r.Steps(ctx, q, season, c); err != nil {
			return wrap(err)
		}
	}
	var res offseason.RevealResult
	if r.HopperOnly {
		res, err = offseason.RevealHopperOnly(c, steps.Hopper)
	} else {
		if steps.Settlement == nil {
			if steps.Settlement, err = settlementStep(ctx, q, season, r.Items); err != nil {
				return wrap(err)
			}
		}
		res, err = offseason.Reveal(c, r.Items, cands, steps)
	}
	if err != nil {
		return wrap(err)
	}

	if err := store.UpsertOffseasonItems(ctx, q, r.Items); err != nil {
		return wrap(err)
	}
	saved, err := store.SaveOffseasonLeague(ctx, q, l, r.RosterSeason, r.Weights)
	if err != nil {
		return wrap(err)
	}
	if err := store.SaveOffseasonGear(ctx, q, l.Gear, res.Changes); err != nil {
		return wrap(err)
	}
	if err := store.SaveHopper(ctx, q, c.SeasonNumber, now(), res.Changes); err != nil {
		return wrap(err)
	}
	// Next season's team abilities (E21.3), so the Reveal can list them;
	// the next-season step awards again and gets the same rows. Then the
	// Injunctions the Settlements paid (E21.2).
	if c.SeasonNumber > 0 && !r.HopperOnly {
		if _, err := league.AwardTeamAbilities(ctx, q, c.SeasonNumber); err != nil {
			return wrap(err)
		}
		if err := grantSettlementAbilities(ctx, q, c.SeasonNumber+1, res.Changes); err != nil {
			return wrap(err)
		}
	}
	for _, ext := range r.Extensions {
		if err := ext.Save(ctx, q, season, l); err != nil {
			return wrap(fmt.Errorf("%s: save: %w", ext.Name(), err))
		}
	}
	if err := store.SaveReveal(ctx, q, season, res, now(), r.Items.Version()); err != nil {
		return err
	}
	if fault != nil {
		if err := fault(); err != nil {
			return err
		}
	}
	fallbacks, none := 0, 0
	for _, d := range res.Draws {
		switch {
		case d.Fallback():
			fallbacks++
		case !d.Hoppered && d.AppliedID == "":
			none++
		}
	}
	log.Info("season revealed", "season", season, "teams", len(res.Draws), "changes", len(res.Changes),
		"players", saved.Players, "fallbacks", fallbacks, "nothing_applied", none, "took", time.Since(start))
	return nil
}
