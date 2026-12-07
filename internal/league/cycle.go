package league

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// CycleState is league_meta.cycle_state (E16.4).
type CycleState string

// Cycle states. A file league with no state yet is before its first season.
const (
	CycleRunning  CycleState = "running"
	CycleClosed   CycleState = "closed"
	CycleAudited  CycleState = "audited"
	CycleRevealed CycleState = "revealed"
)

// StepName is cycle_steps.step.
type StepName string

// The cycle's steps, in the order they run each week.
const (
	StepFirstSeason StepName = "first_season"
	StepClose       StepName = "close"
	StepAudit       StepName = "audit"
	StepReveal      StepName = "reveal"
	StepNextSeason  StepName = "next_season"
)

// ErrSeasonNotOver means a season still has games to play. A step returning
// it isn't due yet: the cycle rolls it back, records no failure and tries
// again on a later tick (E18.2's CloseSeasonTx returns it).
var ErrSeasonNotOver = errors.New("league: season not over")

// StepContext is what a step gets. It runs inside the write transaction
// that moves the cycle on; returning an error rolls back the step, the
// state change and everything else written in it.
type StepContext struct {
	Tx         *sql.Tx     // for hand-written SQL
	Q          *db.Queries // sqlc queries on the same transaction
	LeagueSeed uint64
	// Season is the season the step is about: the one closing, audited or
	// revealed; for NewSeason hooks, the season just created.
	Season CreatedSeason
	Step   StepName
	// At is when the step was due (CycleTimes), not the wall clock: record it
	// in any row the step writes, so a rerun writes the same rows.
	At  time.Time
	Log *slog.Logger
}

// StepFunc is one piece of a cycle step. It must be deterministic: the same
// database state and StepContext give the same writes. It draws randomness
// only from named streams of sc.Season.Seed (rng.New(seed).Stream("<name>"),
// the names in docs/league.md), never the wall clock, global randomness or
// map order. It must not commit, roll back or open another transaction, and
// it must not touch a game that isn't final or failed.
type StepFunc func(ctx context.Context, sc StepContext) error

// CycleSteps are the injected steps. A nil step does nothing; the cycle
// still moves on. NewSeason hooks run in order after the new season is
// created and running, in the same transaction.
type CycleSteps struct {
	Close     StepFunc   // E18.2: CloseSeasonTx; ErrSeasonNotOver = not yet
	Audit     StepFunc   // E18.4: categories, awards, candidates
	Reveal    StepFunc   // E19.6: items, Settlements, gear, team abilities, the Hopper
	NewSeason []StepFunc // E21.1 Grievances, E21.3 team abilities
}

// CycleDeps are what a Cycle is built from. Store, Scheduler, Generate and
// Config are required.
type CycleDeps struct {
	Store     *store.Store
	Scheduler *SeasonScheduler // poked after a new season starts
	Generate  GenerateFunc     // schedule.Games
	Config    CycleConfig
	Steps     CycleSteps
	// Stakes are the Grievance stakes (E21.1) each new season files with;
	// nil: no Grievances.
	Stakes []string
	Clock  runner.Clock // nil: the wall clock
	// Dev allows Advance (APP_ENV=dev, E16.5).
	Dev    bool
	Poll   time.Duration // longest sleep (default DefaultPollInterval)
	Logger *slog.Logger
}

// maxStepsPerTick is how many steps one tick runs before it yields to the
// loop (catching up after an outage runs them in a row).
const maxStepsPerTick = 5

// Cycle runs the persistent league's week (E16.4): a crash-safe state
// machine in league_meta that creates and starts each season and closes,
// audits and reveals it, every step one transaction. The scheduler (E11.4)
// still owns the games.
type Cycle struct {
	d     CycleDeps
	log   *slog.Logger
	clock runner.Clock

	wake     chan struct{}
	mu       sync.Mutex // one tick at a time
	lastTick atomic.Int64
}

// NewCycle builds the cycle and registers for the scheduler's
// season-completed callback.
func NewCycle(d CycleDeps) *Cycle {
	c := &Cycle{d: d, log: d.Logger, clock: d.Clock, wake: make(chan struct{}, 1)}
	if c.log == nil {
		c.log = slog.Default()
	}
	if c.clock == nil {
		c.clock = runner.RealClock{}
	}
	if c.d.Poll <= 0 {
		c.d.Poll = DefaultPollInterval
	}
	if d.Scheduler != nil {
		d.Scheduler.OnSeasonCompleted(func(SeasonID) { c.Wake() })
	}
	return c
}

// Wake asks for an early tick without blocking.
func (c *Cycle) Wake() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Run ticks until ctx ends: at once, whenever the scheduler completes a
// season, at the next step's due time, or every Poll, whichever comes
// first. It returns ctx's error.
func (c *Cycle) Run(ctx context.Context) error {
	for {
		if err := c.Tick(ctx); err != nil && ctx.Err() == nil {
			c.log.Error("cycle tick", "err", err)
		}
		t := c.clock.NewTimer(c.sleep(ctx))
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C():
		case <-c.wake:
			t.Stop()
		}
	}
}

// sleep is how long the loop waits: until the next step is due by the
// clock (or its backoff ends), at most one poll.
func (c *Cycle) sleep(ctx context.Context) time.Duration {
	p, err := c.plan(ctx)
	if err != nil || p == nil {
		return c.d.Poll
	}
	at := p.retryAt
	if at.IsZero() && p.waitsForTime() {
		at = p.at
	}
	if at.IsZero() {
		return c.d.Poll
	}
	return min(max(at.Sub(c.clock.Now()), time.Millisecond), c.d.Poll)
}

// Tick runs every due step in order (Run calls it; tests and admin handlers
// call it too). It holds a lock for the whole tick, so steps never run
// concurrently.
func (c *Cycle) Tick(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	defer func() { c.lastTick.Store(c.clock.Now().UnixNano()) }()
	for range maxStepsPerTick {
		ran, err := c.next(ctx)
		if err != nil || !ran {
			return err
		}
	}
	return nil
}

// plan is the next step: which, from where, and when it is due.
type plan struct {
	step         StepName
	from         *string // cycle_state now (nil: before the first season)
	to           CycleState
	season       *string       // cycle_season_id now
	current      CreatedSeason // the season the step is about (zero before S1)
	times        CycleTimes    // of current (or of S1 for first_season)
	at           time.Time     // when it is due: its CycleTimes entry
	seasonDone   bool          // the season is completed (close waits for it)
	key          SeasonID      // cycle_steps.season_id
	layout       Structure
	base         SeasonConfig // the next season's base config (creating steps)
	retryAt      time.Time    // after a failure: when to try again
	seasonStatus string       // the current season's status ("" before S1)
	startsAt     time.Time    // set by Advance: a new season starts now, not at its planned time
}

// waitsForTime says whether the step is due at p.at rather than when the
// season's games are over.
func (p *plan) waitsForTime() bool { return p.step != StepClose }

// waitingFor says what the step waits for, its backoff aside: "games",
// "paused", "time" or "nothing".
func (p *plan) waitingFor(now time.Time) string {
	q := *p
	q.retryAt = time.Time{}
	switch {
	case q.due(now):
		return "nothing"
	case p.step == StepClose && p.seasonStatus == StatusPaused:
		return "paused"
	case p.step == StepClose:
		return "games"
	}
	return "time"
}

// due says whether the step can run at now.
func (p *plan) due(now time.Time) bool {
	if !p.retryAt.IsZero() && now.Before(p.retryAt) {
		return false
	}
	switch p.step {
	case StepFirstSeason:
		return true
	case StepClose:
		return p.seasonDone
	}
	return !now.Before(p.at)
}

// plan reads where the cycle is. nil: not a file league.
func (c *Cycle) plan(ctx context.Context) (*plan, error) {
	meta, err := c.d.Store.R.GetCycle(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("league: cycle: %w", err)
	}
	if meta.Source != store.SourceFile {
		return nil, nil
	}
	p := &plan{from: meta.CycleState, season: meta.CycleSeasonID}
	if meta.CycleState == nil {
		if p.layout, err = LoadStructure(ctx, c.d.Store); err != nil {
			return nil, err
		}
		if p.base, err = c.base(p.layout); err != nil {
			return nil, err
		}
		start := c.d.Config.FirstSeasonStart(p.base, c.clock.Now())
		p.step, p.to, p.key = StepFirstSeason, CycleRunning, NumberedSeasonID(1)
		p.times = c.d.Config.Times(p.base, start)
		p.at = start
	} else {
		if meta.CycleSeasonID == nil {
			return nil, fmt.Errorf("league: cycle is %s with no season", *meta.CycleState)
		}
		row, err := c.d.Store.R.GetSeason(ctx, *meta.CycleSeasonID)
		if err != nil {
			return nil, fmt.Errorf("league: cycle season %s: %w", *meta.CycleSeasonID, err)
		}
		cfg, err := parseConfig(row.ID, row.Config)
		if err != nil {
			return nil, err
		}
		p.current = CreatedSeason{ID: row.ID, Seed: uint64(cfg.Seed), Config: cfg}
		if row.Number != nil {
			p.current.Number = int(*row.Number)
		}
		if row.PreviousSeasonID != nil {
			p.current.Previous = *row.PreviousSeasonID
		}
		p.times = c.d.Config.Times(cfg, cfg.StartsAt)
		p.seasonDone = row.Status == StatusCompleted
		p.seasonStatus = row.Status
		p.key = row.ID
		switch CycleState(*meta.CycleState) {
		case CycleRunning:
			p.step, p.to, p.at = StepClose, CycleClosed, p.times.CloseAt
		case CycleClosed:
			p.step, p.to, p.at = StepAudit, CycleAudited, p.times.AuditAt
		case CycleAudited:
			p.step, p.to, p.at = StepReveal, CycleRevealed, p.times.RevealAt
		case CycleRevealed:
			p.step, p.to, p.at = StepNextSeason, CycleRunning, p.times.NextSeasonAt
			if p.layout, err = LoadStructure(ctx, c.d.Store); err != nil {
				return nil, err
			}
			if p.base, err = c.base(p.layout); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("league: unknown cycle state %q", *meta.CycleState)
		}
	}
	step, err := c.d.Store.R.GetStep(ctx, db.GetStepParams{SeasonID: p.key, Step: string(p.step)})
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, fmt.Errorf("league: cycle step: %w", err)
	case step.Status == "failed":
		last, err := time.Parse(time.RFC3339, step.LastAttemptAt)
		if err == nil {
			p.retryAt = last.Add(Backoff(int(step.Attempts)))
		}
	}
	return p, nil
}

// base is the season base config with the league's shape.
func (c *Cycle) base(layout Structure) (SeasonConfig, error) {
	base, err := c.d.Config.SeasonBase()
	if err != nil {
		return SeasonConfig{}, fmt.Errorf("league: cycle season base: %w", err)
	}
	base.Teams, base.Leagues = len(layout.Teams()), len(layout.Leagues)
	if len(layout.Leagues) > 0 {
		base.DivisionsPerLeague = len(layout.Leagues[0].Divisions)
	}
	return base, nil
}

// Backoff is how long the cycle waits before retrying a step that has
// failed attempts times: 1 minute, doubling, at most an hour.
func Backoff(attempts int) time.Duration {
	d := time.Minute
	for i := 1; i < attempts && d < time.Hour; i++ {
		d *= 2
	}
	return min(d, time.Hour)
}

// errClaimLost: another tick or an admin moved the cycle first.
var errClaimLost = errors.New("league: cycle moved by someone else")

// next runs the next step if it is due. ran says whether the cycle moved
// (or someone else moved it), so the tick should look again.
func (c *Cycle) next(ctx context.Context) (ran bool, err error) {
	p, err := c.plan(ctx)
	if err != nil || p == nil {
		return false, err
	}
	now := c.clock.Now()
	if !p.due(now) {
		return false, nil
	}
	_, err = c.execute(ctx, p, now)
	switch {
	case errors.Is(err, errClaimLost):
		return true, nil
	case errors.Is(err, ErrSeasonNotOver), errors.Is(err, ErrStepFailed):
		return false, nil // not yet, or recorded and backing off
	case err != nil:
		return false, err
	}
	return true, nil
}

// ErrStepFailed wraps the error of a step that failed (recorded and backing
// off); Retry returns it.
var ErrStepFailed = errors.New("league: cycle step failed")

// execute runs one planned step: on success it pokes the scheduler after a
// new season and logs; on failure it records the attempt and returns the
// error wrapped in ErrStepFailed. errClaimLost, ErrSeasonNotOver and a
// cancelled context come back as they are, with nothing recorded.
func (c *Cycle) execute(ctx context.Context, p *plan, now time.Time) (CreatedSeason, error) {
	start := time.Now()
	created, err := c.run(ctx, p, now)
	switch {
	case errors.Is(err, errClaimLost), errors.Is(err, ErrSeasonNotOver):
		return created, err
	case err != nil && ctx.Err() != nil:
		return created, err // shutting down: not the step's fault, rerun next time
	case err != nil:
		c.fail(ctx, p, now, err)
		return created, fmt.Errorf("%w: %s: %w", ErrStepFailed, p.step, err)
	}
	season := p.key
	if created.ID != "" {
		season = created.ID
		if c.d.Scheduler != nil {
			c.d.Scheduler.Poke()
		}
	}
	c.log.Info("cycle step done", "season_id", season, "step", string(p.step), "state", string(p.to),
		"due_at", formatTime(p.at), "took", time.Since(start))
	return created, nil
}

// run is one step in one write transaction: the claim, the work and hooks,
// the done row. Any error (or panic) rolls back all of it.
func (c *Cycle) run(ctx context.Context, p *plan, now time.Time) (created CreatedSeason, err error) {
	err = c.d.Store.WriteTxSQL(ctx, func(tx *sql.Tx, q *db.Queries) (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("league: cycle step %s panicked: %v", p.step, r)
			}
		}()
		stamp := formatTime(now)
		to := string(p.to)
		n, err := q.MoveCycle(ctx, db.MoveCycleParams{ToState: &to, ToSeason: p.season, UpdatedAt: &stamp, FromState: p.from, FromSeason: p.season})
		if err != nil {
			return fmt.Errorf("league: cycle claim: %w", err)
		}
		if n == 0 {
			return errClaimLost
		}
		sc := StepContext{Tx: tx, Q: q, LeagueSeed: 0, Season: p.current, Step: p.step, At: p.at, Log: c.log}
		meta, err := q.GetCycle(ctx)
		if err != nil {
			return err
		}
		sc.LeagueSeed = uint64(meta.Seed)

		switch p.step {
		case StepFirstSeason, StepNextSeason:
			number, starts := 1, p.times.StartsAt
			if p.step == StepNextSeason {
				number, starts = p.current.Number+1, p.times.NextSeasonAt
			}
			if !p.startsAt.IsZero() { // advanced early (E16.5)
				starts = p.startsAt
			}
			audit := c.d.Config.Times(p.base, starts).AuditAt
			created, err = CreateNextSeasonTx(ctx, q, p.layout, NextSeasonSpec{
				LeagueSeed: sc.LeagueSeed, Number: number, StartsAt: starts, Base: p.base,
				Scheduler: ScheduleWith(c.d.Generate, c.log), UnsealsAt: &audit, Stakes: c.d.Stakes,
			})
			if err != nil {
				return err
			}
			if _, err := q.UpdateSeasonStatus(ctx, db.UpdateSeasonStatusParams{Status: StatusRunning, ID: created.ID}); err != nil {
				return fmt.Errorf("league: start %s: %w", created.ID, err)
			}
			if err := q.SetCycleSeason(ctx, &created.ID); err != nil {
				return err
			}
			hc := sc
			hc.Season, hc.At = created, starts
			for _, hook := range c.d.Steps.NewSeason {
				if err := hook(ctx, hc); err != nil {
					return err
				}
			}
		case StepClose:
			if err := call(ctx, c.d.Steps.Close, sc); err != nil {
				return err
			}
			closed := formatTime(p.times.CloseAt)
			if _, err := q.SetSeasonClosed(ctx, db.SetSeasonClosedParams{ClosedAt: &closed, ID: p.current.ID}); err != nil {
				return err
			}
		case StepAudit:
			if err := call(ctx, c.d.Steps.Audit, sc); err != nil {
				return err
			}
			// The Audit unseals the season's stats (E17.1), in the same
			// transaction; idempotent, so an Audit step may do it too.
			if err := store.UnsealSeasonStats(ctx, q, p.current.ID); err != nil {
				return err
			}
		case StepReveal:
			if err := call(ctx, c.d.Steps.Reveal, sc); err != nil {
				return err
			}
		}
		due := formatTime(p.at)
		return q.UpsertStepDone(ctx, db.UpsertStepDoneParams{SeasonID: p.key, Step: string(p.step), DueAt: due, At: stamp})
	})
	return created, err
}

func call(ctx context.Context, fn StepFunc, sc StepContext) error {
	if fn == nil {
		return nil
	}
	return fn(ctx, sc)
}

// fail records a failed attempt in its own transaction, after the step's
// rolled back, and logs it.
func (c *Cycle) fail(ctx context.Context, p *plan, now time.Time, stepErr error) {
	msg, stamp := stepErr.Error(), formatTime(now)
	err := c.d.Store.WriteTx(context.WithoutCancel(ctx), func(q *db.Queries) error {
		return q.UpsertStepFailed(ctx, db.UpsertStepFailedParams{
			SeasonID: p.key, Step: string(p.step), DueAt: formatTime(p.at), LastError: &msg, At: stamp,
		})
	})
	attempts := 0
	if row, gerr := c.d.Store.R.GetStep(ctx, db.GetStepParams{SeasonID: p.key, Step: string(p.step)}); gerr == nil {
		attempts = int(row.Attempts)
	}
	c.log.Error("cycle step failed", "season_id", p.key, "step", string(p.step), "attempts", attempts, "err", stepErr)
	if err != nil {
		c.log.Error("cycle step failure not recorded", "season_id", p.key, "step", string(p.step), "err", err)
	}
}

// ---------------------------------------------------------------- status (E16.5)

// StepRecord is a cycle_steps row.
type StepRecord struct {
	SeasonID      SeasonID
	Step          StepName
	Status        string // done or failed
	DueAt         string
	Attempts      int
	LastError     string
	LastAttemptAt string
	DoneAt        string
}

// CycleStatus is the cycle for the admin panel (E16.5 serves it).
type CycleStatus struct {
	Persistent   bool // a file league: the cycle runs
	SeasonID     SeasonID
	Number       int
	SeasonStatus string     // the season's status (running, paused, completed...)
	State        CycleState // "" before the first season
	Times        CycleTimes // the current season's (zero before the first)
	Next         StepName
	NextDueAt    time.Time
	// WaitingFor is what the next step waits for, a failure's backoff
	// aside: "games" (the close, while games remain), "paused" (the season
	// is paused), "time" (before its time) or "nothing" (due now).
	WaitingFor string
	CanAdvance bool        // Advance is allowed (APP_ENV=dev, E16.5)
	Failing    *StepRecord // the next step, if its last attempt failed
	RetryAt    time.Time   // when a failing step is tried again
	Recent     []StepRecord
}

// Status reads the cycle.
func (c *Cycle) Status(ctx context.Context) (CycleStatus, error) {
	p, err := c.plan(ctx)
	if err != nil || p == nil {
		return CycleStatus{}, err
	}
	s := CycleStatus{Persistent: true, Next: p.step, NextDueAt: p.at, RetryAt: p.retryAt, CanAdvance: c.d.Dev}
	if p.from != nil {
		s.State, s.SeasonID, s.Number, s.Times = CycleState(*p.from), p.current.ID, p.current.Number, p.times
		s.SeasonStatus = p.seasonStatus
	}
	s.WaitingFor = p.waitingFor(c.clock.Now())
	if !p.retryAt.IsZero() {
		row, err := c.d.Store.R.GetStep(ctx, db.GetStepParams{SeasonID: p.key, Step: string(p.step)})
		if err == nil {
			r := stepRecord(row)
			s.Failing = &r
		}
	}
	rows, err := c.d.Store.R.ListSteps(ctx, 20)
	if err != nil {
		return CycleStatus{}, fmt.Errorf("league: cycle steps: %w", err)
	}
	for _, r := range rows {
		s.Recent = append(s.Recent, stepRecord(r))
	}
	return s, nil
}

func stepRecord(r db.CycleStep) StepRecord {
	return StepRecord{SeasonID: r.SeasonID, Step: StepName(r.Step), Status: r.Status, DueAt: r.DueAt, Attempts: int(r.Attempts),
		LastError: deref(r.LastError), LastAttemptAt: r.LastAttemptAt, DoneAt: deref(r.DoneAt)}
}

// SealedUntil says whether a season's cumulative stats are sealed and until
// when (E17.1): sealed while it is the cycle's season in state running or
// closed, until its AuditAt. Other seasons are never sealed.
func (c *Cycle) SealedUntil(ctx context.Context, season SeasonID) (until time.Time, sealed bool, err error) {
	p, err := c.plan(ctx)
	if err != nil || p == nil || p.from == nil || p.current.ID != season {
		return time.Time{}, false, err
	}
	if st := CycleState(*p.from); st != CycleRunning && st != CycleClosed {
		return time.Time{}, false, nil
	}
	return p.times.AuditAt, true, nil
}

// Healthy is the /readyz check: the loop ticked within the last three polls.
func (c *Cycle) Healthy(context.Context) error {
	last := c.lastTick.Load()
	if last == 0 {
		return errors.New("the weekly cycle hasn't ticked yet")
	}
	if age := c.clock.Now().Sub(time.Unix(0, last)); age > 3*c.d.Poll {
		return fmt.Errorf("the weekly cycle last ticked %s ago", age.Round(time.Second))
	}
	return nil
}
