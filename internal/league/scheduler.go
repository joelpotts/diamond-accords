package league

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/games"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// Scheduler service errors (the admin API, E11.7, maps them to status codes).
var (
	ErrBadTransition    = errors.New("league: the season can't do that from its current status")
	ErrNotSeasonGame    = errors.New("league: not a season game")
	ErrGameNotScheduled = errors.New("league: game is not scheduled")
	ErrTeamBusy         = errors.New("league: a team of this game still has an earlier game to play")
	ErrBadPace          = errors.New("league: pace must be a number >= 0")
	ErrBadFastForward   = errors.New("league: throughGameDay must be 0 (all) or a game-day")
)

// DefaultPollInterval is how often the scheduler looks for due games when no
// timer wakes it sooner (SCHEDULER_POLL_INTERVAL).
const DefaultPollInterval = 10 * time.Second

// lateStarter is a GameStarter that can start a live game partway through
// (the runner manager): the scheduler uses it for a game whose slot began
// more than lateGrace ago.
type lateStarter interface {
	StartLate(ctx context.Context, setup engine.Setup, mode runner.Mode, pace float64, elapsed time.Duration) error
}

// lateGrace is how late a live game may start before it is shown partway
// through: the scheduler wakes at a slot's start, so a few seconds of lag is
// not worth skipping the first pitches for.
const lateGrace = 30 * time.Second

// GameStarter is what the scheduler needs from runner.Manager (E3.2).
type GameStarter interface {
	Start(ctx context.Context, setup engine.Setup, mode runner.Mode, pace float64) error
	Pause(gameID string) error
	Resume(gameID string) error
	SetSpeed(gameID string, pace float64) error
	Get(gameID string) (runner.Status, bool)
	List() []runner.Status
	OnFinished(fn func(runner.GameResult, error))
}

var _ GameStarter = (*runner.Manager)(nil)

// StartableGame is a scheduled season game the scheduler is about to start.
type StartableGame struct {
	ID          string
	GameDay     int
	Away, Home  string
	ScheduledAt time.Time
	Seed        uint64
}

// SetupPreparer builds a season game's engine setup (BuilderSetups is the
// real one). The same database state must always give the same setup.
type SetupPreparer interface {
	PrepareSetup(ctx context.Context, season SeasonID, cfg SeasonConfig, game StartableGame) (games.Prepared, error)
}

// GameRecoverer resumes a game a crash or shutdown left in_progress
// (games.Recoverer, E3.4).
type GameRecoverer interface {
	Recover(ctx context.Context, id string, mode runner.Mode, pace float64) (games.RecoveryReport, error)
}

var _ GameRecoverer = (*games.Recoverer)(nil)

// LiveBoard is the hub's part the scheduler uses (realtime.Hub): a season
// game's tile keeps its slot time, and each game-day's end announces the
// next one.
type LiveBoard interface {
	Describe(gameID string, info realtime.GameInfo)
	PublishSlot(slot realtime.SlotInfo)
}

var _ LiveBoard = (*realtime.Hub)(nil)

// SchedulerMetrics receives the scheduler's numbers (E14.1 wires
// Prometheus: scheduler_games_behind, scheduler_games_started_total{mode},
// scheduler_tick_duration_seconds).
type SchedulerMetrics interface {
	GamesBehind(n int)
	GameStarted(mode runner.Mode)
	TickDuration(d time.Duration)
}

type noSchedulerMetrics struct{}

func (noSchedulerMetrics) GamesBehind(int)            {}
func (noSchedulerMetrics) GameStarted(runner.Mode)    {}
func (noSchedulerMetrics) TickDuration(time.Duration) {}

// SchedulerDeps are what a SeasonScheduler is built from. Store, Games and
// Setups are required.
type SchedulerDeps struct {
	Store    *store.Store
	Games    GameStarter
	Setups   SetupPreparer
	Recovery GameRecoverer // nil: in_progress games are left alone
	Hub      LiveBoard     // nil: no tiles described, no slot messages
	Clock    runner.Clock  // nil: the wall clock
	// Poll is the longest the loop sleeps (default DefaultPollInterval).
	Poll time.Duration
	// CatchUp is how late a game may start and still play live; later, it
	// plays in fast mode. 0 means the season's slotLength.
	CatchUp time.Duration
	Logger  *slog.Logger
	Metrics SchedulerMetrics
}

// SeasonScheduler starts each season game when its slot arrives (E11.4,
// plan §13.3): live while it is on time, fast to catch up after downtime,
// never two games of one team at once, never one game twice. It also
// recovers games left in progress, announces each next game-day when one
// finishes and completes a season when its last game ends. Safe for
// concurrent use: Run is one loop, the service methods may be called from
// HTTP handlers, and finished games are reported from runner goroutines.
type SeasonScheduler struct {
	d       SchedulerDeps
	log     *slog.Logger
	metrics SchedulerMetrics
	clock   runner.Clock

	wake     chan struct{}
	lastTick atomic.Int64 // unix nanos of the last finished tick; 0: none yet
	behind   atomic.Int64

	mu          sync.Mutex
	fastForward map[SeasonID]int // run every game through this game-day fast
	announced   map[string]bool  // "season/day" whose next slot was announced
	onCompleted []func(SeasonID) // E16.4: the weekly cycle's wake-up
}

// NewSeasonScheduler builds the scheduler and registers it for finished
// games with d.Games.
func NewSeasonScheduler(d SchedulerDeps) *SeasonScheduler {
	s := &SeasonScheduler{
		d: d, log: d.Logger, metrics: d.Metrics, clock: d.Clock,
		wake: make(chan struct{}, 1), fastForward: map[SeasonID]int{}, announced: map[string]bool{},
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.metrics == nil {
		s.metrics = noSchedulerMetrics{}
	}
	if s.clock == nil {
		s.clock = runner.RealClock{}
	}
	if s.d.Poll <= 0 {
		s.d.Poll = DefaultPollInterval
	}
	d.Games.OnFinished(s.gameFinished)
	return s
}

// ---------------------------------------------------------------- the loop

// Run recovers the season games left in progress, then ticks until ctx
// ends: at once, then whenever the next game is due, a game finishes, the
// season is changed, or the poll interval passes, whichever comes first.
// It returns ctx's error.
func (s *SeasonScheduler) Run(ctx context.Context) error {
	s.RecoverInProgress(ctx)
	for {
		if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("scheduler tick", "err", err)
		}
		t := s.clock.NewTimer(s.sleep(ctx))
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C():
		case <-s.wake:
			t.Stop()
		}
	}
}

// sleep is how long the loop waits: until the next scheduled game, at most
// one poll interval.
func (s *SeasonScheduler) sleep(ctx context.Context) time.Duration {
	now := s.clock.Now()
	next, err := s.d.Store.R.NextScheduledAt(ctx, ptr(formatTime(now)))
	if err != nil || next == nil {
		return s.d.Poll
	}
	at, err := time.Parse(time.RFC3339, *next)
	if err != nil {
		return s.d.Poll
	}
	return min(max(at.Sub(now), time.Millisecond), s.d.Poll)
}

// Poke asks for an early tick without blocking: the weekly cycle (E16.4)
// calls it when a new season starts, so game-day 1 doesn't wait for a poll.
func (s *SeasonScheduler) Poke() { s.poke() }

// OnSeasonCompleted registers fn to be called after a season moves to
// completed (E16.4: the server passes the cycle's Wake). fn must not block.
func (s *SeasonScheduler) OnSeasonCompleted(fn func(SeasonID)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onCompleted = append(s.onCompleted, fn)
}

// poke wakes the loop for an early tick without blocking.
func (s *SeasonScheduler) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Tick makes one pass: every running season's due games whose teams are
// free are started, live or fast, until the runner manager is full. A game
// that can't start now stays scheduled for the next tick. Run calls it;
// tests call it directly.
func (s *SeasonScheduler) Tick(ctx context.Context) error {
	start := s.clock.Now()
	defer func() {
		s.metrics.TickDuration(s.clock.Now().Sub(start))
		s.lastTick.Store(s.clock.Now().UnixNano())
	}()
	seasons, err := s.d.Store.R.ListSeasonsByStatus(ctx, StatusRunning)
	if err != nil {
		return fmt.Errorf("league: running seasons: %w", err)
	}
	var errs []error
	for _, row := range seasons {
		cfg, err := parseConfig(row.ID, row.Config)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		full, err := s.startDue(ctx, row.ID, cfg, start)
		if err != nil {
			errs = append(errs, err)
		}
		if full {
			break
		}
	}
	behind, err := s.d.Store.R.CountDueGames(ctx, ptr(formatTime(start)))
	if err != nil {
		errs = append(errs, fmt.Errorf("league: due games: %w", err))
	} else {
		s.behind.Store(behind)
		s.metrics.GamesBehind(int(behind))
	}
	return errors.Join(errs...)
}

// startDue starts one season's startable games. full is true when the
// manager had no free slot left.
func (s *SeasonScheduler) startDue(ctx context.Context, season SeasonID, cfg SeasonConfig, now time.Time) (full bool, err error) {
	s.mu.Lock()
	through := s.fastForward[season] // 0: not fast-forwarding
	s.mu.Unlock()
	until := formatTime(now)
	if through > 0 {
		until = farFuture // games through the fast-forward day are due now
	}
	rows, err := s.d.Store.R.ListStartableGames(ctx, db.ListStartableGamesParams{SeasonID: &season, Now: &until})
	if err != nil {
		return false, fmt.Errorf("league: startable games of %s: %w", season, err)
	}
	for _, row := range rows {
		if _, running := s.d.Games.Get(row.ID); running {
			continue // started, not yet marked in_progress
		}
		g, err := startable(row)
		if err != nil {
			s.log.Error("scheduler: bad game row", logging.Game(row.ID), "err", err)
			continue
		}
		ff := g.GameDay <= through
		if !ff && g.ScheduledAt.After(now) {
			continue // after the fast-forward day and not due yet
		}
		mode, pace := s.modeFor(cfg, g.ScheduledAt, now, ff)
		switch err := s.start(ctx, season, cfg, g, mode, pace); {
		case err == nil, errors.Is(err, errClaimed), errors.Is(err, runner.ErrAlreadyRunning):
		case errors.Is(err, runner.ErrAtCapacity), errors.Is(err, runner.ErrShuttingDown):
			return true, nil
		default:
			s.log.Error("scheduler: game not started", logging.Game(g.ID), "err", err)
		}
	}
	return false, nil
}

// modeFor is live, at the season's pace, while the game is less than the
// catch-up threshold late; otherwise (or when fast-forwarding, or at pace
// 0) fast.
func (s *SeasonScheduler) modeFor(cfg SeasonConfig, at, now time.Time, ff bool) (runner.Mode, float64) {
	if ff || cfg.PaceMultiplier == 0 || now.Sub(at) >= s.threshold(cfg) {
		return runner.ModeFast, 0
	}
	return runner.ModeLive, cfg.PaceMultiplier
}

func (s *SeasonScheduler) threshold(cfg SeasonConfig) time.Duration {
	if s.d.CatchUp > 0 {
		return s.d.CatchUp
	}
	return cfg.SlotLength.D()
}

// farFuture is a scheduled_at after every game's.
const farFuture = "9999-12-31T23:59:59Z"

// errClaimed: the game was claimed (started) since it was listed.
var errClaimed = errors.New("league: game already claimed")

// start prepares a game's setup, stores it while the game is still
// scheduled (one short write transaction), and hands the game to the
// manager. The runner's move from scheduled to in_progress is the atomic
// claim (runner.ErrClaimLost if another start won).
func (s *SeasonScheduler) start(ctx context.Context, season SeasonID, cfg SeasonConfig, g StartableGame, mode runner.Mode, pace float64) error {
	prep, err := s.d.Setups.PrepareSetup(ctx, season, cfg, g)
	if err != nil {
		return err
	}
	snap, hooksJSON, err := prep.Rows()
	if err != nil {
		return err
	}
	var claimed bool
	if err := s.d.Store.WriteTx(ctx, func(q *db.Queries) error {
		n, err := q.SetGameSetup(ctx, db.SetGameSetupParams{
			SetupSnapshot: snap, EngineVersion: prep.Setup.Version, Hooks: hooksJSON, ID: g.ID,
		})
		claimed = n > 0
		return err
	}); err != nil {
		return fmt.Errorf("league: setup of %s: %w", g.ID, err)
	}
	if !claimed {
		return errClaimed
	}
	late := s.clock.Now().Sub(g.ScheduledAt)
	if ls, ok := s.d.Games.(lateStarter); ok && mode == runner.ModeLive && late > lateGrace {
		// Live, but its slot began a while ago: show it where it would be by
		// now, not from the first pitch.
		err = ls.StartLate(ctx, prep.Setup, mode, pace, late)
	} else {
		err = s.d.Games.Start(ctx, prep.Setup, mode, pace)
	}
	if err != nil {
		return err
	}
	if mode == runner.ModeLive && s.d.Hub != nil {
		s.d.Hub.Describe(g.ID, realtime.GameInfo{
			Away: realtime.TeamInfoFrom(prep.Setup.Away.Team), Home: realtime.TeamInfoFrom(prep.Setup.Home.Team),
			ScheduledAt: formatTime(g.ScheduledAt),
		})
	}
	s.metrics.GameStarted(mode)
	s.log.Info("season game started", logging.Game(g.ID), "season", season, "game_day", g.GameDay, "mode", mode, "pace", pace,
		"late", s.clock.Now().Sub(g.ScheduledAt).Round(time.Second))
	return nil
}

// ---------------------------------------------------------------- recovery

// RecoverInProgress resumes every season game a crash or shutdown left in
// progress, through E3.4 recovery: live (at the season's pace) when it is
// still within its slot, fast otherwise; a paused season's games are
// paused again at once. A game recovery can't resume is marked failed and
// logged; the others carry on. Exhibitions are not touched. Run calls it;
// calling it again does nothing for games already running.
func (s *SeasonScheduler) RecoverInProgress(ctx context.Context) {
	if s.d.Recovery == nil {
		return
	}
	rows, err := s.d.Store.R.ListInProgressSeasonGames(ctx)
	if err != nil {
		s.log.Error("scheduler: in-progress games", "err", err)
		return
	}
	now := s.clock.Now()
	for _, row := range rows {
		if _, running := s.d.Games.Get(row.ID); running || row.SeasonID == nil {
			continue
		}
		season, err := s.d.Store.R.GetSeason(ctx, *row.SeasonID)
		if err != nil {
			s.log.Error("scheduler: recover", logging.Game(row.ID), "err", err)
			continue
		}
		cfg, err := parseConfig(season.ID, season.Config)
		if err != nil {
			s.log.Error("scheduler: recover", logging.Game(row.ID), "err", err)
			continue
		}
		at, _ := time.Parse(time.RFC3339, deref(row.ScheduledAt))
		mode, pace := s.modeFor(cfg, at, now, false)
		rep, err := s.d.Recovery.Recover(ctx, row.ID, mode, pace)
		switch {
		case err != nil:
			s.log.Error("scheduler: game not recovered", logging.Game(row.ID), "err", err)
		case rep.Outcome == games.OutcomeFailed:
			s.log.Error("scheduler: game can't be recovered; marked failed", logging.Game(row.ID), "reason", rep.Reason)
		default:
			if season.Status == StatusPaused {
				_ = s.d.Games.Pause(row.ID)
			}
			s.log.Info("season game recovered", logging.Game(row.ID), "outcome", rep.Outcome, "mode", rep.Mode)
		}
	}
}

// ---------------------------------------------------------------- finished games

// gameFinished runs (on the runner's goroutine) when a game's runner
// returns. E6.4 has already recorded a finished game and its standings;
// the manager has marked a broken one failed. This announces the next
// game-day once the current one is over, completes the season after its
// last game, and wakes the loop: a team may now be free to play.
func (s *SeasonScheduler) gameFinished(res runner.GameResult, err error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, runner.ErrClaimLost) {
		return // shutting down (recovered later), or someone else's start
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	g, gErr := s.d.Store.R.GetSeasonGame(ctx, res.GameID)
	if gErr != nil || g.SeasonID == nil || g.GameDay == nil {
		return // an exhibition, or gone
	}
	if err != nil {
		s.log.Error("season game ended without finishing", logging.Game(res.GameID), "status", g.Status, "err", err)
	}
	if err := s.afterGame(ctx, *g.SeasonID, int(*g.GameDay)); err != nil {
		s.log.Error("scheduler: after game", logging.Game(res.GameID), "err", err)
	}
	s.poke()
}

// afterGame publishes the next game-day's slot when every game of day is
// over (final, failed or aborted), exactly once, and completes the season
// when no game is left to play.
func (s *SeasonScheduler) afterGame(ctx context.Context, season SeasonID, day int) error {
	d := int64(day)
	open, err := s.d.Store.R.CountOpenGames(ctx, db.CountOpenGamesParams{SeasonID: &season, GameDay: d})
	if err != nil {
		return err
	}
	if open == 0 {
		if err := s.announce(ctx, season, day+1); err != nil {
			return err
		}
	}
	left, err := s.d.Store.R.CountOpenGames(ctx, db.CountOpenGamesParams{SeasonID: &season})
	if err != nil || left > 0 {
		return err
	}
	return s.complete(ctx, season)
}

// announce publishes the slot of game-day day, once per season and day.
func (s *SeasonScheduler) announce(ctx context.Context, season SeasonID, day int) error {
	key := fmt.Sprintf("%s/%d", season, day)
	s.mu.Lock()
	done := s.announced[key]
	s.announced[key] = true
	s.mu.Unlock()
	if done || s.d.Hub == nil {
		return nil
	}
	d := int64(day)
	rows, err := s.d.Store.R.ListGameDayGames(ctx, db.ListGameDayGamesParams{SeasonID: &season, GameDay: &d})
	if err != nil || len(rows) == 0 {
		return err // no game-day after the last one
	}
	slot := realtime.SlotInfo{GameDay: day, StartsAt: deref(rows[0].ScheduledAt), Games: make([]realtime.SlotMatchup, 0, len(rows))}
	for _, r := range rows {
		slot.Games = append(slot.Games, realtime.SlotMatchup{
			G:           r.ID,
			Away:        realtime.TeamInfo{ID: r.AwayID, Abbrev: r.AwayAbbrev, Colors: colors(r.AwayColors)},
			Home:        realtime.TeamInfo{ID: r.HomeID, Abbrev: r.HomeAbbrev, Colors: colors(r.HomeColors)},
			ScheduledAt: deref(r.ScheduledAt),
		})
	}
	s.d.Hub.PublishSlot(slot)
	s.log.Info("next slot announced", "season", season, "game_day", day, "starts_at", slot.StartsAt, "games", len(slot.Games))
	return nil
}

// complete moves a running or paused season with no games left to
// completed.
func (s *SeasonScheduler) complete(ctx context.Context, season SeasonID) error {
	row, err := s.d.Store.R.GetSeason(ctx, season)
	if err != nil {
		return err
	}
	if row.Status != StatusRunning && row.Status != StatusPaused {
		return nil
	}
	if err := s.setStatus(ctx, season, StatusCompleted); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.fastForward, season)
	hooks := slices.Clone(s.onCompleted)
	s.mu.Unlock()
	s.log.Info("season completed", "season", season)
	for _, fn := range hooks {
		fn(season)
	}
	return nil
}

// ---------------------------------------------------------------- service methods (E11.7)

// Start moves a scheduled season to running: its games start as their
// slots arrive (games already due catch up in fast mode).
func (s *SeasonScheduler) Start(ctx context.Context, season SeasonID) error {
	if err := s.transition(ctx, season, StatusScheduled, StatusRunning); err != nil {
		return err
	}
	s.poke()
	return nil
}

// Pause stops new starts for a running season and pauses its games that
// are running. Paused games keep their events; Resume carries on.
func (s *SeasonScheduler) Pause(ctx context.Context, season SeasonID) error {
	if err := s.transition(ctx, season, StatusRunning, StatusPaused); err != nil {
		return err
	}
	for _, id := range s.runningGames(season) {
		if err := s.d.Games.Pause(id); err != nil && !errors.Is(err, runner.ErrNotFound) {
			s.log.Warn("pause game", logging.Game(id), "err", err)
		}
	}
	return nil
}

// Resume undoes Pause: the paused games carry on and new games start again.
func (s *SeasonScheduler) Resume(ctx context.Context, season SeasonID) error {
	if err := s.transition(ctx, season, StatusPaused, StatusRunning); err != nil {
		return err
	}
	for _, id := range s.runningGames(season) {
		if err := s.d.Games.Resume(id); err != nil && !errors.Is(err, runner.ErrNotFound) {
			s.log.Warn("resume game", logging.Game(id), "err", err)
		}
	}
	s.poke()
	return nil
}

// SetPace changes a season's pace multiplier: stored in its config (games
// started from now on use it) and applied to its live games now. 0 means
// new games run in fast mode; games already live keep running live.
func (s *SeasonScheduler) SetPace(ctx context.Context, season SeasonID, pace float64) error {
	if pace < 0 || math.IsNaN(pace) || math.IsInf(pace, 0) {
		return fmt.Errorf("%w (got %v)", ErrBadPace, pace)
	}
	row, err := s.d.Store.R.GetSeason(ctx, season)
	if err != nil {
		return seasonNotFound(season, err)
	}
	cfg, err := parseConfig(season, row.Config)
	if err != nil {
		return err
	}
	cfg.PaceMultiplier = pace
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := s.d.Store.WriteTx(ctx, func(q *db.Queries) error {
		_, err := q.UpdateSeasonConfig(ctx, db.UpdateSeasonConfigParams{Config: string(raw), ID: season})
		return err
	}); err != nil {
		return fmt.Errorf("league: season %s pace: %w", season, err)
	}
	if pace == 0 {
		return nil
	}
	for _, id := range s.runningGames(season) {
		if err := s.d.Games.SetSpeed(id, pace); err != nil && !errors.Is(err, runner.ErrNotPaced) && !errors.Is(err, runner.ErrNotFound) {
			s.log.Warn("set game pace", logging.Game(id), "err", err)
		}
	}
	return nil
}

// ForceRun starts one scheduled season game now, whatever its slot time
// and season status, in mode (live or fast) at the season's pace. Its
// teams must have no earlier game left (ErrTeamBusy).
func (s *SeasonScheduler) ForceRun(ctx context.Context, gameID string, mode runner.Mode) error {
	if mode != runner.ModeLive && mode != runner.ModeFast {
		return fmt.Errorf("league: mode must be live or fast (got %q)", mode)
	}
	g, err := s.d.Store.R.GetSeasonGame(ctx, gameID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: game %s", store.ErrNotFound, gameID)
	}
	if err != nil {
		return err
	}
	if g.SeasonID == nil {
		return fmt.Errorf("%w: %s", ErrNotSeasonGame, gameID)
	}
	if g.Status != store.StatusScheduled {
		return fmt.Errorf("%w: %s is %s", ErrGameNotScheduled, gameID, g.Status)
	}
	season := *g.SeasonID
	row, err := s.d.Store.R.GetSeason(ctx, season)
	if err != nil {
		return err
	}
	cfg, err := parseConfig(season, row.Config)
	if err != nil {
		return err
	}
	until := farFuture
	rows, err := s.d.Store.R.ListStartableGames(ctx, db.ListStartableGamesParams{SeasonID: &season, Now: &until})
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.ID != gameID {
			continue
		}
		sg, err := startable(r)
		if err != nil {
			return err
		}
		pace := cfg.PaceMultiplier
		if mode == runner.ModeFast {
			pace = 0
		} else if pace == 0 {
			pace = 1
		}
		if err := s.start(ctx, season, cfg, sg, mode, pace); errors.Is(err, errClaimed) {
			return fmt.Errorf("%w: %s was started meanwhile", ErrGameNotScheduled, gameID)
		} else if err != nil {
			return err
		}
		return nil
	}
	return fmt.Errorf("%w: %s", ErrTeamBusy, gameID)
}

// FastForward runs every game of a season through game-day through (0:
// all remaining) in fast mode, in game-day order, as soon as its teams are
// free and the manager has room, whatever its slot time; later games keep
// their slots. It returns how many games that is (not yet over), and holds
// until the season completes or the process restarts. A season must be
// scheduled, running or paused; only a running one's games start.
func (s *SeasonScheduler) FastForward(ctx context.Context, season SeasonID, through int) (int, error) {
	if through < 0 {
		return 0, fmt.Errorf("%w: throughGameDay %d", ErrBadFastForward, through)
	}
	row, err := s.d.Store.R.GetSeason(ctx, season)
	if err != nil {
		return 0, seasonNotFound(season, err)
	}
	if row.Status != StatusRunning && row.Status != StatusPaused && row.Status != StatusScheduled {
		return 0, fmt.Errorf("%w: %s is %s", ErrBadTransition, season, row.Status)
	}
	if through == 0 {
		through = math.MaxInt32
	}
	n, err := s.d.Store.R.CountOpenGamesThrough(ctx, db.CountOpenGamesThroughParams{SeasonID: &season, GameDay: ptr(int64(through))})
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	s.fastForward[season] = max(s.fastForward[season], through)
	s.mu.Unlock()
	s.poke()
	return int(n), nil
}

// GamesBehind is how many games of running seasons were due but not started
// at the last tick.
func (s *SeasonScheduler) GamesBehind() int { return int(s.behind.Load()) }

// Healthy is the /readyz check: the loop has ticked within the last three
// poll intervals.
func (s *SeasonScheduler) Healthy(context.Context) error {
	last := s.lastTick.Load()
	if last == 0 {
		return errors.New("league: the scheduler has not ticked yet")
	}
	if ago := s.clock.Now().Sub(time.Unix(0, last)); ago > 3*s.d.Poll {
		return fmt.Errorf("league: the scheduler last ticked %v ago (poll interval %v)", ago.Round(time.Second), s.d.Poll)
	}
	return nil
}

// ---------------------------------------------------------------- helpers

func (s *SeasonScheduler) transition(ctx context.Context, season SeasonID, from, to string) error {
	row, err := s.d.Store.R.GetSeason(ctx, season)
	if err != nil {
		return seasonNotFound(season, err)
	}
	if row.Status == to {
		return nil // already there: a no-op
	}
	if row.Status != from {
		return fmt.Errorf("%w: %s is %s, not %s", ErrBadTransition, season, row.Status, from)
	}
	if err := s.setStatus(ctx, season, to); err != nil {
		return err
	}
	s.log.Info("season status", "season", season, "from", from, "to", to)
	return nil
}

func (s *SeasonScheduler) setStatus(ctx context.Context, season SeasonID, status string) error {
	return s.d.Store.WriteTx(ctx, func(q *db.Queries) error {
		_, err := q.UpdateSeasonStatus(ctx, db.UpdateSeasonStatusParams{Status: status, ID: season})
		return err
	})
}

// runningGames lists the manager's games of a season (IDs start with the
// season's, GameID).
func (s *SeasonScheduler) runningGames(season SeasonID) []string {
	var out []string
	for _, st := range s.d.Games.List() {
		if strings.HasPrefix(st.GameID, season+"-G") {
			out = append(out, st.GameID)
		}
	}
	return out
}

func startable(r db.ListStartableGamesRow) (StartableGame, error) {
	at, err := time.Parse(time.RFC3339, deref(r.ScheduledAt))
	if err != nil {
		return StartableGame{}, fmt.Errorf("scheduled_at %q: %w", deref(r.ScheduledAt), err)
	}
	day := 0
	if r.GameDay != nil {
		day = int(*r.GameDay)
	}
	return StartableGame{ID: r.ID, GameDay: day, Away: r.AwayTeamID, Home: r.HomeTeamID, ScheduledAt: at, Seed: uint64(r.Seed)}, nil
}

func parseConfig(season SeasonID, raw string) (SeasonConfig, error) {
	var c SeasonConfig
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return SeasonConfig{}, fmt.Errorf("league: season %s config: %w", season, err)
	}
	return c, nil
}

func seasonNotFound(season SeasonID, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: season %s", store.ErrNotFound, season)
	}
	return err
}

func colors(raw string) [2]string {
	var c [2]string
	_ = json.Unmarshal([]byte(raw), &c)
	return c
}

func formatTime(t time.Time) string { return t.UTC().Format(timeFormat) }

func ptr[T any](v T) *T { return &v }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// runningModes counts a season's games the manager is running, by mode.
func (s *SeasonScheduler) runningModes(season SeasonID) (live, fast int) {
	for _, id := range s.runningGames(season) {
		st, ok := s.d.Games.Get(id)
		switch {
		case !ok:
		case st.Mode == runner.ModeLive:
			live++
		default:
			fast++
		}
	}
	return live, fast
}
