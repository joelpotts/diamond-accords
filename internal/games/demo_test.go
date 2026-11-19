package games_test

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"baseball-sim/internal/games"
	"baseball-sim/internal/runner"
)

// The demo keeps its games going: never more than Games at once, each
// between two different teams, and finished ones replaced.
func TestDemoKeepsGamesRunning(t *testing.T) {
	e := newEnv(t, 10)
	go func() { // the env's OnFinished channel holds 16; keep it drained
		for range e.finished { //nolint:revive // drain
		}
	}()
	demo := &games.Demo{
		Service: e.svc, Games: 2, Pace: 0.001, Interval: 5 * time.Millisecond, Gap: 20 * time.Millisecond,
		Logger: e.svc.Logger, Rand: rand.New(rand.NewPCG(1, 2)),
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		demo.Run(ctx)
		close(done)
	}()

	maxRunning := 0
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		maxRunning = max(maxRunning, e.manager.Running())
		if n, _ := e.st.R.ListGamesByStatus(context.Background(), "final"); len(n) >= 3 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	cancel()
	<-done

	finals, _ := e.st.R.ListGamesByStatus(context.Background(), "final")
	if len(finals) < 3 {
		t.Fatalf("%d games finished: finished games weren't replaced", len(finals))
	}
	if maxRunning > 2 {
		t.Fatalf("%d games ran at once, want at most 2", maxRunning)
	}
	for _, g := range finals {
		if g.AwayTeamID == g.HomeTeamID || g.Kind != "exhibition" {
			t.Fatalf("game %s: %s vs %s (%s)", g.ID, g.AwayTeamID, g.HomeTeamID, g.Kind)
		}
	}
}

// After a restart the demo adopts the exhibitions recovery resumed and
// doesn't start more than Games in all.
func TestDemoAdoptsRecoveredGames(t *testing.T) {
	e := newEnv(t, 10)
	e.crashed(t, "EX-OLD", 3, 50)
	if _, err := e.recoverer().Recover(context.Background(), "EX-OLD", runner.ModeLive, 1); err != nil {
		t.Fatal(err)
	}
	demo := &games.Demo{Service: e.svc, Games: 1, Pace: 1, Interval: 5 * time.Millisecond, Logger: e.svc.Logger, Adopt: []string{"EX-OLD"}}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	demo.Run(ctx)
	if n := e.manager.Running(); n != 1 {
		t.Fatalf("%d games running, want just the adopted one", n)
	}
}
