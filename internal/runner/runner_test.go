package runner_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"baseball-sim/internal/config"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/runner/runnertest"
)

var testSetup = engine.Setup{GameID: "G", Seed: 1}

type fixture struct {
	r     *runner.Runner
	rec   *runnertest.Recorder
	clock *runnertest.FakeClock
}

// newFixture builds a runner over a scripted engine with the fixed
// narrator, the recorder and a fake clock.
func newFixture(t *testing.T, script *runnertest.Script, auto bool, opts runner.Options, mods ...func(*runner.Deps)) fixture {
	t.Helper()
	rec := &runnertest.Recorder{}
	clock := runnertest.NewFakeClock(auto)
	deps := rec.Deps()
	deps.Clock = clock
	deps.NewEngine = script.Engine()
	deps.NewNarrator = func(engine.Setup) runner.Narrator { return runnertest.FixedNarrator{} }
	for _, m := range mods {
		m(&deps)
	}
	r, err := runner.New(testSetup, deps, opts)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{r, rec, clock}
}

// start runs the game in the background; the channel yields Run's error.
func (f fixture) start() <-chan error {
	errc := make(chan error, 1)
	go func() {
		_, err := f.r.Run(context.Background())
		errc <- err
	}()
	return errc
}

func waitErr(t *testing.T, errc <-chan error) error {
	t.Helper()
	select {
	case err := <-errc:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
		return nil
	}
}

// eventually polls cond for up to a second.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func repeat(t events.Type, n int) []events.Type {
	out := make([]events.Type, n)
	for i := range out {
		out[i] = t
	}
	return out
}

func TestOneEventPerSecond(t *testing.T) {
	for _, tc := range []struct {
		pace float64
		want time.Duration
	}{{1, 100 * time.Second}, {0.5, 50 * time.Second}, {0, 0}} {
		t.Run(fmt.Sprint(tc.pace), func(t *testing.T) {
			f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(repeat(events.TypePitch, 100)...)}, true, runner.Options{Pace: tc.pace})
			start := f.clock.Now()
			if _, err := f.r.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := f.clock.Now().Sub(start); got != tc.want {
				t.Errorf("clock moved %v, want %v", got, tc.want)
			}
			if tc.pace == 0 && f.clock.TimersCreated() != 0 {
				t.Errorf("%d timers created at pace 0", f.clock.TimersCreated())
			}
			if tc.pace > 0 && f.clock.TimersCreated() != 1 {
				t.Errorf("%d timers created, want 1 reused timer", f.clock.TimersCreated())
			}
		})
	}
}

// A game that starts late catches up: the first elapsed of real time is
// skipped (at the game's pace), every event is still stored and published,
// and pacing resumes from there.
func TestCatchUp(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pace    float64
		elapsed time.Duration
		want    time.Duration // how long the clock moves
		timers  int
	}{
		{"a minute and a half of a 100 s game", 1, 90 * time.Second, 10 * time.Second, 1},
		{"at half pace the skipped time counts double", 0.5, 20 * time.Second, 30 * time.Second, 1}, // 40 s of display skipped, 60 s left, half of it
		{"all of it, and more", 1, 10 * time.Minute, 0, 0},
		{"nothing", 1, 0, 100 * time.Second, 1},
		{"fast mode ignores it", 0, 30 * time.Second, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(repeat(events.TypePitch, 100)...)}, true, runner.Options{Pace: tc.pace})
			f.r.CatchUp(tc.elapsed)
			start := f.clock.Now()
			if _, err := f.r.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := f.clock.Now().Sub(start); got != tc.want {
				t.Errorf("clock moved %v, want %v", got, tc.want)
			}
			if got := f.clock.TimersCreated(); got != tc.timers {
				t.Errorf("%d timers created, want %d", got, tc.timers)
			}
			if a, p := f.rec.Count("Append"), f.rec.Count("Publish"); a != 100 || p != 100 {
				t.Errorf("%d events stored and %d published, want all 100 of each", a, p)
			}
		})
	}
}

// custom is a custom event asking for a display time or a delay (E8.3).
func custom(hint, delay int) events.Envelope {
	return events.Envelope{Type: events.TypeCustom, Payload: events.Custom{Subtype: "delay", DisplayMsHint: hint, DelayMs: delay}}
}

// A game's custom events share a display budget: past it, each gets the
// default at most.
func TestCustomBudget(t *testing.T) {
	setup, deps, rec := realGame(t, 3)
	pause := 0
	setup.Hooks = []hooks.Hook{pauser{every: &pause}}
	opts := runner.Options{Pace: 0, KeepEvents: true}
	opts.Pacing = runner.DefaultPacing()
	opts.Pacing.MaxTotalDelayMs = 50000
	r, err := runner.New(setup, deps, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	var shown []int
	total := 0
	for _, ev := range rec.Appended() {
		if ev.Type == events.TypeCustom {
			shown = append(shown, ev.DisplayMs)
			total += ev.DisplayMs
		}
	}
	// 20 s pauses at every inning start: 20, 20, then 10 (what's left),
	// then the 2 s default from then on.
	if len(shown) < 5 || shown[0] != 20000 || shown[1] != 20000 || shown[2] != 10000 || shown[3] != 2000 || shown[4] != 2000 {
		t.Errorf("display times %v", shown)
	}
	if want := 50000 + 2000*(len(shown)-3); total != want {
		t.Errorf("total %d, want %d", total, want)
	}
}

// pauser asks for a 20 s pause at every inning start.
type pauser struct{ every *int }

func (pauser) ID() string            { return "pauser" }
func (pauser) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseInningStart} }
func (pauser) Priority() int         { return 0 }
func (p pauser) Handle(hc *hooks.Context) error {
	*p.every++
	hc.Interrupt(hooks.Interruption{DelayMs: 20000, Reason: "test"})
	return nil
}

func TestConfigDefaultsMatchDefaultPacing(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	cfg, err := config.Load(config.Requirements{})
	if err != nil {
		t.Fatal(err)
	}
	if got := runner.PacingFromConfig(cfg.RunnerPacing); got != runner.DefaultPacing() {
		t.Fatalf("config defaults %+v, DefaultPacing %+v", got, runner.DefaultPacing())
	}
}

func TestDisplayMs(t *testing.T) {
	p := runner.DefaultPacing()
	ev := func(typ events.Type, importance int) events.Envelope {
		return events.Envelope{Type: typ, Importance: importance}
	}
	for _, tc := range []struct {
		name string
		ev   events.Envelope
		want int
	}{
		{"pitch", ev(events.TypePitch, 0), 1000},
		{"ball in play, importance 1", ev(events.TypeBallInPlay, 1), 1500},
		{"ball in play, importance 2", ev(events.TypeBallInPlay, 2), 2500},
		{"home run", ev(events.TypeHomeRun, 3), 3000},
		{"game end", ev(events.TypeGameEnd, 3), 3000},
		{"inning end", ev(events.TypeInningEnd, 1), 2500},
		{"single", ev(events.TypeHit, 1), 1000},
		{"double", ev(events.TypeHit, 2), 2000},
		{"double play", ev(events.TypeOut, 2), 2000},
		{"strikeout", ev(events.TypeStrikeout, 1), 1000},
		{"run scored", ev(events.TypeRunScored, 2), 1000},
		{"fielded", ev(events.TypeFielded, 0), 500},
		{"runner advance", ev(events.TypeRunnerAdvance, 1), 500},
		{"plate appearance start", ev(events.TypePlateAppearanceStart, 1), 500},
		{"throw", ev(events.TypeThrow, 1), 500},
		{"custom", ev(events.TypeCustom, 1), 2000},
		{"custom with hint", custom(4500, 0), 4500},
		{"custom with zero hint", custom(0, 0), 2000},
		{"delay", custom(0, 20000), 20000},
		{"delay over the cap", custom(0, 45000), 30000},
		{"game start", ev(events.TypeGameStart, 1), 1000},
	} {
		if got := p.DisplayMs(tc.ev); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

// With the real clock, cancelling during a 3 s wait returns at once.
func TestCancelWithin100ms(t *testing.T) {
	rec := &runnertest.Recorder{}
	deps := rec.Deps()
	deps.NewEngine = (&runnertest.Script{Batches: runnertest.Events(events.TypeHomeRun, events.TypePitch)}).Engine()
	deps.NewNarrator = func(engine.Setup) runner.Narrator { return runnertest.FixedNarrator{} }
	r, err := runner.New(testSetup, deps, runner.Options{Pace: 1})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { _, err := r.Run(ctx); errc <- err }()
	eventually(t, "the home run", func() bool { return r.Status().LastSeq == 1 })
	time.Sleep(20 * time.Millisecond) // well inside the 3 s wait
	start := time.Now()
	cancel()
	err = waitErr(t, errc)
	if elapsed := time.Since(start); elapsed >= 100*time.Millisecond {
		t.Errorf("returned after %v", elapsed)
	}
	if !errors.Is(err, context.Canceled) || rec.Count("Flush") != 1 || rec.Count("Finalize") != 0 {
		t.Errorf("err %v, flushes %d, finalize %d", err, rec.Count("Flush"), rec.Count("Finalize"))
	}
	if r.Status().State != runner.StateAborted {
		t.Errorf("state %s", r.Status().State)
	}
}

func TestPauseResumeAndSpeed(t *testing.T) {
	f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(repeat(events.TypePitch, 3)...)}, false, runner.Options{Pace: 1})
	errc := f.start()

	if err := f.clock.WaitForTimer(); err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(400 * time.Millisecond) // 600 ms of the first pitch's second left
	f.r.Pause()
	eventually(t, "pause", func() bool { return f.r.Status().State == runner.StatePaused })
	f.clock.Advance(10 * time.Second)
	if a, p := f.rec.Count("Append"), f.rec.Count("Publish"); a != 1 || p != 1 {
		t.Fatalf("while paused: %d appended, %d published", a, p)
	}
	if f.rec.Count("Flush") != 1 {
		t.Errorf("pause flushed %d times", f.rec.Count("Flush"))
	}
	if err := f.r.SetSpeed(0.5); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if len(f.clock.Pending()) != 0 || f.rec.Count("Append") != 1 {
		t.Fatal("SetSpeed while paused released the game")
	}
	f.r.Resume()

	// The rest of the wait (600 ms) at the new pace: 300 ms.
	if err := f.clock.WaitForTimer(); err != nil {
		t.Fatal(err)
	}
	if got := f.clock.Pending(); !slices.Equal(got, []time.Duration{300 * time.Millisecond}) {
		t.Fatalf("pending after resume: %v", got)
	}
	f.clock.Advance(300 * time.Millisecond)
	eventually(t, "second pitch", func() bool { return f.rec.Count("Append") == 2 })

	// A full wait at pace 0.5; SetSpeed mid-wait rescales the rest.
	if err := f.clock.WaitForTimer(); err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(250 * time.Millisecond) // half of 500 ms done
	_ = f.r.SetSpeed(2)
	eventually(t, "rescaled timer", func() bool {
		p := f.clock.Pending()
		return len(p) == 1 && p[0] == time.Second // 500 ms unscaled left × 2
	})
	f.clock.Advance(time.Second)
	eventually(t, "third pitch", func() bool { return f.rec.Count("Append") == 3 })
	if err := f.clock.WaitForTimer(); err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(2 * time.Second)
	if err := waitErr(t, errc); err != nil {
		t.Fatal(err)
	}
	if st := f.r.Status(); st.State != runner.StateFinished || st.LastSeq != 3 || st.Pace != 2 {
		t.Errorf("status %+v", st)
	}
}

func TestAbort(t *testing.T) {
	f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(repeat(events.TypePitch, 5)...)}, false, runner.Options{Pace: 1})
	errc := f.start()
	if err := f.clock.WaitForTimer(); err != nil {
		t.Fatal(err)
	}
	f.r.Abort()
	if err := waitErr(t, errc); !errors.Is(err, runner.ErrAborted) {
		t.Fatalf("err %v, want ErrAborted", err)
	}
	if f.rec.Count("Flush") != 1 || f.rec.Count("Finalize") != 0 || f.rec.Count("Append") != 1 {
		t.Errorf("calls %v", f.rec.Calls())
	}
	if f.r.Status().State != runner.StateAborted {
		t.Errorf("state %s", f.r.Status().State)
	}
	f.r.Pause() // controls after the end don't block
	if _, err := f.r.Run(context.Background()); err == nil {
		t.Error("second Run allowed")
	}
}

var playTypes = []events.Type{
	events.TypeGameStart, events.TypeLineupsAnnounced, events.TypeInningStart, events.TypePlateAppearanceStart,
	events.TypePitch, events.TypeBallInPlay, events.TypeFielded, events.TypeHit, events.TypeRunnerAdvance,
	events.TypeInningEnd, events.TypeInningStart, events.TypeGameEnd,
}

func TestCallOrderAndEnvelopes(t *testing.T) {
	f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(playTypes...)}, true, runner.Options{Pace: 1, KeepEvents: true})
	res, err := f.r.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.rec.Calls() {
		got = append(got, fmt.Sprintf("%s %d", c.Method, c.Seq))
	}
	var want []string
	want = append(want, "MarkInProgress 0")
	for i, typ := range playTypes {
		want = append(want, fmt.Sprintf("Append %d", i+1), fmt.Sprintf("Publish %d", i+1))
		if typ == events.TypeInningEnd {
			want = append(want, "Flush 0")
		}
	}
	want = append(want, "Flush 0", "Finalize 0")
	if !slices.Equal(got, want) {
		t.Fatalf("calls:\n got %v\nwant %v", got, want)
	}
	for i, env := range f.rec.Published() {
		if env.Seq != int64(i+1) || env.Narration == "" || env.DisplayMs <= 0 {
			t.Errorf("published %d: seq %d narration %q displayMs %d", i, env.Seq, env.Narration, env.DisplayMs)
		}
	}
	end := events.ExampleEvent(mustLookup(events.TypeGameEnd), 0).Payload.(events.GameEnd)
	if res.Status != runner.StatusFinal || res.LastSeq != int64(len(playTypes)) || res.AwayScore != end.Away ||
		res.HomeScore != end.Home || res.Reason != "walk_off" || len(res.Events) != len(playTypes) {
		t.Errorf("result %+v", res)
	}
	if rs := f.rec.Results(); len(rs) != 1 || rs[0].LastSeq != res.LastSeq {
		t.Errorf("finalized %v", rs)
	}
}

func mustLookup(t events.Type) events.TypeInfo {
	info, ok := events.Lookup(t)
	if !ok {
		panic(t)
	}
	return info
}

type panicky struct{ at int64 }

func (p panicky) Narrate(env events.Envelope, _ events.StateSnapshot) narration.Result {
	if env.Seq == p.at {
		panic("narrator exploded")
	}
	return narration.Result{Text: "ok"}
}

func TestPanicIsRecovered(t *testing.T) {
	f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(repeat(events.TypePitch, 5)...)}, true, runner.Options{Pace: 1},
		func(d *runner.Deps) {
			d.NewNarrator = func(engine.Setup) runner.Narrator { return panicky{at: 3} }
		})
	_, err := f.r.Run(context.Background())
	if !errors.Is(err, runner.ErrPanic) {
		t.Fatalf("err %v, want ErrPanic", err)
	}
	if f.rec.Count("Append") != 2 || f.rec.Count("Flush") != 1 || f.rec.Count("Finalize") != 0 {
		t.Errorf("calls %v", f.rec.Calls())
	}
	if f.r.Status().State != runner.StateFailed {
		t.Errorf("state %s", f.r.Status().State)
	}
}

func TestEngineError(t *testing.T) {
	boom := errors.New("engine boom")
	f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(events.TypePitch), Err: boom}, true, runner.Options{})
	if _, err := f.r.Run(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	if f.rec.Count("Flush") != 1 || f.rec.Count("Finalize") != 0 || f.r.Status().State != runner.StateFailed {
		t.Errorf("calls %v, state %s", f.rec.Calls(), f.r.Status().State)
	}
}

func TestSinkErrors(t *testing.T) {
	t.Run("retried", func(t *testing.T) {
		f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(repeat(events.TypePitch, 3)...)}, true, runner.Options{},
			func(d *runner.Deps) {
				d.Sink.(*runnertest.Recorder).AppendErr = func(n int) error {
					if n <= 2 {
						return errors.New("disk busy")
					}
					return nil
				}
			})
		if _, err := f.r.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(f.rec.Appended()) != 3 || f.rec.Count("AppendFailed") != 2 {
			t.Errorf("calls %v", f.rec.Calls())
		}
	})
	t.Run("gives up", func(t *testing.T) {
		f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(repeat(events.TypePitch, 3)...)}, true, runner.Options{},
			func(d *runner.Deps) {
				d.Sink.(*runnertest.Recorder).AppendErr = func(n int) error {
					if n >= 2 {
						return errors.New("disk full")
					}
					return nil
				}
			})
		if _, err := f.r.Run(context.Background()); !errors.Is(err, runner.ErrSink) {
			t.Fatalf("err %v, want ErrSink", err)
		}
		// The event that couldn't be stored was never published either.
		if f.rec.Count("AppendFailed") != 3 || f.rec.Count("Publish") != 1 || f.rec.Count("Finalize") != 0 {
			t.Errorf("calls %v", f.rec.Calls())
		}
	})
}

func TestNewValidates(t *testing.T) {
	rec := &runnertest.Recorder{}
	if _, err := runner.New(testSetup, runner.Deps{}, runner.Options{}); err == nil {
		t.Error("no deps accepted")
	}
	deps := rec.Deps()
	deps.NewNarrator = func(engine.Setup) runner.Narrator { return runnertest.FixedNarrator{} }
	if _, err := runner.New(testSetup, deps, runner.Options{Pace: -1}); err == nil {
		t.Error("negative pace accepted")
	}
	if _, err := runner.New(engine.Setup{}, deps, runner.Options{}); err == nil {
		t.Error("invalid setup accepted by the real engine")
	}
}

// ---------------------------------------------------------------- real games

func realGame(t *testing.T, seed uint64) (engine.Setup, runner.Deps, *runnertest.Recorder) {
	t.Helper()
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	lib, _, err := narration.Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatal(err)
	}
	rec := &runnertest.Recorder{}
	deps := rec.Deps()
	deps.Narration = lib
	deps.Clock = runnertest.NewFakeClock(true)
	return enginetest.RandomSetup(seed, c), deps, rec
}

func TestFullGame(t *testing.T) {
	setup, deps, rec := realGame(t, 7)
	r, err := runner.New(setup, deps, runner.Options{Pace: 0, KeepEvents: true})
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	evs := rec.Appended()
	want := enginetest.RunGame(t, setup) // the same game, straight from the engine
	if len(evs) != len(want) || len(res.Events) != len(evs) || res.LastSeq != int64(len(evs)) {
		t.Fatalf("%d events stored, engine made %d, result has %d (last seq %d)", len(evs), len(want), len(res.Events), res.LastSeq)
	}
	tagged := 0
	for i, ev := range evs {
		if ev.Seq != int64(i+1) || ev.Narration == "" || ev.DisplayMs <= 0 {
			t.Fatalf("event %d: seq %d narration %q displayMs %d", i, ev.Seq, ev.Narration, ev.DisplayMs)
		}
		if ev.Type != want[i].Type || ev.State != want[i].State {
			t.Fatalf("event %d differs from the engine's", i)
		}
		if len(ev.Tags) > 0 {
			tagged++
		}
	}
	if tagged == 0 {
		t.Error("no event carries tags")
	}
	end := evs[len(evs)-1].Payload.(events.GameEnd)
	if res.AwayScore != end.Away || res.HomeScore != end.Home || res.Innings != end.Innings || res.Final != evs[len(evs)-1].State {
		t.Errorf("result %+v vs game_end %+v", res, end)
	}
}

func TestSameSetupSameEnvelopes(t *testing.T) {
	run := func() []events.Envelope {
		setup, deps, rec := realGame(t, 11)
		r, err := runner.New(setup, deps, runner.Options{Pace: 1})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		return rec.Appended()
	}
	a, b := run(), run()
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two runs of the same setup differ")
	}
}
