package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"baseball-sim/internal/api"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/games"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/storetest"
)

func testApp(t *testing.T) app {
	t.Helper()
	prodEnv(t, map[string]string{"ADMIN_TOKEN": "t", "DATABASE_PATH": "/unused.db"})
	a, err := setup(io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	a.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	return a
}

func get(t *testing.T, h http.Handler, path string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code
}

// /readyz turns 503 as soon as shutdown starts; /healthz stays 200.
func TestReadinessFlipsWhenDraining(t *testing.T) {
	a := testApp(t)
	d := &draining{}
	h := newHandler(a, nil, gameServices{draining: d})
	if c := get(t, h, "/readyz"); c != http.StatusOK {
		t.Fatalf("/readyz before = %d", c)
	}
	d.on.Store(true)
	if c := get(t, h, "/readyz"); c != http.StatusServiceUnavailable {
		t.Errorf("/readyz while draining = %d, want 503", c)
	}
	if c := get(t, h, "/healthz"); c != http.StatusOK {
		t.Errorf("/healthz while draining = %d, want 200", c)
	}
}

func TestSecondSignalExitsAtOnce(t *testing.T) {
	sigs := make(chan os.Signal, 2)
	exited := make(chan int, 1)
	go forceExitOnSignal(sigs, func(code int) { exited <- code }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	select {
	case code := <-exited:
		t.Fatalf("exited with %d before a second signal", code)
	case <-time.After(50 * time.Millisecond):
	}
	sigs <- os.Interrupt
	select {
	case code := <-exited:
		if code != 1 {
			t.Errorf("exit code %d, want 1", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no exit after the second signal")
	}
}

// lastSeqs is max(seq) in game_events for each game.
func lastSeqs(t *testing.T, st *store.Store, ids []string) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for _, id := range ids {
		var n int64
		if err := st.ReadDB().QueryRow(`SELECT COALESCE(max(seq), 0) FROM game_events WHERE game_id = ?`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[id] = n
	}
	return out
}

func storedLog(t *testing.T, st *store.Store, id string) []events.Envelope {
	t.Helper()
	evs, err := st.ListEventsAfter(context.Background(), id, 0, 100000)
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func gameStatus(t *testing.T, st *store.Store, id string) string {
	t.Helper()
	var s string
	if err := st.ReadDB().QueryRow(`SELECT status FROM games WHERE id = ?`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// The E14.2 scenario: 5 live games and 50 stream viewers, then the
// shutdown sequence. It must be quick and clean, every stream must end,
// each game must keep what it had published and stay in_progress, and a
// restart must carry each one on to exactly the log an uninterrupted run
// has.
func TestShutdownWithLiveGamesAndViewers(t *testing.T) {
	a := testApp(t)
	st := storetest.New(t)
	teams := storetest.League(t, st, 6)
	gs := newGameServices(a, st)
	gs.manager.OnFinished(func(runner.GameResult, error) {})

	srv := api.NewHTTPServer("127.0.0.1:0", newHandler(a, st, gs))
	srv.RegisterOnShutdown(gs.hub.Close)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	base := "http://" + ln.Addr().String()

	goroutinesBefore := runtime.NumGoroutine()

	ctx := context.Background()
	var ids []string
	seeds := map[string]uint64{}
	pace := 0.01 // a game takes about 9 s: still running when shutdown starts
	for i := range 5 {
		seed := uint64(70 + i)
		s, err := gs.games.CreateExhibition(ctx, games.ExhibitionRequest{
			AwayTeamID: teams[i], HomeTeamID: teams[i+1], Seed: &seed, Mode: runner.ModeLive, Pace: &pace,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.GameID)
		seeds[s.GameID] = seed
	}

	// 50 viewers: 10 on each game's stream... and the live stream for the rest.
	var wg sync.WaitGroup
	var mu sync.Mutex
	ended := 0
	for i := range 50 {
		path := "/api/v1/stream/live"
		if i%2 == 0 {
			path = "/api/v1/stream/games/" + ids[i/2%5]
		}
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer resp.Body.Close()
			_, _ = io.Copy(io.Discard, resp.Body) // returns when the stream ends
			mu.Lock()
			ended++
			mu.Unlock()
		}()
	}
	waitFor(t, 5*time.Second, "every game to have stored some events", func() bool {
		for _, n := range lastSeqs(t, st, ids) {
			if n < 20 {
				return false
			}
		}
		return true
	})

	schedDone := make(chan struct{}) // the scheduler's loop, already finished
	close(schedDone)
	plan := shutdownPlan{
		logger: a.logger, timeout: 25 * time.Second, draining: gs.draining,
		stopDemo: func() {}, stopScheduler: func() {}, schedDone: schedDone, gs: gs, srv: srv,
		st: nil, // the test reads the store afterwards
	}
	start := time.Now()
	if err := plan.run(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("shutdown took %v, want under 5 s", took)
	}
	if !gs.draining.on.Load() {
		t.Error("readiness never flipped")
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%d of 50 streams were still open after shutdown", 50-ended)
	}
	if gs.manager.Running() != 0 {
		t.Errorf("%d games still running", gs.manager.Running())
	}
	if _, err := http.Get(base + "/healthz"); err == nil {
		t.Error("the server still accepts connections")
	}

	// Every game stopped mid-game, in_progress, with a contiguous log that
	// is a prefix of an uninterrupted run.
	builder := newBuilder(a, st)
	nopts := narration.Options{RepeatWindow: a.cfg.NarrationRepeatWindow, RepeatPenalty: a.cfg.NarrationRepeatPenalty, ColorChance: a.cfg.NarrationColorChance}
	reference := map[string][]events.Envelope{}
	stopped := lastSeqs(t, st, ids)
	for i, id := range ids {
		if gameStatus(t, st, id) != store.StatusInProgress {
			t.Errorf("game %s is %s, want in_progress", id, gameStatus(t, st, id))
		}
		prep, err := builder.Build(ctx, id, teams[i], teams[i+1], seeds[id], games.RosterSeason)
		if err != nil {
			t.Fatal(err)
		}
		_, ref, err := runner.RunHeadless(ctx, prep.Setup, a.narration, nopts)
		if err != nil {
			t.Fatal(err)
		}
		reference[id] = ref
		log := storedLog(t, st, id)
		if int64(len(log)) != stopped[id] || stopped[id] >= int64(len(ref)) {
			t.Errorf("game %s: %d events stored, max seq %d of %d: want a contiguous, unfinished log", id, len(log), stopped[id], len(ref))
		}
		for j, ev := range log {
			if ev.Seq != ref[j].Seq || ev.Type != ref[j].Type || ev.Narration != ref[j].Narration {
				t.Fatalf("game %s: event %d differs from the uninterrupted run", id, j+1)
			}
		}
	}

	// No goroutines left behind (the viewers' connections go with the server).
	http.DefaultClient.CloseIdleConnections()
	waitFor(t, 5*time.Second, "goroutines to settle", func() bool { return runtime.NumGoroutine() <= goroutinesBefore+5 })

	// The restart: recovery carries every game on from where it stopped, in
	// fast mode, to the log an uninterrupted run has.
	gs2 := newGameServices(a, st)
	reports := gs2.recoverer.RecoverAll(ctx, runner.ModeFast, 1)
	if len(reports) != len(ids) {
		t.Fatalf("recovered %d games, want %d: %+v", len(reports), len(ids), reports)
	}
	for _, rep := range reports {
		if rep.Outcome != games.OutcomeResumed {
			t.Errorf("game %s: %v, want resumed", rep.GameID, rep.Outcome)
		}
	}
	waitFor(t, 30*time.Second, "the recovered games to finish", func() bool {
		for _, id := range ids {
			if gameStatus(t, st, id) != store.StatusFinal {
				return false
			}
		}
		return true
	})
	for _, id := range ids {
		log, ref := storedLog(t, st, id), reference[id]
		if len(log) != len(ref) {
			t.Fatalf("game %s: %d events after recovery, %d in the uninterrupted run", id, len(log), len(ref))
		}
		for j := range log {
			a, _ := json.Marshal(log[j])
			b, _ := json.Marshal(ref[j])
			if !bytes.Equal(a, b) {
				t.Fatalf("game %s: event %d differs after recovery:\n%s\n%s", id, j+1, a, b)
			}
		}
	}
	_ = gs2.manager.Shutdown(ctx)
	gs2.hub.Close()
}

// A step that can't finish in time is reported, and the rest still runs.
func TestShutdownReportsAStepThatRunsOutOfTime(t *testing.T) {
	a := testApp(t)
	st := storetest.New(t)
	gs := newGameServices(a, st)
	srv := api.NewHTTPServer("127.0.0.1:0", newHandler(a, st, gs))
	stuck := make(chan struct{}) // a scheduler that never returns
	plan := shutdownPlan{
		logger: a.logger, timeout: 100 * time.Millisecond, draining: gs.draining,
		stopDemo: func() {}, stopScheduler: func() {}, schedDone: stuck, gs: gs, srv: srv,
	}
	err := plan.run()
	if err == nil || !strings.Contains(err.Error(), "scheduler") || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want the scheduler's deadline", err)
	}
	if !gs.draining.on.Load() {
		t.Error("readiness didn't flip")
	}
}

func waitFor(t *testing.T, d time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
