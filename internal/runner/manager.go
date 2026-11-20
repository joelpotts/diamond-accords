package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/logging"
)

// Manager errors.
var (
	ErrAtCapacity     = errors.New("runner: at the concurrent game limit")
	ErrAlreadyRunning = errors.New("runner: game already running")
	ErrNotFound       = errors.New("runner: no such running game")
	ErrShuttingDown   = errors.New("runner: shutting down")
)

// Factory builds the runner for a game. fromSeq is 0 for a new game and the
// last stored seq when resuming one (E3.4). The manager passes the runner
// its own context; the factory must not start it.
type Factory func(setup engine.Setup, mode Mode, pace float64, fromSeq int64) (*Runner, error)

// Metrics receives the manager's numbers (E14.1 wires Prometheus). Calls
// are made outside the manager's lock.
type Metrics interface {
	GamesRunning(n int)
	StartRejected(reason string) // "at_capacity", "already_running", "shutting_down"
}

type noMetrics struct{}

func (noMetrics) GamesRunning(int)     {}
func (noMetrics) StartRejected(string) {}

// ManagerOption configures a Manager.
type ManagerOption func(*Manager)

// WithMetrics reports to m.
func WithMetrics(m Metrics) ManagerOption { return func(mg *Manager) { mg.metrics = m } }

type handle struct{ r *Runner }

// Manager owns every running game: at most max at once, one goroutine
// each, controlled by game ID (§10.5). The scheduler (E11.4), admin
// endpoints (E3.5, E11.7), recovery (E3.4) and shutdown (E14.2) all go
// through it. Safe for concurrent use.
type Manager struct {
	max     int
	factory Factory
	lc      Lifecycle
	log     *slog.Logger
	metrics Metrics

	// Runners live under root, never under a caller's (e.g. an HTTP
	// request's) context, which ends as soon as Start returns.
	root   context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu       sync.Mutex
	runners  map[string]*handle // a game holds a slot exactly while it is here
	closing  bool
	finished []func(GameResult, error)
}

// NewManager returns a manager for up to maxGames concurrent games
// (MAX_CONCURRENT_GAMES). lc is used to mark broken games failed.
func NewManager(maxGames int, f Factory, lc Lifecycle, log *slog.Logger, opts ...ManagerOption) *Manager {
	if log == nil {
		log = slog.Default()
	}
	root, cancel := context.WithCancel(context.Background())
	m := &Manager{
		max: maxGames, factory: f, lc: lc, log: log, metrics: noMetrics{},
		root: root, cancel: cancel, runners: map[string]*handle{},
	}
	for _, o := range opts {
		o(m)
	}
	return m
}

// OnFinished registers fn, called once per game when its Run returns, with
// the result and Run's error (nil for a finished game). The result always
// carries GameID; the rest is empty when err is not nil. The game's slot is
// already free, so fn may start another game. Panics in fn are logged.
func (m *Manager) OnFinished(fn func(GameResult, error)) {
	m.mu.Lock()
	m.finished = append(m.finished, fn)
	m.mu.Unlock()
}

// Start begins a new game in the background and returns at once. It
// returns ErrAtCapacity when every slot is taken (never waiting for one),
// ErrAlreadyRunning for a game ID that is running, ErrShuttingDown after
// Shutdown, or the factory's error. ctx is only for the call itself; the
// game runs under the manager's own context.
func (m *Manager) Start(ctx context.Context, setup engine.Setup, mode Mode, pace float64) error {
	return m.start(ctx, setup, mode, pace, 0)
}

// StartResume is Start for a game resuming after a crash (E3.4): the
// factory receives fromSeq, the last stored seq.
func (m *Manager) StartResume(ctx context.Context, setup engine.Setup, fromSeq int64, mode Mode, pace float64) error {
	return m.start(ctx, setup, mode, pace, fromSeq)
}

// StartLate is Start for a game whose slot began elapsed ago: it plays live
// but catches up first (Runner.CatchUp), so it shows where the game would be
// by now.
func (m *Manager) StartLate(ctx context.Context, setup engine.Setup, mode Mode, pace float64, elapsed time.Duration) error {
	return m.start(ctx, setup, mode, pace, 0, elapsed)
}

func (m *Manager) start(ctx context.Context, setup engine.Setup, mode Mode, pace float64, fromSeq int64, catchUp ...time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	id := setup.GameID
	h, n, err := m.admit(setup, mode, pace, fromSeq)
	if err != nil {
		if reason := rejectReason(err); reason != "" {
			m.metrics.StartRejected(reason)
		}
		return err
	}
	m.metrics.GamesRunning(n)
	for _, d := range catchUp {
		h.r.CatchUp(d) // before the goroutine starts: the runner isn't running yet
	}

	go func() {
		defer m.wg.Done()
		res, err := m.run(h)
		m.finish(id, h, res, err)
	}()
	m.log.Info("game starting", logging.Game(id), "mode", mode, "pace", pace, "from_seq", fromSeq)
	return nil
}

// admit checks and takes a slot, under one lock so two Starts of the same
// game can't both succeed. The factory runs under the lock too: it only
// builds the engine and narrator (no I/O), and a game must never be visible
// in the map without its runner.
func (m *Manager) admit(setup engine.Setup, mode Mode, pace float64, fromSeq int64) (*handle, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case m.closing:
		return nil, 0, ErrShuttingDown
	case m.runners[setup.GameID] != nil:
		return nil, 0, fmt.Errorf("%w: %s", ErrAlreadyRunning, setup.GameID)
	case len(m.runners) >= m.max:
		return nil, 0, fmt.Errorf("%w (%d)", ErrAtCapacity, m.max)
	}
	r, err := m.factory(setup, mode, pace, fromSeq)
	if err != nil {
		return nil, 0, fmt.Errorf("runner: start %s: %w", setup.GameID, err)
	}
	h := &handle{r: r}
	m.runners[setup.GameID] = h
	// Under the lock, so Shutdown (which sets closing under it) can't start
	// waiting between this game being admitted and being counted.
	m.wg.Add(1)
	return h, len(m.runners), nil
}

func rejectReason(err error) string {
	switch {
	case errors.Is(err, ErrAtCapacity):
		return "at_capacity"
	case errors.Is(err, ErrAlreadyRunning):
		return "already_running"
	case errors.Is(err, ErrShuttingDown):
		return "shutting_down"
	}
	return ""
}

// run runs the game, turning a panic that escapes Run into an error.
func (m *Manager) run(h *handle) (res GameResult, err error) {
	defer func() {
		if p := recover(); p != nil {
			m.log.Error("runner: panic outside Run's recovery", logging.Game(h.r.setup.GameID),
				"panic", p, "stack", string(debug.Stack()))
			err = fmt.Errorf("%w: %v", ErrPanic, p)
		}
	}()
	return h.r.Run(m.root)
}

// finish frees the slot, records how the game ended, then tells the
// callbacks.
func (m *Manager) finish(id string, h *handle, res GameResult, err error) {
	m.mu.Lock()
	if m.runners[id] == h {
		delete(m.runners, id)
	}
	n := len(m.runners)
	callbacks := slices.Clone(m.finished)
	m.mu.Unlock()
	res.GameID = id // Run returns an empty result on error; callbacks still need the ID
	m.metrics.GamesRunning(n)

	m.record(id, err)

	for _, fn := range callbacks {
		m.callback(id, fn, res, err)
	}
}

func (m *Manager) callback(id string, fn func(GameResult, error), res GameResult, err error) {
	defer func() {
		if p := recover(); p != nil {
			m.log.Error("OnFinished callback panicked", logging.Game(id), "panic", p, "stack", string(debug.Stack()))
		}
	}()
	fn(res, err)
}

// record stores how a game that stopped early ended. A finished game
// (err nil) was already finalized by Run. A cancelled one (Shutdown) is
// left in_progress so recovery (E3.4) resumes it. An admin Abort is marked
// aborted: deliberate, never recovered. Anything else broke and is marked
// failed for a human to look at.
func (m *Manager) record(id string, err error) {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return
	}
	// Someone else started this game first (another scheduler pass, a
	// second instance): it is theirs, and this runner wrote nothing.
	if errors.Is(err, ErrClaimLost) {
		m.log.Info("game already claimed; not started", logging.Game(id))
		return
	}
	// The game's context is over; use a fresh, bounded one.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if errors.Is(err, ErrAborted) {
		if mErr := m.lc.MarkAborted(ctx, id); mErr != nil {
			m.log.Error("mark game aborted", logging.Game(id), "err", mErr)
		}
		return
	}
	reason := strings.TrimPrefix(err.Error(), "runner: ")
	if mErr := m.lc.MarkFailed(ctx, id, reason); mErr != nil {
		m.log.Error("mark game failed", logging.Game(id), "reason", reason, "err", mErr)
	}
}

// ---------------------------------------------------------------- control

func (m *Manager) get(id string) (*handle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := m.runners[id]
	if h == nil {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return h, nil
}

// Pause pauses a running game.
func (m *Manager) Pause(id string) error {
	h, err := m.get(id)
	if err == nil {
		h.r.Pause()
	}
	return err
}

// Resume resumes a paused game.
func (m *Manager) Resume(id string) error {
	h, err := m.get(id)
	if err == nil {
		h.r.Resume()
	}
	return err
}

// SetSpeed changes a game's pace (ErrNotPaced for fast or headless games).
func (m *Manager) SetSpeed(id string, pace float64) error {
	h, err := m.get(id)
	if err != nil {
		return err
	}
	return h.r.SetSpeed(pace)
}

// Abort stops a game. It is then marked aborted (not failed): recovery
// won't restart it and it doesn't count.
func (m *Manager) Abort(id string) error {
	h, err := m.get(id)
	if err == nil {
		h.r.Abort()
	}
	return err
}

// Get returns one running game's status.
func (m *Manager) Get(id string) (Status, bool) {
	h, err := m.get(id)
	if err != nil {
		return Status{}, false
	}
	return h.r.Status(), true
}

// List returns every running game, sorted by game ID.
func (m *Manager) List() []Status {
	m.mu.Lock()
	out := make([]Status, 0, len(m.runners))
	for _, h := range m.runners {
		out = append(out, h.r.Status())
	}
	m.mu.Unlock()
	slices.SortFunc(out, func(a, b Status) int { return strings.Compare(a.GameID, b.GameID) })
	return out
}

// Running is the number of games holding a slot.
func (m *Manager) Running() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.runners)
}

// Shutdown refuses new games, cancels every running one and waits for
// their goroutines, or for ctx to end. Cancelled runners flush their sinks
// (E3.1) and their games stay in_progress, for recovery (E3.4) on the next
// start.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.closing = true
	m.mu.Unlock()
	m.cancel()

	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("runner: shutdown: %d games still stopping: %w", m.Running(), ctx.Err())
	}
}
