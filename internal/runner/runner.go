// Package runner drives one game: it pulls events from the engine,
// narrates them, gives each a display time, stores and publishes them, and
// waits between them so viewers see about one event a second (D1, §10.1).
// The engine stays fast and pure; time, I/O and pacing all live here.
package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/narration"
)

// Errors Run returns. Anything other than ErrAborted or a context error
// means the game broke: the manager (E3.2) marks it failed.
var (
	ErrAborted = errors.New("runner: game aborted")
	ErrPanic   = errors.New("runner: panic")
	ErrSink    = errors.New("runner: event sink failed")
)

// Sink retries. A sink error is retried with backoff (200 ms, 400 ms), and
// after sinkAttempts failures in a row the game fails rather than carry on
// with a hole in its event log.
const (
	sinkAttempts  = 3
	sinkRetryBase = 200 * time.Millisecond
	flushTimeout  = 10 * time.Second
)

// State is a runner's lifecycle state.
type State string

// States.
const (
	StateRunning  State = "running"
	StatePaused   State = "paused"
	StateFinished State = "finished"
	StateAborted  State = "aborted" // Abort or context cancel
	StateFailed   State = "failed"  // engine error, panic, sink failure
)

// Status is a snapshot of a runner.
type Status struct {
	GameID    string
	Mode      Mode
	State     State
	LastSeq   int64
	Pace      float64
	StartedAt time.Time
}

// Deps are the runner's collaborators. Sink, Publisher, Lifecycle and one
// of Narration or NewNarrator are required.
type Deps struct {
	Sink      EventSink
	Publisher Publisher
	Lifecycle Lifecycle

	// Narration is the template library; the runner builds the game's
	// narrator on the game's own narration RNG stream. NarrationOptions
	// zero means narration.DefaultOptions().
	Narration        narration.LibrarySource
	NarrationOptions narration.Options
	// NewNarrator, if set, replaces that (tests).
	NewNarrator func(engine.Setup) Narrator
	// NewEngine, if set, replaces engine.New (tests).
	NewEngine func(engine.Setup) (Engine, error)

	OnFinished func(GameResult) // optional; called after Finalize succeeds
	Clock      Clock            // nil: RealClock
	Logger     *slog.Logger     // nil: slog.Default()
}

// Options tune one game.
type Options struct {
	// Mode picks the wiring preset (mode.go); empty means live. Fast and
	// headless force Pace to 0 and replace unused ports with no-ops.
	Mode Mode
	// Pace multiplies every wait: 1.0 live, 0.5 twice as fast, 0 no waiting
	// (backfills, tests). Envelopes always store the unscaled displayMs.
	Pace float64
	// Pacing is the display-time table; zero means DefaultPacing().
	Pacing PacingConfig
	// KeepEvents returns the full log in GameResult.Events.
	KeepEvents bool
	// Resume, when set, continues a game that crashed after storing events
	// up to Resume.Through (E3.4).
	Resume *Resume
}

// Resume is how a runner picks up a crashed game. It plays the game from
// the start with the same engine, narrator and RNG streams (so they're in
// exactly the state they were), but the events up to Through were stored
// already: each is checked with Verify and not stored, published or paced.
// From Through+1 the game carries on normally, in the runner's mode.
type Resume struct {
	Through int64
	// Verify checks a regenerated event against the stored one. An error
	// stops the game (it's wrapped in ErrDeterminism): nothing after a
	// diverged event is written.
	Verify func(events.Envelope) error
	// Restore, when set, gets the last RestoreEvents regenerated envelopes
	// at the hand-off (the hub primes its ring with them).
	Restore func(recent []events.Envelope)
}

// RestoreEvents is how many envelopes Resume.Restore gets: the game
// snapshot's 50.
const RestoreEvents = 50

// ErrDeterminism: a resumed game regenerated an event that differs from
// the stored one (a determinism bug). Its text starts the failure reason:
// "determinism_mismatch at seq 41: ...".
var ErrDeterminism = errors.New("determinism_mismatch")

type ctrlKind uint8

const (
	ctrlPause ctrlKind = iota
	ctrlResume
	ctrlSpeed
	ctrlAbort
)

type control struct {
	kind ctrlKind
	pace float64
}

// Runner drives one game. Create it with New, call Run once (it blocks
// until the game ends), and control it from any goroutine with Pause,
// Resume, SetSpeed and Abort.
type Runner struct {
	setup engine.Setup
	deps  Deps
	opts  Options
	clock Clock
	log   *slog.Logger
	eng   Engine
	nar   Narrator

	hookDiags int          // hook diagnostics already logged
	budget    customBudget // custom events' display time so far (E8.3)

	ctrl    chan control
	done    chan struct{}
	started atomic.Bool

	// skipLeft is display time (unscaled, as stored in displayMs) still to
	// skip: events are stored and published at once, without waiting, until
	// it is used up (CatchUp).
	skipLeft time.Duration

	// Owned by the Run goroutine.
	pace   float64
	paused bool
	timer  Timer
	prev   events.StateSnapshot // state before the next event
	last   events.Envelope
	kept   []events.Envelope
	recent []events.Envelope // while resuming: the last RestoreEvents regenerated

	mu     sync.Mutex
	status Status
}

// New prepares a game: it creates the engine (validating the setup) and
// the narrator. Nothing runs until Run.
func New(setup engine.Setup, deps Deps, opts Options) (*Runner, error) {
	if opts.Mode == "" {
		opts.Mode = ModeLive
	}
	if _, err := ParseMode(string(opts.Mode)); err != nil {
		return nil, err
	}
	if !validPace(opts.Pace) {
		return nil, fmt.Errorf("runner: pace %v: want a number >= 0", opts.Pace)
	}
	if !opts.Mode.paced() {
		opts.Pace = 0
	}
	deps = deps.ForMode(opts.Mode)
	if deps.Sink == nil || deps.Publisher == nil || deps.Lifecycle == nil {
		return nil, errors.New("runner: Sink, Publisher and Lifecycle are required")
	}
	if deps.Narration == nil && deps.NewNarrator == nil {
		return nil, errors.New("runner: Narration or NewNarrator is required")
	}
	if opts.Pacing == (PacingConfig{}) {
		opts.Pacing = DefaultPacing()
	}
	if deps.Clock == nil {
		deps.Clock = RealClock{}
	}
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	if deps.NewEngine == nil {
		deps.NewEngine = func(s engine.Setup) (Engine, error) {
			g, err := engine.New(s)
			if err != nil {
				return nil, err // not a typed nil inside the interface
			}
			return g, nil
		}
	}
	eng, err := deps.NewEngine(setup)
	if err != nil {
		return nil, fmt.Errorf("runner: game %s: %w", setup.GameID, err)
	}

	var nar Narrator
	if deps.NewNarrator != nil {
		nar = deps.NewNarrator(setup)
	} else {
		nopts := deps.NarrationOptions
		settings := nopts
		settings.Logger = nil
		if settings == (narration.Options{}) { // no settings given (a logger alone doesn't count)
			nopts = narration.DefaultOptions()
			nopts.Logger = deps.NarrationOptions.Logger
		}
		if nopts.Logger == nil {
			nopts.Logger = deps.Logger
		}
		nar = narration.New(deps.Narration, rng.New(setup.Seed).Stream(rng.Narration),
			narration.NewDirectory(setup.Away, setup.Home), nopts)
	}

	return &Runner{
		setup: setup, deps: deps, opts: opts, clock: deps.Clock,
		log: deps.Logger.With(logging.Game(setup.GameID)),
		eng: eng, nar: nar,
		ctrl: make(chan control, 16), done: make(chan struct{}),
		pace:   opts.Pace,
		status: Status{GameID: setup.GameID, Mode: opts.Mode, State: StateRunning, Pace: opts.Pace},
	}, nil
}

func validPace(p float64) bool { return p >= 0 && !math.IsInf(p, 1) }

// ---------------------------------------------------------------- control

// Pause holds the game at its next wait, keeping the rest of that wait for
// Resume. It also flushes the sink.
func (r *Runner) Pause() { r.send(control{kind: ctrlPause}) }

// Resume continues a paused game with the remaining wait.
func (r *Runner) Resume() { r.send(control{kind: ctrlResume}) }

// SetSpeed changes the pace. During a wait the remaining time is rescaled;
// while paused it applies on resume. Fast and headless games return
// ErrNotPaced.
func (r *Runner) SetSpeed(pace float64) error {
	if !r.opts.Mode.paced() {
		return ErrNotPaced
	}
	if !validPace(pace) {
		return fmt.Errorf("runner: pace %v: want a number >= 0", pace)
	}
	r.send(control{kind: ctrlSpeed, pace: pace})
	return nil
}

// Abort stops the game at its next wait. Run returns ErrAborted; the game
// is not finalized.
func (r *Runner) Abort() { r.send(control{kind: ctrlAbort}) }

// send delivers a control to the loop, or drops it once the game is over.
func (r *Runner) send(c control) {
	select {
	case r.ctrl <- c:
	case <-r.done:
	}
}

// Status returns a snapshot. Safe from any goroutine.
func (r *Runner) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.status
}

func (r *Runner) update(f func(s *Status)) {
	r.mu.Lock()
	f(&r.status)
	r.mu.Unlock()
}

func (r *Runner) setState(s State) { r.update(func(st *Status) { st.State = s }) }

// ---------------------------------------------------------------- the loop

// Run plays the game to the end and returns its result. It returns
// ErrAborted after Abort, ctx.Err() after cancellation, and another error
// if the game broke; in every case what was appended is flushed, and only
// a finished game is finalized.
func (r *Runner) Run(ctx context.Context) (res GameResult, err error) {
	if !r.started.CompareAndSwap(false, true) {
		return GameResult{}, errors.New("runner: Run called twice")
	}
	defer close(r.done)

	start := r.clock.Now()
	r.update(func(s *Status) { s.StartedAt = start })
	if r.opts.Resume != nil {
		r.log.Info("game resuming", "through", r.opts.Resume.Through, "mode", r.opts.Mode)
	} else if err := r.deps.Lifecycle.MarkInProgress(ctx, r.setup.GameID, start); err != nil {
		r.setState(StateFailed)
		return GameResult{}, fmt.Errorf("runner: game %s: mark in progress: %w", r.setup.GameID, err)
	}
	r.log.Log(ctx, r.lifecycleLevel(), "game started", "mode", r.opts.Mode, "pace", r.pace)

	defer func() {
		if p := recover(); p != nil {
			r.log.Error("runner: panic", "panic", p, logging.Seq(r.last.Seq), "stack", string(debug.Stack()))
			res, err = GameResult{}, r.stop(ctx, fmt.Errorf("%w: %v", ErrPanic, p))
		}
	}()

	for {
		batch, err := r.eng.Next()
		if errors.Is(err, engine.ErrGameOver) {
			break
		}
		if err != nil {
			r.log.Error("engine error", logging.Seq(r.last.Seq), "err", err)
			return GameResult{}, r.stop(ctx, fmt.Errorf("runner: game %s: %w", r.setup.GameID, err))
		}
		r.logHookDiagnostics()
		for _, ev := range batch {
			if err := r.process(ctx, ev); err != nil {
				return GameResult{}, r.stop(ctx, err)
			}
		}
	}
	return r.finish(ctx)
}

// logHookDiagnostics logs hook failures (E8.1) the engine reported since
// the last call. A panicking hook is an error (it's disabled for the rest of
// the game); a hook that returned an error is a warning.
func (r *Runner) logHookDiagnostics() {
	hd, ok := r.eng.(HookDiagnostics)
	if !ok {
		return
	}
	all := hd.Diagnostics()
	for _, d := range all[min(r.hookDiags, len(all)):] {
		level := slog.LevelWarn
		if d.Panic {
			level = slog.LevelError
		}
		r.log.Log(context.Background(), level, "hook failed", "hook_id", d.HookID, "phase", d.Phase.String(),
			"event_type", d.EventType, logging.Seq(d.Seq), "panic", d.Panic, "err", d.Message)
	}
	r.hookDiags = len(all)
}

// process handles one event: narrate, time, store, publish, wait.
func (r *Runner) process(ctx context.Context, ev events.Envelope) error {
	if ev.Seq != r.last.Seq+1 {
		return fmt.Errorf("runner: game %s: seq %d after %d", r.setup.GameID, ev.Seq, r.last.Seq)
	}
	// The narrator needs the state before the event; the envelope carries
	// the state after it.
	n := r.nar.Narrate(ev, r.prev)
	ev.Narration, ev.Tags = n.Text, n.Tags
	ev.DisplayMs = r.opts.Pacing.DisplayMs(ev)
	if ev.Type == events.TypeCustom {
		ev.DisplayMs = r.budget.take(r.opts.Pacing, ev.DisplayMs)
	}
	r.prev = ev.State

	if rs := r.opts.Resume; rs != nil && ev.Seq <= rs.Through {
		return r.replayed(ev, rs)
	}
	if err := r.append(ctx, ev); err != nil {
		return err
	}
	r.deps.Publisher.Publish(ev)
	r.last = ev
	r.update(func(s *Status) { s.LastSeq = ev.Seq })
	if r.opts.KeepEvents {
		r.kept = append(r.kept, ev)
	}
	if ev.Type == events.TypeInningEnd {
		// A failed flush here isn't fatal: the sink keeps the events and
		// retries (E6.2). Only the final flush must succeed.
		if err := r.deps.Sink.Flush(ctx); err != nil {
			r.log.Warn("sink flush failed at inning end; continuing", logging.Seq(ev.Seq), "err", err)
		}
	}
	d := time.Duration(ev.DisplayMs) * time.Millisecond
	if r.skipLeft > 0 {
		if d <= r.skipLeft {
			r.skipLeft -= d
			return nil
		}
		d -= r.skipLeft
		r.skipLeft = 0
	}
	return r.wait(ctx, d)
}

// CatchUp makes a game that started late play as if it had started on
// time: the first elapsed of real time (at the game's pace) is skipped, its
// events stored and published at once without pacing, so a viewer who joins
// sees the game where it would be by now, and live pacing begins from there.
// Call it before Run. It does nothing for a game without pacing (fast
// mode, pace 0).
func (r *Runner) CatchUp(elapsed time.Duration) {
	if r.pace > 0 && elapsed > 0 {
		r.skipLeft = time.Duration(float64(elapsed) / r.pace)
	}
}

// replayed handles an event regenerated while resuming: verified, never
// stored, published or paced. At Through it hands off.
func (r *Runner) replayed(ev events.Envelope, rs *Resume) error {
	if rs.Verify != nil {
		if err := rs.Verify(ev); err != nil {
			r.log.Error("determinism mismatch while resuming", logging.Seq(ev.Seq), "type", ev.Type, "err", err)
			return fmt.Errorf("%w at seq %d: %v", ErrDeterminism, ev.Seq, err)
		}
	}
	r.last = ev
	r.update(func(s *Status) { s.LastSeq = ev.Seq })
	if r.opts.KeepEvents {
		r.kept = append(r.kept, ev)
	}
	r.recent = append(r.recent, ev)
	if len(r.recent) > RestoreEvents {
		r.recent = r.recent[1:]
	}
	if ev.Seq == rs.Through {
		if rs.Restore != nil {
			rs.Restore(r.recent)
		}
		r.recent = nil
		r.log.Info("game resumed from the stored log", logging.Seq(ev.Seq))
	}
	return nil
}

// append stores an event, retrying a failing sink a few times.
func (r *Runner) append(ctx context.Context, ev events.Envelope) error {
	for attempt := 1; ; attempt++ {
		err := r.deps.Sink.Append(ctx, ev)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.log.Warn("sink append failed", logging.Seq(ev.Seq), "attempt", attempt, "err", err)
		if attempt == sinkAttempts {
			return fmt.Errorf("%w: append seq %d: %v", ErrSink, ev.Seq, err)
		}
		if err := r.sleep(ctx, sinkRetryBase<<(attempt-1)); err != nil {
			return err
		}
	}
}

// finish records a game that reached its end.
func (r *Runner) finish(ctx context.Context) (GameResult, error) {
	if err := r.deps.Sink.Flush(ctx); err != nil {
		return GameResult{}, r.fail(fmt.Errorf("%w: final flush: %v", ErrSink, err))
	}
	res := GameResult{
		GameID: r.setup.GameID, Status: StatusFinal, Final: r.last.State, LastSeq: r.last.Seq,
		AwayScore: r.last.State.Score.Away, HomeScore: r.last.State.Score.Home, Innings: r.last.State.Inning,
		Events: r.kept,
	}
	if end, ok := r.last.Payload.(events.GameEnd); ok {
		res.AwayScore, res.HomeScore, res.Innings = end.Away, end.Home, end.Innings
		if end.WalkOff {
			res.Reason = "walk_off"
		}
	}
	if err := r.deps.Lifecycle.Finalize(ctx, res); err != nil {
		return GameResult{}, r.fail(fmt.Errorf("runner: game %s: finalize: %w", r.setup.GameID, err))
	}
	r.setState(StateFinished)
	r.log.Log(ctx, r.lifecycleLevel(), "game finished", "away", res.AwayScore, "home", res.HomeScore, "innings", res.Innings, logging.Seq(res.LastSeq))
	if r.deps.OnFinished != nil {
		r.deps.OnFinished(res)
	}
	return res, nil
}

// lifecycleLevel is the level of the start and finish lines: debug for
// headless games, which calibration runs by the thousand.
func (r *Runner) lifecycleLevel() slog.Level {
	if r.opts.Mode == ModeHeadless {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

// stop ends a game early: flush what was appended, record why, return err.
func (r *Runner) stop(ctx context.Context, err error) error {
	r.flush(ctx)
	if errors.Is(err, ErrAborted) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		r.setState(StateAborted)
		r.log.Info("game stopped", logging.Seq(r.last.Seq), "reason", err)
		return err
	}
	return r.fail(err)
}

func (r *Runner) fail(err error) error {
	r.setState(StateFailed)
	r.log.Error("game failed", logging.Seq(r.last.Seq), "err", err)
	return err
}

// flush flushes the sink even if ctx is already cancelled, logging errors.
func (r *Runner) flush(ctx context.Context) {
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()
	if err := r.deps.Sink.Flush(fctx); err != nil {
		r.log.Error("sink flush failed", logging.Seq(r.last.Seq), "err", err)
	}
}

// ---------------------------------------------------------------- waiting

// wait shows the current event for d (unscaled), handling controls. It
// keeps the remaining time across a pause and rescales it on SetSpeed.
func (r *Runner) wait(ctx context.Context, d time.Duration) error {
	left := d // unscaled time still to wait
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := r.drainControls(ctx); err != nil {
			return err
		}
		if r.paused {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case c := <-r.ctrl:
				if err := r.apply(ctx, c); err != nil {
					return err
				}
			}
			continue
		}
		if left <= 0 || r.pace == 0 {
			return nil
		}
		r.startTimer(time.Duration(float64(left) * r.pace))
		started := r.clock.Now()
		select {
		case <-r.timer.C():
			return nil
		case <-ctx.Done():
			r.timer.Stop()
			return ctx.Err()
		case c := <-r.ctrl:
			r.timer.Stop()
			left -= time.Duration(float64(r.clock.Now().Sub(started)) / r.pace)
			if err := r.apply(ctx, c); err != nil {
				return err
			}
		}
	}
}

// sleep waits d of real (unscaled, unpausable) time: sink retry backoff.
func (r *Runner) sleep(ctx context.Context, d time.Duration) error {
	r.startTimer(d)
	select {
	case <-r.timer.C():
		return nil
	case <-ctx.Done():
		r.timer.Stop()
		return ctx.Err()
	}
}

// startTimer (re)arms the runner's one timer.
func (r *Runner) startTimer(d time.Duration) {
	if r.timer == nil {
		r.timer = r.clock.NewTimer(d)
		return
	}
	r.timer.Reset(d)
}

// drainControls applies controls that arrived since the last wait.
func (r *Runner) drainControls(ctx context.Context) error {
	for {
		select {
		case c := <-r.ctrl:
			if err := r.apply(ctx, c); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

func (r *Runner) apply(ctx context.Context, c control) error {
	switch c.kind {
	case ctrlPause:
		if !r.paused {
			r.paused = true
			r.setState(StatePaused)
			r.log.Info("game paused", logging.Seq(r.last.Seq))
			r.flush(ctx)
		}
	case ctrlResume:
		if r.paused {
			r.paused = false
			r.setState(StateRunning)
			r.log.Info("game resumed", logging.Seq(r.last.Seq))
		}
	case ctrlSpeed:
		r.pace = c.pace
		r.update(func(s *Status) { s.Pace = c.pace })
	case ctrlAbort:
		return ErrAborted
	}
	return nil
}
