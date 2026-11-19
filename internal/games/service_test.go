package games_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/games"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

type env struct {
	st       *store.Store
	hub      *realtime.Hub
	manager  *runner.Manager
	svc      *games.Service
	teams    []string
	finished chan runner.GameResult
	// failOK: a game failing is what the test expects (recovery mismatches)
	failOK bool
}

func newEnv(t *testing.T, maxGames int) *env {
	t.Helper()
	root := storetest.Root(t)
	st := storetest.New(t)
	teams := storetest.League(t, st, 2)
	c, err := simcfg.Load(filepath.Join(root, "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	lib, _, err := narration.Load(os.DirFS(filepath.Join(root, "content", "narration")))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := realtime.NewHub(realtime.Options{Logger: log})
	factory := games.NewFactory(games.FactoryDeps{
		Store: st, Hub: hub, Narration: lib, Logger: log, Pacing: runner.DefaultPacing(),
	})
	manager := runner.NewManager(maxGames, factory, &games.Lifecycle{Store: st, Logger: log}, log)
	e := &env{
		st: st, hub: hub, manager: manager, teams: teams, finished: make(chan runner.GameResult, 16),
		svc: &games.Service{Store: st, Manager: manager, Builder: &games.Builder{Store: st, Constants: c}, Logger: log},
	}
	manager.OnFinished(func(res runner.GameResult, err error) {
		if err != nil && !errors.Is(err, context.Canceled) && !e.failOK { // cleanup cancels running games
			t.Errorf("game %s: %v", res.GameID, err)
		}
		e.finished <- res
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = manager.Shutdown(ctx)
		hub.Close()
	})
	return e
}

func (e *env) wait(t *testing.T) runner.GameResult {
	t.Helper()
	select {
	case res := <-e.finished:
		return res
	case <-time.After(10 * time.Second):
		t.Fatal("game didn't finish")
		return runner.GameResult{}
	}
}

func ptr[T any](v T) *T { return &v }

func TestFastExhibition(t *testing.T) {
	e := newEnv(t, 5)
	ctx := context.Background()
	seed := uint64(1<<64 - 1) // above 2^63: must survive the int64 column
	started, err := e.svc.CreateExhibition(ctx, games.ExhibitionRequest{
		AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Seed: &seed, Mode: runner.ModeFast,
	})
	if err != nil {
		t.Fatal(err)
	}
	if started.Seed != seed || started.Mode != runner.ModeFast || len(started.GameID) != 29 {
		t.Fatalf("started %+v", started)
	}
	res := e.wait(t)
	g, err := e.st.R.GetGame(ctx, started.GameID)
	if err != nil {
		t.Fatal(err)
	}
	if g.Kind != "exhibition" || g.SeasonID != nil || uint64(g.Seed) != seed || g.EngineVersion != e.svc.Builder.Version() ||
		g.SchemaVersion != events.SchemaVersion || len(g.SetupSnapshot) < 1000 || g.Status != "final" {
		t.Fatalf("game row: kind %s season %v seed %d version %s schema %d snapshot %d bytes status %s",
			g.Kind, g.SeasonID, uint64(g.Seed), g.EngineVersion, g.SchemaVersion, len(g.SetupSnapshot), g.Status)
	}
	if n, _ := e.st.R.CountEvents(ctx, started.GameID); n != res.LastSeq {
		t.Fatalf("%d events stored, last seq %d", n, res.LastSeq)
	}
	if lines, _ := e.st.R.ListBattingLines(ctx, started.GameID); len(lines) != 18 {
		t.Fatalf("%d batting lines", len(lines))
	}
	if st := e.hub.Stats(); st.ActiveGames != 0 || st.FramesEncoded != 0 {
		t.Fatalf("a fast game reached the hub: %+v", st)
	}
}

func TestSameSeedSameLog(t *testing.T) {
	e := newEnv(t, 5)
	ctx := context.Background()
	var logs [2][]events.Envelope
	for i := range 2 {
		started, err := e.svc.CreateExhibition(ctx, games.ExhibitionRequest{
			AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Seed: ptr(uint64(12345)), Mode: runner.ModeFast,
		})
		if err != nil {
			t.Fatal(err)
		}
		e.wait(t)
		if logs[i], err = e.st.ListEventsAfter(ctx, started.GameID, 0, 100_000); err != nil {
			t.Fatal(err)
		}
	}
	if len(logs[0]) != len(logs[1]) {
		t.Fatalf("%d vs %d events", len(logs[0]), len(logs[1]))
	}
	for i := range logs[0] {
		a, b := logs[0][i], logs[1][i]
		a.GameID, b.GameID = "", ""
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("event %d differs:\n%+v\n%+v", i+1, a, b)
		}
	}
}

func TestLiveExhibitionPublishes(t *testing.T) {
	e := newEnv(t, 5)
	started, err := e.svc.CreateExhibition(context.Background(), games.ExhibitionRequest{
		AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Mode: runner.ModeLive, Pace: ptr(0.0),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := e.wait(t)
	_, backlog, err := e.hub.SubscribeGame(started.GameID, 0)
	if err != nil || len(backlog.Frames) == 0 {
		t.Fatalf("hub has %d frames for the game: %v", len(backlog.Frames), err)
	}
	_, snap := e.hub.SubscribeLive(nil)
	if len(snap) < 100 || res.Status != runner.StatusFinal {
		t.Fatalf("live snapshot %q", snap)
	}
}

func TestCapacityLeavesNoOrphan(t *testing.T) {
	e := newEnv(t, 1)
	ctx := context.Background()
	req := games.ExhibitionRequest{AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Mode: runner.ModeLive} // pace 1: holds its slot
	first, err := e.svc.CreateExhibition(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateExhibition(ctx, req); !errors.Is(err, runner.ErrAtCapacity) {
		t.Fatalf("second exhibition: %v", err)
	}
	// The first game may still read "scheduled" until its runner marks it
	// in progress (on its own goroutine); the refused second one must not
	// be there at all.
	all, _ := e.st.R.ListGamesByStatus(ctx, "scheduled")
	for _, g := range all {
		if g.ID != first.GameID {
			t.Fatalf("orphan game left scheduled: %s", g.ID)
		}
	}
	// Running it again is refused while it runs.
	if _, err := e.svc.Run(ctx, first.GameID, runner.ModeLive, nil); !errors.Is(err, runner.ErrAlreadyRunning) {
		t.Fatalf("run while running: %v", err)
	}
}

func TestRunScheduledGameFast(t *testing.T) {
	e := newEnv(t, 5)
	ctx := context.Background()
	// A game created without a setup (as the scheduler will): Run builds it.
	if err := e.st.W.CreateGame(ctx, db.CreateGameParams{
		ID: "G-1", Kind: "exhibition", AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Seed: 77,
		EngineVersion: "old", SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}",
	}); err != nil {
		t.Fatal(err)
	}
	started, err := e.svc.Run(ctx, "G-1", runner.ModeFast, nil)
	if err != nil || started.Mode != runner.ModeFast {
		t.Fatalf("%+v %v", started, err)
	}
	e.wait(t)
	g, _ := e.st.R.GetGame(ctx, "G-1")
	if g.Status != "final" || g.EngineVersion != e.svc.Builder.Version() || len(g.SetupSnapshot) < 1000 {
		t.Fatalf("game %s, version %s", g.Status, g.EngineVersion)
	}
	if e.hub.Stats().FramesEncoded != 0 {
		t.Fatal("fast game published to the hub")
	}
	if _, err := e.svc.Run(ctx, "G-1", runner.ModeFast, nil); !errors.Is(err, games.ErrGameFinal) {
		t.Fatalf("run a final game: %v", err)
	}
	if _, err := e.svc.Run(ctx, "nope", runner.ModeFast, nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("run an unknown game: %v", err)
	}
	if _, err := e.svc.Run(ctx, "G-1", runner.ModeHeadless, nil); !errors.Is(err, games.ErrBadMode) {
		t.Fatalf("headless over the API: %v", err)
	}
}

func TestReplayFailedGame(t *testing.T) {
	e := newEnv(t, 5)
	ctx := context.Background()
	started, err := e.svc.CreateExhibition(ctx, games.ExhibitionRequest{
		AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Seed: ptr(uint64(5)), Mode: runner.ModeFast,
	})
	if err != nil {
		t.Fatal(err)
	}
	first := e.wait(t)
	// Pretend it broke: put it back to in_progress, then failed.
	if _, err := e.st.W.UpdateGameStatus(ctx, db.UpdateGameStatusParams{Status: "in_progress", ID: started.GameID}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkFailed(ctx, started.GameID, "simulated bug"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Run(ctx, started.GameID, runner.ModeFast, nil); !errors.Is(err, games.ErrGameFailed) {
		t.Fatalf("run a failed game: %v", err)
	}
	if _, err := e.svc.Replay(ctx, started.GameID, runner.ModeFast, nil); err != nil {
		t.Fatal(err)
	}
	second := e.wait(t)
	g, _ := e.st.R.GetGame(ctx, started.GameID)
	if g.Status != "final" || g.FailureReason != nil || second.LastSeq != first.LastSeq || second.AwayScore != first.AwayScore {
		t.Fatalf("replayed game %s, %+v vs %+v", g.Status, second, first)
	}
	if _, err := e.svc.Replay(ctx, started.GameID, runner.ModeFast, nil); !errors.Is(err, store.ErrNotFailed) {
		t.Fatalf("replay a final game: %v", err)
	}
}

func TestExhibitionValidation(t *testing.T) {
	e := newEnv(t, 5)
	ctx := context.Background()
	for name, tc := range map[string]struct {
		req  games.ExhibitionRequest
		want error
	}{
		"same team":    {games.ExhibitionRequest{AwayTeamID: e.teams[0], HomeTeamID: e.teams[0]}, games.ErrSameTeam},
		"unknown team": {games.ExhibitionRequest{AwayTeamID: e.teams[0], HomeTeamID: "t_nope"}, games.ErrTeamNotFound},
		"bad mode":     {games.ExhibitionRequest{AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Mode: "turbo"}, games.ErrBadMode},
		"bad pace":     {games.ExhibitionRequest{AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Pace: ptr(-1.0)}, games.ErrBadPace},
	} {
		if _, err := e.svc.CreateExhibition(ctx, tc.req); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

// The claim is MarkInProgress: a second one finds the game already in
// progress and reports runner.ErrClaimLost (E11.4), not a failure.
func TestLifecycleSecondClaimIsLost(t *testing.T) {
	e := newEnv(t, 1)
	ctx := context.Background()
	if err := e.st.W.CreateGame(ctx, db.CreateGameParams{
		ID: "G-CLAIM", Kind: "exhibition", AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Seed: 1,
		EngineVersion: "test", SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}",
	}); err != nil {
		t.Fatal(err)
	}
	lc := &games.Lifecycle{Store: e.st}
	if err := lc.MarkInProgress(ctx, "G-CLAIM", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := lc.MarkInProgress(ctx, "G-CLAIM", time.Now()); !errors.Is(err, runner.ErrClaimLost) || !errors.Is(err, store.ErrNotScheduled) {
		t.Errorf("second claim: %v", err)
	}
}
