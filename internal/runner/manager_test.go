package runner_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/runner/runnertest"
)

// fakeGame is one game the fake factory built.
type fakeGame struct {
	rec     *runnertest.Recorder
	clock   *runnertest.FakeClock
	fromSeq int64
}

// fakeGames builds scripted games: pitches pitch events each, an auto or
// manual clock, and an engine error for the IDs in fail.
type fakeGames struct {
	pitches int
	auto    bool
	fail    map[string]error
	lost    map[string]bool // IDs whose claim (MarkInProgress) another start won

	mu    sync.Mutex
	games map[string]*fakeGame
}

func (f *fakeGames) factory(setup engine.Setup, mode runner.Mode, pace float64, fromSeq int64) (*runner.Runner, error) {
	g := &fakeGame{rec: &runnertest.Recorder{}, clock: runnertest.NewFakeClock(f.auto), fromSeq: fromSeq}
	script := &runnertest.Script{Batches: runnertest.Events(repeat(events.TypePitch, f.pitches)...), Err: f.fail[setup.GameID]}
	deps := g.rec.Deps()
	deps.Clock = g.clock
	deps.NewEngine = script.Engine()
	deps.NewNarrator = func(engine.Setup) runner.Narrator { return runnertest.FixedNarrator{} }
	if f.lost[setup.GameID] {
		deps.Lifecycle = lostClaim{g.rec}
	}
	r, err := runner.New(setup, deps, runner.Options{Mode: mode, Pace: pace})
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	if f.games == nil {
		f.games = map[string]*fakeGame{}
	}
	f.games[setup.GameID] = g
	f.mu.Unlock()
	return r, nil
}

func (f *fakeGames) game(id string) *fakeGame {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.games[id]
}

// play advances a manual-clock game through its waits until it ends.
func (f *fakeGames) play(t *testing.T, id string) {
	t.Helper()
	g := f.game(id)
	for range f.pitches {
		if err := g.clock.WaitForTimer(); err != nil {
			t.Fatal(err)
		}
		g.clock.Advance(time.Hour)
	}
}

// failures records MarkFailed calls.
type failures struct {
	runnertest.Recorder
	mu      sync.Mutex
	reasons map[string]string // MarkFailed
	aborted map[string]bool   // MarkAborted
}

func (f *failures) MarkFailed(_ context.Context, id, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reasons == nil {
		f.reasons = map[string]string{}
	}
	f.reasons[id] = reason
	return nil
}

func (f *failures) MarkAborted(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.aborted == nil {
		f.aborted = map[string]bool{}
	}
	f.aborted[id] = true
	return nil
}

func (f *failures) wasAborted(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.aborted[id]
}

func (f *failures) get(id string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.reasons[id]
	return r, ok
}

// finishedLog collects OnFinished calls.
type finishedLog struct {
	mu    sync.Mutex
	calls map[string]int
	errs  map[string]error
	free  map[string]int // running games when the callback ran
	done  chan string
}

func watch(m *runner.Manager) *finishedLog {
	l := &finishedLog{calls: map[string]int{}, errs: map[string]error{}, free: map[string]int{}, done: make(chan string, 1000)}
	m.OnFinished(func(res runner.GameResult, err error) {
		id := res.GameID
		l.mu.Lock()
		l.calls[id]++
		l.errs[id] = err
		l.free[id] = m.Running()
		l.mu.Unlock()
		l.done <- id
	})
	return l
}

func (l *finishedLog) wait(t *testing.T, n int) {
	t.Helper()
	for range n {
		select {
		case <-l.done:
		case <-time.After(5 * time.Second):
			t.Fatal("OnFinished not called")
		}
	}
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func setupFor(id string) engine.Setup { return engine.Setup{GameID: id, Seed: 1} }

func newManager(maxGames int, f *fakeGames) (*runner.Manager, *failures) {
	lc := &failures{}
	return runner.NewManager(maxGames, f.factory, lc, discardLogger()), lc
}

func shutdown(t *testing.T, m *runner.Manager) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestManagerCapacity(t *testing.T) {
	f := &fakeGames{pitches: 2}
	m, _ := newManager(2, f)
	fin := watch(m)
	ctx := context.Background()
	for _, id := range []string{"A", "B"} {
		if err := m.Start(ctx, setupFor(id), runner.ModeLive, 1); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	err := m.Start(ctx, setupFor("C"), runner.ModeLive, 1)
	if !errors.Is(err, runner.ErrAtCapacity) || time.Since(start) > time.Millisecond {
		t.Fatalf("third start: %v after %v", err, time.Since(start))
	}
	f.play(t, "A")
	fin.wait(t, 1)
	if err := m.Start(ctx, setupFor("C"), runner.ModeLive, 1); err != nil {
		t.Fatalf("after A finished: %v", err)
	}
	shutdown(t, m)
}

func TestManagerDuplicateStart(t *testing.T) {
	f := &fakeGames{pitches: 1}
	m, _ := newManager(5000, f)
	for i := range 1000 {
		id := fmt.Sprintf("G%d", i)
		var ok, dup atomic.Int32
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				switch err := m.Start(context.Background(), setupFor(id), runner.ModeLive, 1); {
				case err == nil:
					ok.Add(1)
				case errors.Is(err, runner.ErrAlreadyRunning):
					dup.Add(1)
				default:
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		if ok.Load() != 1 || dup.Load() != 1 {
			t.Fatalf("%s: %d started, %d duplicates", id, ok.Load(), dup.Load())
		}
	}
	shutdown(t, m)
}

func TestManagerControls(t *testing.T) {
	f := &fakeGames{pitches: 3}
	m, lc := newManager(10, f)
	fin := watch(m)
	ctx := context.Background()
	for _, id := range []string{"B", "A"} {
		if err := m.Start(ctx, setupFor(id), runner.ModeLive, 1); err != nil {
			t.Fatal(err)
		}
		if err := f.game(id).clock.WaitForTimer(); err != nil {
			t.Fatal(err)
		}
	}

	if err := m.Pause("A"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "A paused", func() bool { s, _ := m.Get("A"); return s.State == runner.StatePaused })
	if s, _ := m.Get("B"); s.State != runner.StateRunning {
		t.Errorf("B is %s", s.State)
	}
	if err := m.SetSpeed("B", 0.5); err != nil {
		t.Fatal(err)
	}
	eventually(t, "B at 0.5", func() bool { s, _ := m.Get("B"); return s.Pace == 0.5 })

	list := m.List()
	if len(list) != 2 || list[0].GameID != "A" || list[1].GameID != "B" ||
		list[0].State != runner.StatePaused || list[1].LastSeq != 1 || list[0].Mode != runner.ModeLive {
		t.Fatalf("list %+v", list)
	}

	if err := m.Resume("A"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "A running", func() bool { s, _ := m.Get("A"); return s.State == runner.StateRunning })

	if err := m.Abort("B"); err != nil {
		t.Fatal(err)
	}
	fin.wait(t, 1)
	if !lc.wasAborted("B") {
		t.Error("B not marked aborted")
	}
	if reason, failed := lc.get("B"); failed {
		t.Errorf("aborted B also marked failed: %q", reason)
	}
	if _, ok := m.Get("B"); ok {
		t.Error("B still listed")
	}

	for name, call := range map[string]func() error{
		"pause":  func() error { return m.Pause("nope") },
		"resume": func() error { return m.Resume("nope") },
		"speed":  func() error { return m.SetSpeed("nope", 1) },
		"abort":  func() error { return m.Abort("nope") },
	} {
		if err := call(); !errors.Is(err, runner.ErrNotFound) {
			t.Errorf("%s unknown: %v", name, err)
		}
	}
	shutdown(t, m)
}

func TestManagerOnFinished(t *testing.T) {
	f := &fakeGames{pitches: 5, auto: true}
	m, lc := newManager(3, f)
	fin := watch(m)
	m.OnFinished(func(runner.GameResult, error) { panic("callback bug") }) // logged, harmless
	for i := range 3 {
		if err := m.Start(context.Background(), setupFor(fmt.Sprint(i)), runner.ModeLive, 0); err != nil {
			t.Fatal(err)
		}
	}
	fin.wait(t, 3)
	fin.mu.Lock()
	defer fin.mu.Unlock()
	for i := range 3 {
		id := fmt.Sprint(i)
		if fin.calls[id] != 1 || fin.errs[id] != nil {
			t.Errorf("%s: %d calls, err %v", id, fin.calls[id], fin.errs[id])
		}
		if fin.free[id] > 2 {
			t.Errorf("%s: its slot was still taken in the callback", id)
		}
		if _, failed := lc.get(id); failed {
			t.Errorf("%s marked failed", id)
		}
	}
	if m.Running() != 0 {
		t.Errorf("%d running", m.Running())
	}
}

func TestManagerFailedGame(t *testing.T) {
	boom := errors.New("engine exploded")
	f := &fakeGames{pitches: 3, fail: map[string]error{"bad": boom}}
	m, lc := newManager(2, f)
	fin := watch(m)
	ctx := context.Background()
	if err := m.Start(ctx, setupFor("good"), runner.ModeLive, 1); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx, setupFor("bad"), runner.ModeLive, 1); err != nil {
		t.Fatal(err)
	}
	f.play(t, "bad") // its 3 pitches, then the engine error
	fin.wait(t, 1)
	reason, ok := lc.get("bad")
	if !ok || reason == "" || lc.wasAborted("bad") {
		t.Fatalf("bad game: failed %v (%q), aborted %v", ok, reason, lc.wasAborted("bad"))
	}
	if !errors.Is(fin.errs["bad"], boom) {
		t.Errorf("OnFinished err %v", fin.errs["bad"])
	}
	if s, ok := m.Get("good"); !ok || s.State != runner.StateRunning {
		t.Errorf("good game: %+v %v", s, ok)
	}
	if err := m.Start(ctx, setupFor("next"), runner.ModeLive, 1); err != nil {
		t.Errorf("slot not freed: %v", err)
	}
	shutdown(t, m)
}

func TestManagerShutdown(t *testing.T) {
	f := &fakeGames{pitches: 10}
	m, lc := newManager(10, f)
	for i := range 10 {
		id := fmt.Sprint(i)
		if err := m.Start(context.Background(), setupFor(id), runner.ModeLive, 1); err != nil {
			t.Fatal(err)
		}
		if err := f.game(id).clock.WaitForTimer(); err != nil {
			t.Fatal(err)
		}
	}
	shutdown(t, m)
	for i := range 10 {
		id := fmt.Sprint(i)
		g := f.game(id)
		if g.rec.Count("Flush") != 1 || g.rec.Count("Finalize") != 0 {
			t.Errorf("%s: calls %v", id, g.rec.Calls())
		}
		if _, failed := lc.get(id); failed || lc.wasAborted(id) {
			t.Errorf("%s marked failed or aborted by shutdown", id)
		}
	}
	if m.Running() != 0 {
		t.Errorf("%d still running", m.Running())
	}
	if err := m.Start(context.Background(), setupFor("late"), runner.ModeLive, 1); !errors.Is(err, runner.ErrShuttingDown) {
		t.Fatalf("start after shutdown: %v", err)
	}
}

func TestManagerManyGames(t *testing.T) {
	f := &fakeGames{pitches: 200, auto: true}
	m, _ := newManager(50, f)
	fin := watch(m)
	for i := range 50 {
		if err := m.Start(context.Background(), setupFor(fmt.Sprint(i)), runner.ModeLive, 0); err != nil {
			t.Fatal(err)
		}
	}
	fin.wait(t, 50)
	for i := range 50 {
		if g := f.game(fmt.Sprint(i)); len(g.rec.Appended()) != 200 || g.rec.Count("Finalize") != 1 {
			t.Fatalf("game %d: %d events", i, len(g.rec.Appended()))
		}
	}
}

func TestManagerStartResumePassesSeq(t *testing.T) {
	f := &fakeGames{pitches: 1, auto: true}
	m, _ := newManager(1, f)
	fin := watch(m)
	if err := m.StartResume(context.Background(), setupFor("R"), 120, runner.ModeLive, 0); err != nil {
		t.Fatal(err)
	}
	fin.wait(t, 1)
	if f.game("R").fromSeq != 120 {
		t.Errorf("factory got fromSeq %d", f.game("R").fromSeq)
	}
}

// lostClaim is a lifecycle whose game was claimed by another start.
type lostClaim struct{ *runnertest.Recorder }

func (lostClaim) MarkInProgress(context.Context, string, time.Time) error {
	return fmt.Errorf("%w: it is in_progress", runner.ErrClaimLost)
}

// A start that loses the claim (another start moved the game to
// in_progress first) writes nothing and is not marked failed: the game is
// the other start's.
func TestManagerLostClaimIsNotAFailure(t *testing.T) {
	f := &fakeGames{pitches: 3, auto: true, lost: map[string]bool{"A": true}}
	m, lc := newManager(2, f)
	fin := watch(m)
	if err := m.Start(context.Background(), setupFor("A"), runner.ModeFast, 0); err != nil {
		t.Fatal(err)
	}
	fin.wait(t, 1)
	fin.mu.Lock()
	err := fin.errs["A"]
	fin.mu.Unlock()
	if !errors.Is(err, runner.ErrClaimLost) {
		t.Fatalf("finished with %v, want ErrClaimLost", err)
	}
	if reason, failed := lc.get("A"); failed {
		t.Errorf("marked failed: %s", reason)
	}
	if n := len(f.game("A").rec.Appended()); n != 0 {
		t.Errorf("%d events written", n)
	}
	shutdown(t, m)
}
