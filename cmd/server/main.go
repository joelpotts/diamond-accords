// Command server runs the API, SSE streams, scheduler and game runners.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/games"
	"baseball-sim/internal/gear"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/logging"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/offseason/weekend"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"

	_ "baseball-sim/internal/abilities/code"  // registers the code abilities (E9.2)
	_ "baseball-sim/internal/offseason/items" // registers the code items (E19.1)
)

// app is what setup loads before the server starts serving.
type app struct {
	cfg           config.Config
	logger        *slog.Logger
	constants     engine.Constants
	engineVersion string // engine.Version(constants), recorded with every game
	narration     *narration.Reloader
	abilities     *abilities.Registry     // data (content/abilities) and code abilities, validated at start (E9.1, E9.2)
	flavor        *flavor.Catalog         // content/flavor, validated at start (E10.4)
	categories    *offseason.CategoryPool // content/categories, validated at start (E18.3); the Audit (E18.4) draws from it
	sky           []league.SkyColor       // content/sky/colors.yaml, validated at start (E18.2); the close picks next season's sky
	stakes        []string                // content/grievances/stakes.txt, validated at start (E21.1); each new season files its Grievances with them
	items         *offseason.Registry     // content/items and the code items, validated at start (E19.1); the Audit draws from them, the Reveal applies them
	gear          *gear.Catalog           // content/gear, validated at start (E20.1); its types are upserted at every boot
	gearConfig    gear.Config             // config/gear.yaml (embedded)

	// The persistent league (E16.2): the league file, validated at start,
	// its hash, and what seeding it needs.
	leagueFile  gen.LeagueFile
	leagueHash  string
	genCfg      gen.Config
	weights     ratings.Weights
	abilityRows []store.Ability
	league      league.BootResult  // set by bootLeague
	cycle       league.CycleConfig // the weekly cycle (E16.4), validated at start
}

// newHandler builds the HTTP API. st may be nil (tests), which leaves out
// the db readiness check; gs.games and gs.hub may be nil too, which leaves
// out the game routes and the streams.
func newHandler(a app, st *store.Store, gs gameServices) http.Handler {
	d := api.Deps{Logger: a.logger, Config: a.cfg, EngineVersion: a.engineVersion}
	if st != nil {
		d.Store, d.Events, d.GameReader, d.Teams, d.League, d.Seals, d.Offseason, d.Gear, d.Hopper = st, st, st, st, st, st, st, st, st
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
	if gs.cycle != nil {
		d.Cycle = gs.cycle
	}
	if gs.scheduler != nil {
		// Ready only while the season scheduler's loop keeps ticking (E11.4).
		d.Checks = append(d.Checks, api.Check("scheduler", gs.scheduler.Healthy))
	}
	if gs.cycle != nil {
		d.Checks = append(d.Checks, api.Check("cycle", gs.cycle.Healthy))
	}
	if gs.draining != nil {
		d.Checks = append(d.Checks, gs.draining.check())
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
	cycle     *league.Cycle           // the persistent league's week (E16.4); nil on a random league
	seasons   *league.Admin           // the admin season controls (E11.7)
	draining  *draining               // set when shutdown starts: /readyz answers 503 (E14.2)
}

// newBuilder makes each game's setup. Its hooks: the global ones (the
// weather, E10.1; flavor events, E10.4), then each roster's abilities (E9.2).
// Players carry their gear (E20.1).
func newBuilder(a app, st *store.Store) *games.Builder {
	b := &games.Builder{Store: st, Constants: a.constants, Abilities: a.abilities,
		Planner: games.Planners{games.GlobalEvents{Flavor: a.flavor}, games.RosterAbilities{Registry: a.abilities}, games.GearMoments{}, games.TeamAbilities{}}}
	if st != nil {
		b.Gear = st
	}
	return b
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
	builder := newBuilder(a, st)
	recoverer := &games.Recoverer{Store: st, Manager: manager, Builder: builder, Logger: a.logger}
	svc := &games.Service{Store: st, Manager: manager, Logger: a.logger, Builder: builder, Recoverer: recoverer}
	scheduler := league.NewSeasonScheduler(league.SchedulerDeps{
		Store: st, Games: manager, Setups: league.BuilderSetups{Builder: builder, Legacy: st}, Recovery: recoverer, Hub: hub,
		Poll: cfg.SchedulerPollInterval, CatchUp: cfg.SchedulerCatchUpThreshold, Logger: a.logger,
	})
	seasons := &league.Admin{Store: st, Scheduler: scheduler, Generate: schedule.Games, Stakes: a.stakes, Logger: a.logger}
	gs := gameServices{hub: hub, manager: manager, games: svc, recoverer: recoverer, scheduler: scheduler, seasons: seasons, draining: &draining{}}
	if a.league.Mode.Persistent() {
		// The weekly cycle (E16.4). Steps plug in here as their stories land:
		// Close (E18.2), Audit (E18.4), Reveal (E19.6); Grievances are filed
		// with each new season (E21.1, Stakes).
		gs.cycle = league.NewCycle(league.CycleDeps{
			Store: st, Scheduler: scheduler, Generate: schedule.Games, Config: a.cycle, Stakes: a.stakes,
			Steps: league.CycleSteps{
				Close: league.CloseDeps{Sky: a.sky, Log: a.logger}.Step(), // E18.2
				Audit: (&weekend.Auditor{ // E18.4
					Categories: a.categories, Items: a.items, Abilities: a.abilities, Weights: a.weights,
					Gear: a.gear, GearWeights: a.gearConfig.RarityWeights,
					HopperCalls:  weekend.ThirdCrown, // E22.1
					RosterSeason: league.CurrentRosterSeason, Log: a.logger,
				}).Step(),
				Reveal: (&weekend.Revealer{ // E19.6
					Items: a.items, Abilities: a.abilities, Weights: a.weights,
					Gear: a.gear, GearWeights: a.gearConfig.RarityWeights,
					Steps:        weekend.HopperSteps(a.genCfg), // E22.1
					RosterSeason: league.CurrentRosterSeason, Log: a.logger,
				}).Step(),
			},
			Poll: cfg.SchedulerPollInterval, Logger: a.logger,
			Dev: cfg.Env == config.EnvDev, // advance is dev only (E16.5)
		})
	}
	return gs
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
	weights, err := ratings.LoadWeights(cfg.RatingsConfigPath)
	if err != nil {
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
	// The Audit's categories (E18.3): a broken file stops the server too.
	categories, err := offseason.LoadCategories(os.DirFS(filepath.Join(cfg.ContentDir, "categories")))
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	// Offseason items (E19.1): a broken file stops the server too.
	itemCatalog, err := offseason.LoadItems(os.DirFS(filepath.Join(cfg.ContentDir, "items")))
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	items, err := offseason.NewRegistry(itemCatalog)
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	// Gear (E20.1): a broken catalog stops the server too.
	gearCatalog, err := gear.LoadDir(filepath.Join(cfg.ContentDir, "gear"), gear.Options{Abilities: abilityRegistry})
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	// Next season's sky colours (E18.2): a broken list stops the server too.
	sky, err := league.LoadSkyColors(os.DirFS(cfg.ContentDir))
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	// Grievance stakes (E21.1): a broken list stops the server too.
	stakes, err := league.LoadStakes(os.DirFS(cfg.ContentDir))
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	a := app{cfg: cfg, logger: logger, constants: constants, engineVersion: engine.Version(constants),
		narration: narration.NewReloader(narrationDir, lib), abilities: abilityRegistry, flavor: flavorCatalog, categories: categories, sky: sky, stakes: stakes, items: items, weights: weights,
		gear: gearCatalog, gearConfig: gear.DefaultConfig()}

	// The persistent league (E16.2): names and the league file, validated
	// here so a broken file stops the server before it touches the database.
	names, err := gen.LoadNames(filepath.Join(cfg.ContentDir, "names"))
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	a.genCfg = gen.DefaultConfig(names)
	a.genCfg.Abilities.Pool = gen.AbilityPool{
		Position: abilityRegistry.Drawable(abilities.DrawPosition), Pitcher: abilityRegistry.Drawable(abilities.DrawPitcher),
	}
	leagueData, err := os.ReadFile(cfg.LeagueConfigPath)
	if err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	if a.leagueFile, err = gen.ParseLeagueFile(filepath.Base(cfg.LeagueConfigPath), leagueData); err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	if err := a.leagueFile.Validate(names.Teams); err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	if a.cycle, err = league.LoadCycleConfig(cfg.CycleConfigPath); err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}
	if err := a.cycle.Validate(a.leagueFile.Shape()); err != nil {
		return app{}, fmt.Errorf("startup: %s: %w", cfg.CycleConfigPath, err)
	}
	sum := sha256.Sum256(leagueData)
	a.leagueHash = hex.EncodeToString(sum[:])
	if a.abilityRows, err = league.AbilityRows(abilityCatalog, abilityRegistry); err != nil {
		return app{}, fmt.Errorf("startup: %w", err)
	}

	// Config implements slog.LogValuer, so the admin token is masked here.
	_, spaSource := spaFS(cfg.SPADir)
	logger.Info("server starting", "config", cfg, "version", version, "web_app", spaSource, "engine_version", a.engineVersion, "narration_version", lib.Version(),
		"abilities", len(abilityRegistry.IDs()), "flavor_events", flavorCatalog.Len(), "gear_types", len(gearCatalog.IDs()))
	return a, nil
}

// bootLeague seeds an empty database from the league file, or checks the
// stored league against it (E16.2), and logs the outcome. A random league
// (cmd/seed --teams) is left alone: the persistent league is off.
func bootLeague(ctx context.Context, a app, st *store.Store) (league.BootResult, error) {
	// Gear types first (E20.1): starting gear and every later piece refer
	// to them.
	if a.gear != nil {
		if err := st.UpsertGearTypes(ctx, a.gear.Types()); err != nil {
			return league.BootResult{}, err
		}
	}
	d := league.BootDeps{
		Store: st, File: a.leagueFile, FileHash: a.leagueHash, Gen: a.genCfg, Weights: a.weights,
		Abilities: a.abilityRows, Logger: a.logger,
	}
	if a.gear != nil {
		d.StartingGear = league.StartingGear(a.gear, a.gearConfig, a.leagueFile.Seed)
	}
	res, err := league.Boot(ctx, d)
	if err != nil {
		return res, err
	}
	a.logger.Info("league ready", "mode", string(res.Mode), "teams", res.Teams, "seed", res.LeagueSeed,
		"changes", len(res.Changes), "persistent", res.Mode.Persistent())
	return res, nil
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
	if a.league, err = bootLeague(context.Background(), a, st); err != nil {
		fmt.Fprintf(os.Stderr, "server: %v\n", err)
		st.Close()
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
	// The weekly cycle (E16.4), on the persistent league only. It runs after
	// the scheduler's recovery and is stopped before the scheduler.
	cycleCtx, stopCycle := context.WithCancel(context.Background())
	defer stopCycle()
	cycleDone := make(chan struct{})
	if gs.cycle != nil {
		go func() {
			defer close(cycleDone)
			_ = gs.cycle.Run(cycleCtx)
		}()
	} else {
		close(cycleDone)
	}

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
	// on their own: the shutdown sequence closes the hub first (clients
	// reconnect after their retry delay).
	srv.RegisterOnShutdown(gs.hub.Close)

	// SIGINT or SIGTERM starts the shutdown sequence (E14.2); a second one
	// while it runs exits at once.
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	errc := listen(srv, cfg.TLSCertFile, cfg.TLSKeyFile, logger)
	var serveErr error
	select {
	case serveErr = <-errc: // failed to start, e.g. the port is taken
	case sig := <-sigs:
		logger.Info("shutting down", "signal", sig.String(), "timeout", cfg.ShutdownTimeout)
	}
	go forceExitOnSignal(sigs, os.Exit, logger)
	err = shutdownPlan{
		logger: logger, timeout: cfg.ShutdownTimeout, draining: gs.draining,
		stopDemo: stopDemo, stopCycle: stopCycle, cycleDone: cycleDone, stopScheduler: stopScheduler, schedDone: schedDone, gs: gs, srv: srv, st: st,
	}.run()
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		logger.Error("server stopped", "err", serveErr)
		os.Exit(1)
	}
	if err != nil {
		logger.Error("server stopped uncleanly", "err", err)
		os.Exit(1)
	}
	logger.Info("server stopped")
}

// listen starts srv in the background and returns what ends it.
func listen(srv *http.Server, certFile, keyFile string, logger *slog.Logger) <-chan error {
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
	return errc
}
