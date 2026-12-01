package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"baseball-sim/internal/api"
	"baseball-sim/internal/store"
)

// draining flips /readyz to 503 the moment shutdown starts, so a proxy or
// orchestrator stops sending new traffic while the games are stopped
// (E14.2). /healthz stays 200 until the process exits: it says the process
// is alive, not that it should get traffic.
type draining struct{ on atomic.Bool }

func (d *draining) check() api.ReadinessCheck {
	return api.Check("draining", func(context.Context) error {
		if d.on.Load() {
			return errors.New("shutting down")
		}
		return nil
	})
}

// shutdownPlan is everything the shutdown sequence stops, in the order it
// stops it.
type shutdownPlan struct {
	logger   *slog.Logger
	timeout  time.Duration
	draining *draining

	stopDemo      context.CancelFunc
	stopCycle     context.CancelFunc // nil: no cycle (a random league)
	cycleDone     <-chan struct{}    // closed when the cycle's loop has returned
	stopScheduler context.CancelFunc
	schedDone     <-chan struct{} // closed when the scheduler's loop has returned

	gs  gameServices
	srv *http.Server
	st  *store.Store
}

// run is the E14.2 sequence, producers before consumers, all inside one
// deadline (timeout):
//
//  1. /readyz starts answering 503;
//  2. the weekly cycle (E16.4), then the scheduler and the demo stop, so
//     nothing new starts;
//  3. every game stops at its next event boundary and flushes its writer;
//     the games stay in_progress, which is what recovery looks for;
//  4. the hub closes, which ends every stream (viewers reconnect after
//     their retry delay and get a snapshot, or resume with Last-Event-ID);
//  5. the HTTP server drains its other requests. The streams are already
//     closed: Shutdown never waits out an SSE handler by itself;
//  6. the store closes, checkpointing the WAL into the database file.
//
// A step that fails or runs out of time is logged and the sequence goes on:
// what a game didn't flush, recovery replays from its seed. It returns the
// first error.
func (p shutdownPlan) run() error {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()
	var first error
	fail := func(step string, err error) {
		p.logger.Error("shutdown step failed", "step", step, "err", err)
		if first == nil {
			first = fmt.Errorf("shutdown: %s: %w", step, err)
		}
	}

	p.draining.on.Store(true)

	p.stopDemo()
	if p.stopCycle != nil {
		p.stopCycle()
		select {
		case <-p.cycleDone:
		case <-ctx.Done():
			fail("cycle", ctx.Err())
		}
	}
	p.stopScheduler()
	select {
	case <-p.schedDone:
	case <-ctx.Done():
		fail("scheduler", ctx.Err())
	}

	running := p.gs.manager.Running()
	if err := p.gs.manager.Shutdown(ctx); err != nil {
		fail("games", err)
	}

	p.gs.hub.Close()

	if err := p.srv.Shutdown(ctx); err != nil {
		fail("http", err)
		_ = p.srv.Close() // out of time: cut the connections
	}

	if p.st != nil {
		if err := p.st.Close(); err != nil {
			fail("store", err)
		}
	}
	p.logger.Info("shutdown complete", "games_stopped", running, "duration", time.Since(start).Round(time.Millisecond), "clean", first == nil)
	return first
}

// forceExitOnSignal exits at once, with code 1, if a second signal arrives
// while the first one's shutdown is still running.
func forceExitOnSignal(sigs <-chan os.Signal, exit func(int), logger *slog.Logger) {
	if s, ok := <-sigs; ok {
		logger.Error("second signal during shutdown: exiting now", "signal", s.String())
		exit(1)
	}
}
