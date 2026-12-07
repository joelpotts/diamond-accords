package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"baseball-sim/internal/api/httpx"
	"baseball-sim/internal/api/middleware"
	"baseball-sim/internal/config"
	"baseball-sim/internal/store"
)

// Timeouts.
const (
	// RequestTimeout bounds a normal (non-stream) request: its context is
	// cancelled and its write deadline passes after this long.
	RequestTimeout = 30 * time.Second
	// ReadyTimeout bounds all readiness checks together.
	ReadyTimeout = 2 * time.Second
)

// ReadinessCheck is one thing /readyz needs to be healthy.
type ReadinessCheck interface {
	Name() string
	Check(ctx context.Context) error
}

type checkFunc struct {
	name string
	fn   func(context.Context) error
}

func (c checkFunc) Name() string                    { return c.name }
func (c checkFunc) Check(ctx context.Context) error { return c.fn(ctx) }

// Check makes a ReadinessCheck from a function.
func Check(name string, fn func(context.Context) error) ReadinessCheck { return checkFunc{name, fn} }

// Deps is what the API needs. Later stories add the hub, the runner
// manager and the league service.
type Deps struct {
	Logger        *slog.Logger // nil: slog.Default()
	Config        config.Config
	Store         *store.Store // optional; when set, "db" is the first readiness check
	Checks        []ReadinessCheck
	EngineVersion string
	Games         GameService // optional: the admin game routes (E3.5)
	// Hub, when set, serves the SSE streams (E5.3, E5.4); Events must be
	// set with it (the game stream reads the stored log).
	Hub    StreamHub
	Events EventReader
	// StreamPoll is how often a game stream waiting for its game to go
	// live checks the hub. Default 1s.
	StreamPoll time.Duration
	// GameReader, when set, serves the game pages' REST reads (E6.7);
	// LiveState (optional) overlays the hub's latest state on /games/live.
	GameReader GameReader
	LiveState  LiveStateProvider
	// Teams, when set, serves GET /teams (pulled forward from E12.6).
	Teams TeamLister
	// League, when set, serves the league pages' reads (E12.6): team
	// detail, players, seasons, schedule, standings and leaders, and the
	// admin attribute view. It also adds records to GET /teams.
	League LeagueReader
	// Seasons, when set, serves the admin season controls (E11.7) and
	// force-runs season games through the scheduler.
	Seasons SeasonAdmin
	// Cycle, when set, is the persistent league's weekly cycle (E16.5's
	// admin controls); nil on a random league.
	Cycle CycleAdmin
	// Offseason, when set with League, serves GET /seasons/{id}/offseason
	// (E18.4's Audit; E19.6's Reveal).
	Offseason OffseasonReader
	// Gear, when set, serves GET /gear/{serial} and /gear/lost-and-found
	// and adds each player's gear to GET /players/{id} (E20.3).
	Gear GearReader
	// Hopper, when set, serves GET /hopper and adds a player's Hopper
	// history to GET /players/{id} (E22.1).
	Hopper HopperReader
	// Seals, when set with League, serves the admin's dev-only toggle of
	// a season's sealed stats (GET/PUT /admin/seasons/{id}/seal).
	Seals SealAdmin
	// SPA, when set, is the built Vue app (the contents of web/dist): it is
	// served at / after every other route, with the history-mode fallback
	// (E14.3). Without it / says where to get one.
	SPA fs.FS
}

type server struct {
	deps    Deps
	boxes   boxCache // in-progress box scores (E6.7)
	log     *slog.Logger
	mux     *http.ServeMux
	checks  []ReadinessCheck
	version versionDTO
}

// New builds the API handler: every route behind the standard middleware.
//
// Route conventions (later stories copy these):
//   - Public routes: s.handle("GET /api/v1/...", h). Handlers get a
//     context and write deadline of RequestTimeout.
//   - Admin routes: s.admin("GET /api/v1/admin/...", h). Each admin route is
//     registered on the one mux and wrapped in RequireAdmin individually,
//     rather than mounting a sub-mux with http.StripPrefix, so patterns stay
//     whole in logs and 404/405 work the same everywhere.
//   - Stream (SSE) routes: s.stream(...): no request timeout and no write
//     deadline; the handler manages its own (E5.3, E5.4).
//   - Handlers return DTO structs, never domain types (§5.2).
func New(d Deps) http.Handler {
	s := &server{deps: d, log: d.Logger, mux: http.NewServeMux()}
	if s.log == nil {
		s.log = slog.Default()
	}
	if d.Store != nil {
		s.checks = append(s.checks, Check("db", d.Store.Ping))
	}
	s.checks = append(s.checks, d.Checks...)
	s.version = buildVersion(d.EngineVersion)

	s.mux.HandleFunc("GET /healthz", s.healthz)
	s.mux.HandleFunc("GET /readyz", s.readyz)
	s.handle("GET /api/v1/version", s.getVersion)
	s.admin("GET /api/v1/admin/ping", s.adminPing)
	s.gameRoutes()
	s.seasonRoutes()
	s.cycleRoutes()
	s.sealRoutes()
	s.streamRoutes()
	s.gameReadRoutes()
	s.teamRoutes()
	s.leagueRoutes()
	s.historyRoutes()
	s.gearRoutes()
	s.hopperRoutes()
	s.statsRoutes()
	if d.SPA != nil {
		s.mux.Handle("GET /", spaHandler(d.SPA))
	} else {
		s.mux.HandleFunc("GET /{$}", noSPA)
	}

	return chain(s, s.log)
}

// chain wraps routes in the standard middleware, in the fixed order
// Recover → RequestID → Logger → routes.
func chain(routes http.Handler, log *slog.Logger) http.Handler {
	return middleware.Recover(log)(middleware.RequestID(middleware.Logger(log)(routes)))
}

// handle registers a normal route.
func (s *server) handle(pattern string, h http.HandlerFunc) {
	s.mux.Handle(pattern, withTimeout(h))
}

// admin registers an admin route.
func (s *server) admin(pattern string, h http.HandlerFunc) {
	s.mux.Handle(pattern, middleware.RequireAdmin(s.deps.Config.AdminToken)(withTimeout(h)))
}

// stream registers a long-lived streaming route (E5.3, E5.4, E5.5). It
// lifts the server's write deadline (WriteTimeout) for the request, which
// would cut the stream off; each write sets its own instead. ReadTimeout
// needs nothing: net/http clears the read deadline itself before the
// background read that watches for the client going away.
func (s *server) stream(pattern string, h http.HandlerFunc) {
	s.mux.Handle(pattern, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Errors only mean the writer has no deadlines (httptest).
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		h(w, r)
	}))
}

// withTimeout bounds a handler's context. The write deadline is already set
// for every request by ServeHTTP.
func withTimeout(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), RequestTimeout)
		defer cancel()
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ServeHTTP routes a request. The write deadline comes from the
// http.Server's WriteTimeout (NewHTTPServer), which net/http sets afresh
// for every request, so stream routes can lift it for theirs.
//
// The mux's own 404 and 405 responses are plain text; they are rewritten
// into the JSON error format.
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if _, pattern := s.mux.Handler(r); pattern == "" {
		w = &muxErrorWriter{ResponseWriter: w, r: r}
	}
	s.mux.ServeHTTP(w, r)
}

// muxErrorWriter replaces the mux's plain-text 404 and 405 bodies with JSON.
// It only wraps requests no route matched, never a real handler.
type muxErrorWriter struct {
	http.ResponseWriter
	r        *http.Request
	replaced bool
}

func (w *muxErrorWriter) WriteHeader(code int) {
	var err *httpx.APIError
	switch code {
	case http.StatusNotFound:
		err = httpx.NotFound("no route for %s %s", w.r.Method, w.r.URL.Path)
	case http.StatusMethodNotAllowed: // the mux has set Allow
		err = httpx.Errorf(code, httpx.CodeMethodNotAllowed, "method %s not allowed for %s", w.r.Method, w.r.URL.Path)
	default: // e.g. a redirect to the cleaned path
		w.ResponseWriter.WriteHeader(code)
		return
	}
	w.replaced = true
	w.Header().Del("X-Content-Type-Options")
	httpx.WriteError(w.ResponseWriter, w.r, err)
}

func (w *muxErrorWriter) Write(b []byte) (int, error) {
	if w.replaced {
		return len(b), nil // drop the mux's text body
	}
	return w.ResponseWriter.Write(b)
}

func (w *muxErrorWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// ---------------------------------------------------------------- handlers

type statusDTO struct {
	Status string `json:"status"`
}

func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, statusDTO{"ok"})
}

type readyDTO struct {
	Status string            `json:"status"` // "ready" or "unavailable"
	Checks map[string]string `json:"checks"` // name -> "ok" or "fail"
}

// readyz runs every check in order. Failures are logged with their error;
// the body only names them.
func (s *server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), ReadyTimeout)
	defer cancel()
	body := readyDTO{Status: "ready", Checks: map[string]string{}}
	for _, c := range s.checks {
		if err := c.Check(ctx); err != nil {
			httpx.Logger(r.Context()).Warn("readiness check failed", "check", c.Name(), "err", err)
			body.Checks[c.Name()] = "fail"
			body.Status = "unavailable"
			continue
		}
		body.Checks[c.Name()] = "ok"
	}
	status := http.StatusOK
	if body.Status != "ready" {
		status = http.StatusServiceUnavailable
	}
	httpx.WriteJSON(w, status, body)
}

type versionDTO struct {
	EngineVersion string `json:"engineVersion"`
	GoVersion     string `json:"goVersion"`
	Revision      string `json:"revision,omitempty"` // VCS revision, when built from a checkout
}

func buildVersion(engine string) versionDTO {
	v := versionDTO{EngineVersion: engine}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return v
	}
	v.GoVersion = info.GoVersion
	for _, kv := range info.Settings {
		if kv.Key == "vcs.revision" {
			v.Revision = kv.Value
		}
	}
	return v
}

func (s *server) getVersion(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, s.version)
}

func (s *server) adminPing(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, struct {
		OK bool `json:"ok"`
	}{true})
}
