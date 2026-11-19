package league_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/games"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// stack is the real machinery for one "process": hub, runner manager,
// recoverer and scheduler over a shared store.
type stack struct {
	manager *runner.Manager
	sched   *league.SeasonScheduler
	hub     *realtime.Hub
	errs    chan error
}

func newStack(t *testing.T, st *store.Store, slots int) *stack {
	t.Helper()
	lib, _, err := narration.Load(os.DirFS(filepath.Join(storetest.Root(t), "content", "narration")))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := realtime.NewHub(realtime.Options{Logger: log})
	factory := games.NewFactory(games.FactoryDeps{Store: st, Hub: hub, Narration: lib, Logger: log, Pacing: runner.DefaultPacing()})
	manager := runner.NewManager(slots, factory, &games.Lifecycle{Store: st, Logger: log}, log)
	b := builder(t, st)
	s := &stack{manager: manager, hub: hub, errs: make(chan error, 100)}
	// Any game that doesn't finish cleanly fails the test (shutdown aside).
	manager.OnFinished(func(res runner.GameResult, err error) {
		if err != nil && !errors.Is(err, context.Canceled) {
			s.errs <- errors.Join(errors.New(res.GameID), err)
		}
	})
	s.sched = league.NewSeasonScheduler(league.SchedulerDeps{
		Store: st, Games: manager, Setups: league.BuilderSetups{Builder: b}, Hub: hub, Logger: log, Poll: 50 * time.Millisecond,
		Recovery: &games.Recoverer{Store: st, Manager: manager, Builder: b, Logger: log},
	})
	return s
}

func (s *stack) stop(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.manager.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	s.hub.Close()
}

// waitFor polls cond until it holds or time runs out.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The dev season end to end with the real runner: its slots are long past
// (January 2026), so every game catches up in fast mode. The scheduler is
// stopped mid-season (the manager shuts down as on SIGTERM, leaving games
// in progress) and a new one on the same database recovers and finishes
// it: every game final once, standings adding up, the season completed.
func TestSchedulerSeasonEndToEndWithRestart(t *testing.T) {
	if testing.Short() {
		t.Skip("plays a 60-game season")
	}
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 6, 2, 1)
	ctx := context.Background()
	season, err := league.CreateSeason(ctx, st, league.Dev(), league.CreateOptions{RosterFrom: storetest.Season, Scheduler: league.ScheduleWith(schedule.Games, nil)})
	if err != nil {
		t.Fatal(err)
	}
	finals := func() int {
		rows, err := st.R.ListSeasonGames(ctx, &season)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, r := range rows {
			if r.Status == store.StatusFinal {
				n++
			}
		}
		return n
	}

	first := newStack(t, st, 2)
	if err := first.sched.Start(ctx, season); err != nil {
		t.Fatal(err)
	}
	runCtx, stopRun := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- first.sched.Run(runCtx) }()
	waitFor(t, "the first games", func() bool { return finals() >= 12 })
	stopRun()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run returned %v", err)
	}
	first.stop(t)
	inProgress := 0
	for _, r := range mustRows(t, st, season) {
		if r.Status == store.StatusInProgress {
			inProgress++
		}
	}
	t.Logf("stopped with %d final, %d in progress", finals(), inProgress)

	second := newStack(t, st, 4)
	runCtx, stopRun = context.WithCancel(ctx)
	defer stopRun()
	go func() { done <- second.sched.Run(runCtx) }()
	waitFor(t, "the season to complete", func() bool {
		row, err := st.R.GetSeason(ctx, season)
		return err == nil && row.Status == league.StatusCompleted
	})
	stopRun()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run returned %v", err)
	}
	second.stop(t)
	close(first.errs)
	close(second.errs)
	for _, ch := range []chan error{first.errs, second.errs} {
		for err := range ch {
			t.Error(err)
		}
	}

	if n := finals(); n != 60 {
		t.Fatalf("%d final games, want 60", n)
	}
	// Every game's log is complete and contiguous: a double start would
	// have hit the (game_id, seq) primary key or left a gap.
	for _, r := range mustRows(t, st, season) {
		last, err := st.LastSeq(ctx, r.ID)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := st.R.CountEvents(ctx, r.ID); err != nil || n != last || last < 100 {
			t.Errorf("%s: %d events, last seq %d (%v)", r.ID, n, last, err)
		}
	}
	standings, err := st.R.ListSeasonStandings(ctx, season)
	if err != nil {
		t.Fatal(err)
	}
	var w, l int64
	for _, s := range standings {
		w += s.W
		l += s.L
	}
	if w != 60 || l != 60 {
		t.Errorf("standings: %d wins and %d losses, want 60 each", w, l)
	}

	// A replay from setup_snapshot alone reproduces the stored game.
	g, err := st.R.GetGame(ctx, mustRows(t, st, season)[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	snap, ok, err := games.ParseSnapshot(g.SetupSnapshot)
	if err != nil || !ok {
		t.Fatalf("snapshot: %v", err)
	}
	if len(snap.Away.Players) != 9 || len(snap.Home.Players) != 9 || snap.Park.Name == "" || snap.Rules.Innings != 9 {
		t.Fatalf("snapshot away %d, home %d players, park %q, rules %+v", len(snap.Away.Players), len(snap.Home.Players), snap.Park.Name, snap.Rules)
	}
	manifest, err := hooks.ParseManifest(g.Hooks)
	if err != nil {
		t.Fatal(err)
	}
	prep, err := builder(t, st).Prepare(g.ID, uint64(g.Seed), snap, &manifest)
	if err != nil {
		t.Fatal(err)
	}
	replayed := enginetest.RunGame(t, prep.Setup)
	stored, err := st.ListEventsAfter(ctx, g.ID, 0, 100000)
	if err != nil {
		t.Fatal(err)
	}
	plain := make([]events.Event, len(stored))
	for i, ev := range stored {
		ev.Narration, ev.DisplayMs, ev.Tags = "", 0, nil // added by the runner, not the engine
		plain[i] = ev
	}
	if a, b := enginetest.Encode(replayed), enginetest.Encode(plain); string(a) != string(b) {
		la, lb := bytes.Split(a, []byte("\n")), bytes.Split(b, []byte("\n"))
		for i := range min(len(la), len(lb)) {
			if !bytes.Equal(la[i], lb[i]) {
				t.Logf("first difference at line %d:\n%s\n%s", i, la[i], lb[i])
				break
			}
		}

		t.Errorf("the replay from setup_snapshot differs from the stored game (%d vs %d events)", len(replayed), len(plain))
	}
}

func mustRows(t *testing.T, st *store.Store, season league.SeasonID) []db.ListSeasonGamesRow {
	t.Helper()
	rows, err := st.R.ListSeasonGames(context.Background(), &season)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// PrepareSetup decides nothing: the same database state gives the same
// setup_snapshot bytes, with the season's rules.
func TestPrepareSetupIsDeterministic(t *testing.T) {
	h := newHarness(t, 10)
	ctx := context.Background()
	row := h.games_(t)[0]
	g := league.StartableGame{ID: row.ID, GameDay: 1, Away: row.AwayTeamID, Home: row.HomeTeamID,
		ScheduledAt: scheduledAt(t, row.ScheduledAt), Seed: uint64(row.Seed)}
	setups := league.BuilderSetups{Builder: builder(t, h.st)}
	a, err := setups.PrepareSetup(ctx, h.season, h.cfg, g)
	if err != nil {
		t.Fatal(err)
	}
	b, err := setups.PrepareSetup(ctx, h.season, h.cfg, g)
	if err != nil {
		t.Fatal(err)
	}
	sa, ha, _ := a.Rows()
	sb, hb, _ := b.Rows()
	if sa != sb || ha != hb {
		t.Error("two PrepareSetup calls gave different snapshots")
	}
	if a.Setup.Seed != uint64(row.Seed) || a.Setup.Rules != h.cfg.Rules.Engine() || a.Setup.Version == "" {
		t.Errorf("setup seed %d, rules %+v, version %q", a.Setup.Seed, a.Setup.Rules, a.Setup.Version)
	}
}
