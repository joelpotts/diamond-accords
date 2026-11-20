package league_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/games"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// ---------------------------------------------------------------- fakes

// clock is a hand-moved clock. The scheduler's loop isn't run with it:
// tests call Tick.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Set(t time.Time) {
	c.mu.Lock()
	c.now = t
	c.mu.Unlock()
}
func (c *clock) Add(d time.Duration) { c.Set(c.Now().Add(d)) }
func (c *clock) NewTimer(d time.Duration) runner.Timer {
	return runner.RealClock{}.NewTimer(d)
}

// start is one call to the fake manager's Start.
type start struct {
	id   string
	mode runner.Mode
	pace float64
	at   time.Time
}

// fakeGames is a runner manager whose games run until the test finishes
// them. Start claims the game as the real runner does (scheduled to
// in_progress); finish marks it final and reports it.
type fakeGames struct {
	t       *testing.T
	st      *store.Store
	clock   *clock
	max     int
	mu      sync.Mutex
	running map[string]*fakeRun
	starts  []start
	lates   map[string]time.Duration // StartLate's elapsed, by game
	cbs     []func(runner.GameResult, error)
}

type fakeRun struct {
	mode   runner.Mode
	paused bool
	pace   float64
}

func newFakeGames(t *testing.T, st *store.Store, c *clock, slots int) *fakeGames {
	return &fakeGames{t: t, st: st, clock: c, max: slots, running: map[string]*fakeRun{}}
}

func (f *fakeGames) Start(ctx context.Context, setup engine.Setup, mode runner.Mode, pace float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running[setup.GameID] != nil {
		return runner.ErrAlreadyRunning
	}
	if len(f.running) >= f.max {
		return runner.ErrAtCapacity
	}
	if err := f.st.MarkInProgress(ctx, setup.GameID, f.clock.Now()); err != nil {
		return err
	}
	f.running[setup.GameID] = &fakeRun{mode: mode, pace: pace}
	f.starts = append(f.starts, start{setup.GameID, mode, pace, f.clock.Now()})
	return nil
}

// StartLate is Start for a live game that began late, as the runner
// manager's is; it records how late.
func (f *fakeGames) StartLate(ctx context.Context, setup engine.Setup, mode runner.Mode, pace float64, elapsed time.Duration) error {
	if err := f.Start(ctx, setup, mode, pace); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.lates == nil {
		f.lates = map[string]time.Duration{}
	}
	f.lates[setup.GameID] = elapsed
	return nil
}

func (f *fakeGames) control(id string, fn func(*fakeRun) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.running[id]
	if r == nil {
		return runner.ErrNotFound
	}
	return fn(r)
}

func (f *fakeGames) Pause(id string) error {
	return f.control(id, func(r *fakeRun) error { r.paused = true; return nil })
}
func (f *fakeGames) Resume(id string) error {
	return f.control(id, func(r *fakeRun) error { r.paused = false; return nil })
}
func (f *fakeGames) SetSpeed(id string, pace float64) error {
	return f.control(id, func(r *fakeRun) error {
		if r.mode != runner.ModeLive {
			return runner.ErrNotPaced
		}
		r.pace = pace
		return nil
	})
}
func (f *fakeGames) Get(id string) (runner.Status, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running[id] == nil {
		return runner.Status{}, false
	}
	return runner.Status{GameID: id}, true
}
func (f *fakeGames) List() []runner.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []runner.Status
	for _, id := range slices.Sorted(mapKeys(f.running)) {
		out = append(out, runner.Status{GameID: id})
	}
	return out
}
func (f *fakeGames) OnFinished(fn func(runner.GameResult, error)) { f.cbs = append(f.cbs, fn) }

// finish ends every running game (or the ones named): final in the store,
// then the callbacks, as the manager does.
func (f *fakeGames) finish(ids ...string) {
	f.t.Helper()
	f.mu.Lock()
	if len(ids) == 0 {
		ids = slices.Sorted(mapKeys(f.running))
	}
	for _, id := range ids {
		delete(f.running, id)
	}
	cbs := slices.Clone(f.cbs)
	f.mu.Unlock()
	for _, id := range ids {
		if _, err := f.st.W.UpdateGameStatus(context.Background(), db.UpdateGameStatusParams{Status: store.StatusFinal, ID: id}); err != nil {
			f.t.Fatal(err)
		}
		for _, cb := range cbs {
			cb(runner.GameResult{GameID: id, Status: store.StatusFinal}, nil)
		}
	}
}

func (f *fakeGames) startsOf() []start {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.starts)
}

func (f *fakeGames) runningIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(mapKeys(f.running))
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// board records the scheduler's slot messages and tile descriptions.
type board struct {
	mu    sync.Mutex
	slots []realtime.SlotInfo
	info  map[string]realtime.GameInfo
}

func (b *board) Describe(id string, info realtime.GameInfo) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.info == nil {
		b.info = map[string]realtime.GameInfo{}
	}
	b.info[id] = info
}
func (b *board) PublishSlot(s realtime.SlotInfo) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.slots = append(b.slots, s)
}

// ---------------------------------------------------------------- harness

type harness struct {
	st     *store.Store
	clock  *clock
	games  *fakeGames
	board  *board
	sched  *league.SeasonScheduler
	season league.SeasonID
	cfg    league.SeasonConfig
	logs   *bytes.Buffer
}

// builder is the real setup builder over the test store.
func builder(t *testing.T, st *store.Store) *games.Builder {
	t.Helper()
	c, err := simcfg.Load(filepath.Join(storetest.Root(t), "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return &games.Builder{Store: st, Constants: c}
}

// newHarness creates the dev season (6 teams, 20 game-days two minutes
// apart) and a scheduler with a fake manager of max slots, at the
// season's start.
func newHarness(t *testing.T, slots int) *harness {
	t.Helper()
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 6, 2, 1)
	cfg := league.Dev()
	ctx := context.Background()
	season, err := league.CreateSeason(ctx, st, cfg, league.CreateOptions{RosterFrom: storetest.Season, Scheduler: league.ScheduleWith(schedule.Games, nil)})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{st: st, clock: &clock{now: cfg.StartsAt}, board: &board{}, season: season, cfg: cfg, logs: &bytes.Buffer{}}
	h.games = newFakeGames(t, st, h.clock, slots)
	h.sched = league.NewSeasonScheduler(league.SchedulerDeps{
		Store: st, Games: h.games, Setups: league.BuilderSetups{Builder: builder(t, st)}, Hub: h.board,
		Clock: h.clock, Logger: slog.New(slog.NewTextHandler(h.logs, nil)),
	})
	return h
}

func (h *harness) tick(t *testing.T) {
	t.Helper()
	if err := h.sched.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) status(t *testing.T) string {
	t.Helper()
	row, err := h.st.R.GetSeason(context.Background(), h.season)
	if err != nil {
		t.Fatal(err)
	}
	return row.Status
}

func (h *harness) games_(t *testing.T) []db.ListSeasonGamesRow {
	t.Helper()
	rows, err := h.st.R.ListSeasonGames(context.Background(), &h.season)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func scheduledAt(t *testing.T, s *string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// ---------------------------------------------------------------- the tests

// The dev season runs to completed: every game starts exactly once, on time
// (within one poll interval of its slot) and live, games of a team never
// overlap, and each finished game-day announces the next exactly once.
func TestSchedulerRunsADevSeason(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	h.tick(t)
	if len(h.games.startsOf()) != 0 {
		t.Fatal("a season that is scheduled but not running started games")
	}
	if err := h.sched.Start(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	poll := 10 * time.Second
	end := h.cfg.StartsAt.Add(time.Duration(h.cfg.GameDays()) * h.cfg.SlotLength.D())
	for h.clock.Now().Before(end.Add(time.Minute)) {
		h.tick(t)
		// Games end a little before the next slot.
		if h.clock.Now().Sub(h.cfg.StartsAt)%h.cfg.SlotLength.D() == time.Minute {
			h.games.finish()
		}
		h.clock.Add(poll)
	}
	h.games.finish()

	rows := h.games_(t)
	byID := map[string]db.ListSeasonGamesRow{}
	for _, r := range rows {
		byID[r.ID] = r
		if r.Status != store.StatusFinal {
			t.Errorf("%s is %s", r.ID, r.Status)
		}
	}
	starts := h.games.startsOf()
	if len(starts) != len(rows) || len(rows) != 60 {
		t.Fatalf("%d starts for %d games", len(starts), len(rows))
	}
	seen := map[string]bool{}
	for _, s := range starts {
		if seen[s.id] {
			t.Errorf("%s started twice", s.id)
		}
		seen[s.id] = true
		at := scheduledAt(t, byID[s.id].ScheduledAt)
		if late := s.at.Sub(at); late < 0 || late >= poll {
			t.Errorf("%s started %v after its slot", s.id, late)
		}
		if s.mode != runner.ModeLive || s.pace != h.cfg.PaceMultiplier {
			t.Errorf("%s started %s at pace %v", s.id, s.mode, s.pace)
		}
		if info := h.board.info[s.id]; info.ScheduledAt != *byID[s.id].ScheduledAt || info.Home.ID != byID[s.id].HomeTeamID {
			t.Errorf("%s tile %+v", s.id, info)
		}
	}
	if got := h.status(t); got != league.StatusCompleted {
		t.Errorf("season is %s, want completed", got)
	}
	// One slot message per game-day after the first: the next day's
	// number, start and its three matchups.
	if len(h.board.slots) != 19 {
		t.Fatalf("%d slot messages, want 19", len(h.board.slots))
	}
	for i, s := range h.board.slots {
		want, _ := h.cfg.SlotTime(i + 2)
		if s.GameDay != i+2 || s.StartsAt != want.Format(time.RFC3339) || len(s.Games) != 3 || s.Games[0].Away.Abbrev == "" || s.Games[0].Away.Colors[0] == "" {
			t.Errorf("slot %d: %+v", i, s)
		}
	}
	if h.sched.GamesBehind() != 0 {
		t.Errorf("%d games behind", h.sched.GamesBehind())
	}
}

// No team ever plays two games at once: a team's next game waits for its
// previous one, even when its slot has come.
func TestSchedulerWaitsForATeamsPreviousGame(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	if err := h.sched.Start(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	h.tick(t)
	if n := len(h.games.runningIDs()); n != 3 {
		t.Fatalf("%d games running on day 1, want 3", n)
	}
	// Day 2's slot comes, but day 1 isn't over: nothing new starts.
	h.clock.Add(h.cfg.SlotLength.D())
	h.tick(t)
	if n := len(h.games.startsOf()); n != 3 {
		t.Fatalf("%d games started while day 1 still runs", n)
	}
	// One day-1 game ends: only the day-2 games of free teams may start.
	first := h.games.runningIDs()[0]
	h.games.finish(first)
	h.tick(t)
	busy := map[string]bool{}
	for _, id := range h.games.runningIDs() {
		g, _ := h.st.R.GetSeasonGame(ctx, id)
		for _, team := range []string{g.AwayTeamID, g.HomeTeamID} {
			if busy[team] {
				t.Fatalf("%s plays two games at once", team)
			}
			busy[team] = true
		}
	}
}

// After downtime the missed game-days run in fast mode in game-day order,
// and once those teams are clear the current slot runs live.
func TestSchedulerCatchesUp(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	if err := h.sched.Start(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	h.tick(t) // day 1 starts live
	h.games.finish()
	// The scheduler is down for three game-days; it comes back 30 s into
	// day 5's slot.
	h.clock.Add(4*h.cfg.SlotLength.D() + 30*time.Second)
	for range 10 {
		h.tick(t)
		h.games.finish()
	}
	days := map[string]int{}
	for _, r := range h.games_(t) {
		days[r.ID] = int(*r.GameDay)
	}
	last := 0
	for _, s := range h.games.startsOf() {
		d := days[s.id]
		if d < last {
			t.Errorf("%s (day %d) started after a day-%d game", s.id, d, last)
		}
		last = d
		want := runner.ModeFast
		if d == 1 || d == 5 {
			want = runner.ModeLive
		}
		if s.mode != want {
			t.Errorf("%s (day %d) ran %s, want %s", s.id, d, s.mode, want)
		}
	}
	if n := len(h.games.startsOf()); n != 15 {
		t.Errorf("%d games started, want days 1 to 5 (15)", n)
	}
	h.tick(t)
	if h.sched.GamesBehind() != 0 {
		t.Errorf("%d games behind after catching up", h.sched.GamesBehind())
	}
}

// A live game that starts well into its slot is started partway through
// (StartLate, with how late it is); one that starts on time, or a few
// seconds late, from the first pitch; a game later than the catch-up
// threshold is fast, not live at all.
func TestSchedulerStartsALateGamePartwayThrough(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	if err := h.sched.Start(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	h.tick(t) // day 1, on time
	h.games.finish()
	if len(h.games.lates) != 0 {
		t.Fatalf("on-time games started late: %v", h.games.lates)
	}
	// Back after downtime, a third of the way into day 5's slot.
	third := h.cfg.SlotLength.D() / 3
	h.clock.Add(4*h.cfg.SlotLength.D() + third)
	for range 10 {
		h.tick(t)
		h.games.finish()
	}
	days := map[string]int{}
	for _, r := range h.games_(t) {
		days[r.ID] = int(*r.GameDay)
	}
	for _, s := range h.games.startsOf() {
		elapsed, late := h.games.lates[s.id]
		switch days[s.id] {
		case 5:
			if !late || elapsed < third || elapsed > third+h.cfg.SlotLength.D()/10 || s.mode != runner.ModeLive {
				t.Errorf("day 5 %s: live=%v late=%v elapsed %v, want live and about %v late", s.id, s.mode == runner.ModeLive, late, elapsed, third)
			}
		default:
			if late {
				t.Errorf("day %d %s was started late (%v), want from the start", days[s.id], s.id, elapsed)
			}
		}
	}
}

// With two slots and three due games, two start and the third waits for a
// free slot. Tick never blocks.
func TestSchedulerAtCapacity(t *testing.T) {
	h := newHarness(t, 2)
	ctx := context.Background()
	if err := h.sched.Start(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	h.tick(t)
	if n := len(h.games.startsOf()); n != 2 {
		t.Fatalf("%d started, want 2", n)
	}
	if h.sched.GamesBehind() != 1 {
		t.Errorf("%d behind, want 1", h.sched.GamesBehind())
	}
	h.games.finish(h.games.runningIDs()[0])
	h.tick(t)
	if n := len(h.games.startsOf()); n != 3 {
		t.Fatalf("%d started after a slot freed, want 3", n)
	}
}

// A second scheduler on the same database (a restart, or a second
// instance) never starts a game the first one started.
func TestSchedulerNeverStartsAGameTwice(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	if err := h.sched.Start(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	h.tick(t)
	other := newFakeGames(t, h.st, h.clock, 10)
	second := league.NewSeasonScheduler(league.SchedulerDeps{
		Store: h.st, Games: other, Setups: league.BuilderSetups{Builder: builder(t, h.st)}, Clock: h.clock,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err := second.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(other.startsOf()); n != 0 {
		t.Fatalf("the second scheduler started %d games", n)
	}
	// Forcing an in-progress game is refused too.
	if err := second.ForceRun(ctx, h.games.runningIDs()[0], runner.ModeFast); !errors.Is(err, league.ErrGameNotScheduled) {
		t.Errorf("force-run of a running game: %v", err)
	}
}

func TestSchedulerPauseAndResume(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	if err := h.sched.Pause(ctx, h.season); !errors.Is(err, league.ErrBadTransition) {
		t.Errorf("pausing a season that isn't running: %v", err)
	}
	if err := h.sched.Start(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	h.tick(t)
	if err := h.sched.Pause(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	for _, id := range h.games.runningIDs() {
		if !h.games.running[id].paused {
			t.Errorf("%s not paused", id)
		}
	}
	h.games.finish()
	h.clock.Add(h.cfg.SlotLength.D())
	h.tick(t)
	if n := len(h.games.startsOf()); n != 3 {
		t.Fatalf("%d games started while paused", n)
	}
	if err := h.sched.Resume(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	h.tick(t)
	if n := len(h.games.startsOf()); n != 6 {
		t.Fatalf("%d games started after resuming, want 6", n)
	}
}

func TestSchedulerSetPace(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	if err := h.sched.Start(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	h.tick(t)
	if err := h.sched.SetPace(ctx, h.season, 2); err != nil {
		t.Fatal(err)
	}
	for _, id := range h.games.runningIDs() {
		if p := h.games.running[id].pace; p != 2 {
			t.Errorf("%s pace %v", id, p)
		}
	}
	cfg, err := league.LoadConfig(ctx, h.st, h.season)
	if err != nil || cfg.PaceMultiplier != 2 {
		t.Errorf("stored pace %v (%v)", cfg.PaceMultiplier, err)
	}
	if err := h.sched.SetPace(ctx, h.season, -1); !errors.Is(err, league.ErrBadPace) {
		t.Errorf("negative pace: %v", err)
	}
}

func TestSchedulerForceRunAndFastForward(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	rows := h.games_(t)
	// Day 1 games may be forced before the season starts; a day-2 game
	// can't, its teams have day-1 games left.
	if err := h.sched.ForceRun(ctx, rows[0].ID, runner.ModeFast); err != nil {
		t.Fatal(err)
	}
	if err := h.sched.ForceRun(ctx, rows[3].ID, runner.ModeLive); !errors.Is(err, league.ErrTeamBusy) {
		t.Errorf("force-run of a day-2 game: %v", err)
	}
	if s := h.games.startsOf(); len(s) != 1 || s[0].id != rows[0].ID || s[0].mode != runner.ModeFast {
		t.Fatalf("starts %+v", s)
	}
	h.games.finish()
	// Fast-forward: every remaining game runs fast, as soon as its teams
	// are free, without waiting for its slot.
	if err := h.sched.Start(ctx, h.season); err != nil {
		t.Fatal(err)
	}
	if n, err := h.sched.FastForward(ctx, h.season, 0); err != nil || n != 59 {
		t.Fatalf("fast-forward of %d games (%v), want 59", n, err)
	}
	for range 25 {
		h.tick(t)
		h.games.finish()
	}
	starts := h.games.startsOf()
	if len(starts) != 60 {
		t.Fatalf("%d started, want 60", len(starts))
	}
	for _, s := range starts[1:] {
		if s.mode != runner.ModeFast || !s.at.Equal(h.cfg.StartsAt) {
			t.Fatalf("%s ran %s at %v", s.id, s.mode, s.at)
		}
	}
	if got := h.status(t); got != league.StatusCompleted {
		t.Errorf("season %s", got)
	}
}

func TestSchedulerHealth(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	if err := h.sched.Healthy(ctx); err == nil {
		t.Error("healthy before the first tick")
	}
	h.tick(t)
	if err := h.sched.Healthy(ctx); err != nil {
		t.Error(err)
	}
	h.clock.Add(31 * time.Second) // three poll intervals and a bit
	if err := h.sched.Healthy(ctx); err == nil {
		t.Error("healthy 31 s after the last tick")
	}
}

// fakeRecoverer records what recovery was asked to do.
type fakeRecoverer struct {
	calls   map[string]runner.Mode
	outcome string
}

func (f *fakeRecoverer) Recover(_ context.Context, id string, mode runner.Mode, _ float64) (games.RecoveryReport, error) {
	f.calls[id] = mode
	return games.RecoveryReport{GameID: id, Mode: mode, Outcome: f.outcome, Reason: "determinism_mismatch at seq 7"}, nil
}

// Games left in progress are recovered live within their slot and fast
// after it; one that can't be recovered is logged with its game ID.
func TestSchedulerRecoversInProgressGames(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	rows := h.games_(t)
	late, onTime := rows[0].ID, rows[3].ID // day 1 and day 2
	for _, id := range []string{late, onTime} {
		if err := h.st.MarkInProgress(ctx, id, h.clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
	rec := &fakeRecoverer{calls: map[string]runner.Mode{}, outcome: games.OutcomeResumed}
	h.clock.Set(scheduledAt(t, rows[3].ScheduledAt).Add(30 * time.Second))
	s := league.NewSeasonScheduler(league.SchedulerDeps{
		Store: h.st, Games: h.games, Setups: league.BuilderSetups{Builder: builder(t, h.st)}, Recovery: rec,
		Clock: h.clock, Logger: slog.New(slog.NewTextHandler(h.logs, nil)),
	})
	s.RecoverInProgress(ctx)
	if rec.calls[late] != runner.ModeFast || rec.calls[onTime] != runner.ModeLive {
		t.Errorf("recovery modes %v", rec.calls)
	}
	rec.outcome = games.OutcomeFailed
	clear(rec.calls)
	s.RecoverInProgress(ctx)
	if !bytes.Contains(h.logs.Bytes(), []byte("level=ERROR")) || !bytes.Contains(h.logs.Bytes(), []byte("game_id="+late)) {
		t.Errorf("no error logged with the game id:\n%s", h.logs)
	}
}
