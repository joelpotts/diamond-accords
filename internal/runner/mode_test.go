package runner_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/runner/runnertest"
)

func TestParseMode(t *testing.T) {
	for _, s := range []string{"live", "fast", "headless"} {
		m, err := runner.ParseMode(s)
		if err != nil || m.String() != s {
			t.Errorf("%s: %v %v", s, m, err)
		}
	}
	for _, s := range []string{"", "Live", "slow"} {
		_, err := runner.ParseMode(s)
		if err == nil || !strings.Contains(err.Error(), "live, fast or headless") {
			t.Errorf("%q: %v", s, err)
		}
	}
	var v struct{ Mode runner.Mode }
	if err := json.Unmarshal([]byte(`{"Mode":"fast"}`), &v); err != nil || v.Mode != runner.ModeFast {
		t.Errorf("json: %v %v", v.Mode, err)
	}
	if err := json.Unmarshal([]byte(`{"Mode":"turbo"}`), &v); err == nil {
		t.Error("json accepted turbo")
	}
	if b, _ := json.Marshal(v); string(b) != `{"Mode":"fast"}` {
		t.Errorf("marshal: %s", b)
	}
}

// modeFixture runs a scripted game in mode with the recorder as every real port.
func runMode(t *testing.T, mode runner.Mode, pace float64) (*runnertest.Recorder, *runnertest.FakeClock, *runner.Runner) {
	t.Helper()
	f := newFixture(t, &runnertest.Script{Batches: runnertest.Events(playTypes...)}, true,
		runner.Options{Mode: mode, Pace: pace})
	start := f.clock.Now()
	if _, err := f.r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if mode != runner.ModeLive && f.clock.Now() != start {
		t.Errorf("%s: the clock moved %v", mode, f.clock.Now().Sub(start))
	}
	return f.rec, f.clock, f.r
}

func TestModesWiring(t *testing.T) {
	n := len(playTypes)

	rec, clock, r := runMode(t, runner.ModeLive, 1)
	if len(rec.Published()) != n || len(rec.Appended()) != n || clock.TimersCreated() == 0 || rec.Count("Finalize") != 1 {
		t.Errorf("live: %d published, %d appended, %d timers, %d finalize",
			len(rec.Published()), len(rec.Appended()), clock.TimersCreated(), rec.Count("Finalize"))
	}
	if st := r.Status(); st.Mode != runner.ModeLive || st.Pace != 1 {
		t.Errorf("live status %+v", st)
	}

	rec, clock, r = runMode(t, runner.ModeFast, 1) // the pace is ignored
	if len(rec.Published()) != 0 || len(rec.Appended()) != n || clock.TimersCreated() != 0 ||
		rec.Count("MarkInProgress") != 1 || rec.Count("Finalize") != 1 {
		t.Errorf("fast: calls %v", rec.Calls())
	}
	if st := r.Status(); st.Mode != runner.ModeFast || st.Pace != 0 {
		t.Errorf("fast status %+v", st)
	}
	if err := r.SetSpeed(1); !errors.Is(err, runner.ErrNotPaced) {
		t.Errorf("fast SetSpeed: %v", err)
	}

	rec, clock, r = runMode(t, runner.ModeHeadless, 0)
	if calls := rec.Calls(); len(calls) != 0 || clock.TimersCreated() != 0 {
		t.Errorf("headless touched the real ports: %v", calls)
	}
	if err := r.SetSpeed(1); !errors.Is(err, runner.ErrNotPaced) {
		t.Errorf("headless SetSpeed: %v", err)
	}
}

func TestModeValidation(t *testing.T) {
	deps := (&runnertest.Recorder{}).Deps()
	deps.NewEngine = (&runnertest.Script{}).Engine()
	deps.NewNarrator = func(engine.Setup) runner.Narrator { return runnertest.FixedNarrator{} }
	if _, err := runner.New(testSetup, deps, runner.Options{Mode: "turbo"}); err == nil {
		t.Error("unknown mode accepted")
	}
	if _, err := runner.New(testSetup, deps, runner.Options{Mode: runner.ModeLive, Pace: -1}); err == nil {
		t.Error("negative live pace accepted")
	}
	// Headless needs no real ports at all.
	headless := runner.Deps{NewEngine: deps.NewEngine, NewNarrator: deps.NewNarrator}
	if _, err := runner.New(testSetup, headless, runner.Options{Mode: runner.ModeHeadless}); err != nil {
		t.Errorf("headless without ports: %v", err)
	}
}

func repoLibrary(t testing.TB) *narration.Library {
	t.Helper()
	lib, _, err := narration.Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

// The same seed gives the same envelopes, narration and displayMs
// included, whatever the mode.
func TestSameEnvelopesInEveryMode(t *testing.T) {
	setup, _, _ := realGame(t, 21)
	lib := repoLibrary(t)
	byMode := map[runner.Mode][]events.Envelope{}
	for _, mode := range []runner.Mode{runner.ModeLive, runner.ModeFast} {
		rec := &runnertest.Recorder{}
		deps := rec.Deps()
		deps.Narration = lib
		deps.Clock = runnertest.NewFakeClock(true)
		r, err := runner.New(setup, deps, runner.Options{Mode: mode, Pace: 1})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		byMode[mode] = rec.Appended()
	}
	res, evs, err := runner.RunHeadless(context.Background(), setup, lib, narration.Options{})
	if err != nil {
		t.Fatal(err)
	}
	byMode[runner.ModeHeadless] = evs

	if !reflect.DeepEqual(byMode[runner.ModeLive], byMode[runner.ModeFast]) ||
		!reflect.DeepEqual(byMode[runner.ModeLive], byMode[runner.ModeHeadless]) {
		t.Fatal("envelopes differ between modes")
	}
	for _, ev := range evs {
		if ev.Narration == "" || ev.DisplayMs == 0 {
			t.Fatalf("headless seq %d: narration %q displayMs %d", ev.Seq, ev.Narration, ev.DisplayMs)
		}
	}
	if res.LastSeq != int64(len(evs)) || res.Status != runner.StatusFinal {
		t.Errorf("result %+v", res)
	}
}

// A logger alone in the narration options keeps the default settings. A
// colour line for a common situation shows it: the default colour chance
// (0.3) adds some, a zeroed setting (0) none.
func TestHeadlessLoggerKeepsNarrationDefaults(t *testing.T) {
	fsys := fstest.MapFS{"zz_color.yaml": {Data: []byte(
		"- key: color\n  when: { situation: [bases_empty] }\n  text: [\"Nobody on.\"]\n")}}
	paths, _ := filepath.Glob("../../content/narration/*.yaml")
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		fsys[filepath.Base(p)] = &fstest.MapFile{Data: b}
	}
	lib, _, err := narration.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	setup, _, _ := realGame(t, 5)
	_, evs, err := runner.RunHeadless(context.Background(), setup, lib, narration.Options{Logger: discardLogger()})
	if err != nil {
		t.Fatal(err)
	}
	colour := 0
	for _, ev := range evs {
		if strings.Contains(ev.Narration, "\nNobody on.") {
			colour++
		}
	}
	if colour == 0 {
		t.Fatal("no colour lines: the logger-only options lost the default colour chance")
	}
}

func TestHeadlessGameIsFast(t *testing.T) {
	setup, _, _ := realGame(t, 3)
	lib := repoLibrary(t)
	start := time.Now()
	if _, _, err := runner.RunHeadless(context.Background(), setup, lib, narration.Options{}); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Errorf("headless game took %v", d)
	}
}

func BenchmarkHeadlessGame(b *testing.B) {
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		b.Fatal(err)
	}
	lib := repoLibrary(b)
	nopts := narration.Options{Logger: discardLogger()}
	b.ReportAllocs()
	for i := range b.N {
		b.StopTimer() // generating the teams isn't part of running the game
		setup := enginetest.RandomSetup(uint64(i), c)
		b.StartTimer()
		if _, _, err := runner.RunHeadless(context.Background(), setup, lib, nopts); err != nil {
			b.Fatal(err)
		}
	}
}
