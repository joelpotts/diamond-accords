// Command server runs the API, SSE streams, scheduler and game runners.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/api"
	"baseball-sim/internal/config"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/games"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"

	_ "baseball-sim/internal/abilities/code" // registers the code abilities (E9.2)
)

// app is what setup loads before the server starts serving.
type app struct {
	cfg           config.Config
	logger        *slog.Logger
	constants     engine.Constants
	engineVersion string // engine.Version(constants), recorded with every game
	narration     *narration.Reloader
	abilities     *abilities.Registry // data (content/abilities) and code abilities, validated at start (E9.1, E9.2)
	flavor        *flavor.Catalog     // content/flavor, validated at start (E10.4)
}

// newHandler builds the HTTP API. st may be nil (tests), which leaves out
// the db readiness check; gs.games and gs.hub may be nil too, which leaves
// out the game routes and the streams.
func newHandler(a app, st *store.Store, gs gameServices) http.Handler {
	d := api.Deps{Logger: a.logger, Config: a.cfg, EngineVersion: a.engineVersion}
	if st != nil {
		d.Store, d.Events, d.GameReader, d.Teams, d.League = st, st, st, st, st
	}
	if gs.games != nil {
		d.Games = gs.games
	}
	if gs.hub != nil {
		d.Hub, d.LiveState = gs.hub, gs.hub
	}
	if gs.seasons != nil {
		d.Seasons = gs.seasons
	}
	if gs.scheduler != nil {
		// Ready only while the season scheduler's loop keeps ticking (E11.4).
		d.Checks = append(d.Checks, api.Check("scheduler", gs.scheduler.Healthy))
	}
	d.SPA, _ = spaFS(a.cfg.SPADir) // the web app, if one is built in or SPA_DIR names one (E14.3)
	return api.New(d)
}

// gameServices wires the M2 game machinery (E3.5): the hub, the runner
// manager whose runners write to the store and publish to the hub, and the
// service the admin API calls.
type gameServices struct {
	hub       *realtime.Hub
	manager   *runner.Manager
	games     *games.Service
	recoverer *games.Recoverer
	scheduler *league.SeasonScheduler // starts season games (E11.4)
	seasons   *league.Admin           // the admin season controls (E11.7)
}

func newGameServices(a app, st *store.Store) gameServices {
	cfg := a.cfg
	hub := realtime.NewHub(realtime.Options{
		Logger: a.logger, SubscriberBuffer: cfg.HubSubscriberBuffer, RingSize: cfg.HubRingSize,
	})
	lifecycle := &games.Lifecycle{Store: st, Logger: a.logger}
	factory := games.NewFactory(games.FactoryDeps{
		Store: st, Hub: hub, Narration: a.narration, Logger: a.logger,
		NarrationOptions: narration.Options{
			RepeatWindow: cfg.NarrationRepeatWindow, RepeatPenalty: cfg.NarrationRepeatPenalty,
			ColorChance: cfg.NarrationColorChance,
		},
		Pacing: runner.PacingFromConfig(cfg.RunnerPacing),
		Writer: store.WriterOptions{Logger: a.logger},
	})
	manager := runner.NewManager(cfg.MaxConcurrentGames, factory, lifecycle, a.logger)
	// Each game's hooks: the players' abilities (E9.2); the global events
	// join with E10.5.
	// The global hooks (the weather, E10.1; flavor events, E10.4), then each roster's abilities.
	builder := &games.Builder{Store: st, Constants: a.constants,
		Planner: games.Planners{games.GlobalEvents{Flavor: a.flavor}, games.RosterAbilities{Registry: a.abilities}}}
	recoverer := &games.Recoverer{Store: st, Manager: manager, Builder: builder, Logger: a.logger}
	svc := &games.Service{Store: st, Manager: manager, Logger: a.logger, Builder: builder, Recoverer: recoverer}
	scheduler := league.NewSeasonScheduler(league.SchedulerDeps{
		Store: st, Games: manager, Setups: league.BuilderSetups{Builder: builder}, Recovery: recoverer, Hub: hub,
		Poll: cfg.SchedulerPollInterval, CatchUp: cfg.SchedulerCatchUpThreshold, Logger: a.logger,
	})
	seasons := &league.Admin{Store: st, Scheduler: scheduler, Generate: schedule.Games, Logger: a.logger}
	return gameServices{hub: hub, manager: manager, games: svc, recoverer: recoverer, scheduler: scheduler, seasons: seasons}
}

// shutdown stops the games (each flushes its events; they stay in_progress
// for recovery) and closes every stream.
func (g gameServices) shutdown(ctx context.Context, logger *slog.Logger) {
	if err := g.manager.Shutdown(ctx); err != nil {
		logger.Error("stopping games", "err", err)
	}
	g.hub.Close()
}

// setup loads and validates everything the server needs before it serves:
// process config, the logger and the YAML config files. It logs the
// "server starting" line. Split from main so tests can drive it.
func setup(logOut io.Writer) (app, error) {
	cfg, err := config.Load(config.Requirements{DB: true, AdminToken: true})
	if err != nil {
		return app{}, err
	}
	logger := logging.New(logOut, cfg.Level(), cfg.LogFormat)

	// Fail fast: a broken config file must stop the process before it serves anything.
	if _, err := ratings.LoadWeights(cfg.RatingsConfigPath); err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	constants, err := simcfg.Load(cfg.SimConfigPath)
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	// Abilities: an invalid definition stops the server here, not mid-game.
	abilityCatalog, err := abilities.LoadDir(filepath.Join(cfg.ContentDir, "abilities"), abilities.Options{Params: abilities.ParamKeys(constants.Params)})
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	abilityRegistry, err := abilities.NewRegistry(abilityCatalog)
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	// Flavor events (E10.4): an invalid definition stops the server too.
	flavorCatalog, err := flavor.LoadDir(filepath.Join(cfg.ContentDir, "flavor"), flavor.Options{Params: abilities.ParamKeys(constants.Params)})
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	narrationDir := filepath.Join(cfg.ContentDir, "narration")
	lib, diags, err := narration.Load(os.DirFS(narrationDir))
	for _, d := range diags {
		logger.Warn("narration", "diagnostic", d.String())
	}
	if err != nil {
		return app{}, fmt.Errorf("startup: %w (see the narration diagnostics above)", err)
	}
	a := app{cfg: cfg, logger: logger, constants: constants, engineVersion: engine.Version(constants),
		narration: narration.NewReloader(narrationDir, lib), abilities: abilityRegistry, flavor: flavorCatalog}

	// Config implements slog.LogValuer, so the admin token is masked here.
	_, spaSource := spaFS(cfg.SPADir)
	logger.Info("server starting", "config", cfg, "version", version, "web_app", spaSource, "engine_version", a.engineVersion, "narration_version", lib.Version(),
		"abilities", len(abilityRegistry.IDs()), "flavor_events", flavorCatalog.Len())
	return a, nil
}

// openStore opens the database and applies any pending migrations. The
// server always migrates on start, so a new binary brings its schema with it
// (migrations are embedded) and deploys need no separate migrate step.
func openStore(ctx context.Context, path string) (*store.Store, error) {
	s, err := store.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := s.Migrate(ctx); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func main() {
	a, err := setup(os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cfg, logger := a.cfg, a.logger
	slog.SetDefault(logger)

	st, err := openStore(context.Background(), cfg.DatabasePath)
	if err != nil {
		logger.Error("database", "err", err)
		os.Exit(1)
	}

	if cfg.NarrationHotReload {
		go a.narration.Run(context.Background(), 2*time.Second, func(diags []narration.Diagnostic, err error) {
			for _, d := range diags {
				logger.Warn("narration reload", "diagnostic", d.String())
			}
			if err != nil {
				logger.Error("narration reload failed; keeping the previous templates", "err", err)
				return
			}
			logger.Info("narration reloaded", "version", a.narration.Library().Version())
		})
	}

	gs := newGameServices(a, st)

	// Games a crash or shutdown left in_progress carry on (E3.4). Season
	// games first, through the scheduler (E11.4): live within their slot,
	// fast after it. Then the rest (exhibitions): live, at the demo's pace
	// in demo mode, else 1.0.
	gs.scheduler.RecoverInProgress(context.Background())
	pace := 1.0
	if cfg.DemoGames > 0 {
		pace = cfg.DemoPace
	}
	reports := gs.recoverer.RecoverAll(context.Background(), runner.ModeLive, pace)
	if len(reports) > 0 {
		logger.Info("recovered games left in progress", "count", len(reports))
	}

	var demo *games.Demo
	if cfg.DemoGames > 0 {
		demo = &games.Demo{Service: gs.games, Games: cfg.DemoGames, Pace: cfg.DemoPace, Logger: logger}
		for _, rep := range reports {
			if rep.Outcome == games.OutcomeResumed || rep.Outcome == games.OutcomeRestarted {
				demo.Adopt = append(demo.Adopt, rep.GameID)
			}
		}
	}
	demoCtx, stopDemo := context.WithCancel(context.Background())
	defer stopDemo()
	if demo != nil {
		go demo.Run(demoCtx)
	}

	// The season scheduler (E11.4): starts season games as their slots
	// arrive. Stopped before the games, so it starts nothing while they
	// shut down.
	schedCtx, stopScheduler := context.WithCancel(context.Background())
	defer stopScheduler()
	schedDone := make(chan struct{})
	go func() {
		defer close(schedDone)
		_ = gs.scheduler.Run(schedCtx)
	}()

	// The API's timeouts (E5.5): stream routes lift the read and write
	// deadlines for their requests and set one per write instead.
	srv := api.NewHTTPServer(cfg.HTTPAddr, newHandler(a, st, gs))
	// Shutdown waits for every request to finish, and SSE streams never do
	// on their own: closing the hub ends them (clients reconnect after
	// their retry delay).
	srv.RegisterOnShutdown(gs.hub.Close)
	err = serve(srv, cfg.TLSCertFile, cfg.TLSKeyFile, logger)
	stopDemo()
	stopScheduler()
	<-schedDone
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	gs.shutdown(sctx, logger)
	cancel()
	st.Close()
	if err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
	logger.Info("server stopped")
}

// serve runs srv until SIGINT or SIGTERM, then shuts it down, giving
// in-flight requests up to shutdownTimeout. main then stops the games and
// the hub. E14.2 extends this (scheduler, streams).
func serve(srv *http.Server, certFile, keyFile string, logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() {
		if certFile != "" {
			// Go serves HTTP/2 over TLS by itself, so streams share one
			// connection per browser.
			logger.Info("listening", "addr", srv.Addr, "tls", true)
			errc <- srv.ListenAndServeTLS(certFile, keyFile)
			return
		}
		logger.Info("listening", "addr", srv.Addr)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc: // failed to start, e.g. the port is taken
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(sctx)
}

const shutdownTimeout = 10 * time.Second
