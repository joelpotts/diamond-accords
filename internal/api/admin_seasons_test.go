package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"baseball-sim/internal/config"
	"baseball-sim/internal/games"
	"baseball-sim/internal/league"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
)

// fakeSeasons records calls; errs maps a method to the error it returns.
type fakeSeasons struct {
	errs     map[string]error
	override string
	pace     float64
	through  int
	forced   string
	mode     runner.Mode
	failedOf string
}

func (f *fakeSeasons) err(m string) error { return f.errs[m] }

func (f *fakeSeasons) CreateSeason(_ context.Context, override []byte) (league.SeasonCreated, error) {
	f.override = string(override)
	return league.SeasonCreated{ID: "2026-S1", Status: league.StatusScheduled, GameDays: 20, TotalGames: 60,
		StartsAt: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 1, 5, 0, 48, 0, 0, time.UTC), Report: "games 60"}, f.err("create")
}
func (f *fakeSeasons) Start(context.Context, string) (int, error) { return 3, f.err("start") }
func (f *fakeSeasons) Pause(context.Context, string) error        { return f.err("pause") }
func (f *fakeSeasons) Resume(context.Context, string) error       { return f.err("resume") }
func (f *fakeSeasons) SetPace(_ context.Context, _ string, p float64) error {
	f.pace = p
	return f.err("speed")
}
func (f *fakeSeasons) FastForward(_ context.Context, _ string, through int) (int, error) {
	f.through = through
	return 12, f.err("fast-forward")
}
func (f *fakeSeasons) ForceRun(_ context.Context, id string, mode runner.Mode) error {
	f.forced, f.mode = id, mode
	return f.err("run")
}
func (f *fakeSeasons) Status(context.Context, string) (league.SeasonStatus, error) {
	return league.SeasonStatus{ID: "2026-S1", Status: league.StatusRunning, GameDays: 20, CurrentGameDay: 4, NextSlotAt: "2026-01-05T00:08:00Z",
		Live: 3, Queued: 1, PaceMultiplier: 0.5}, f.err("status")
}
func (f *fakeSeasons) FailedGames(_ context.Context, season string) ([]league.FailedGame, error) {
	f.failedOf = season
	return []league.FailedGame{{ID: "2026-S1-G0007", SeasonID: "2026-S1", GameDay: 3, Away: "BCN", AwayID: "t_1", Home: "POR", HomeID: "t_2",
		Reason: "determinism_mismatch at seq 7", EndedAt: "2026-01-05T00:06:30Z"}}, f.err("failed")
}

func seasonServer(t *testing.T, f *fakeSeasons, g *fakeGames) testServer {
	t.Helper()
	return newTestServer(t, Deps{Config: config.Config{AdminToken: token}, Seasons: f, Games: g})
}

func get(ts testServer, path string, auth bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if auth {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	ts.h.ServeHTTP(rec, req)
	return rec
}

func decodeAs[T any](t *testing.T, rec *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSeasonRoutesNeedAdmin(t *testing.T) {
	ts := seasonServer(t, &fakeSeasons{}, &fakeGames{})
	for _, path := range []string{"/api/v1/admin/seasons", "/api/v1/admin/seasons/S/start", "/api/v1/admin/seasons/S/pause",
		"/api/v1/admin/seasons/S/resume", "/api/v1/admin/seasons/S/speed", "/api/v1/admin/seasons/S/fast-forward"} {
		wantError(t, post(ts, path, `{}`, false), 401, "unauthorized")
	}
	for _, path := range []string{"/api/v1/admin/seasons/S/status", "/api/v1/admin/games?status=failed"} {
		wantError(t, get(ts, path, false), 401, "unauthorized")
	}
}

func TestCreateSeasonRoute(t *testing.T) {
	f := &fakeSeasons{}
	ts := seasonServer(t, f, &fakeGames{})
	got := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons", `{"teams": 6, "gamesPerTeam": 20}`, true), 201)
	if got["id"] != "2026-S1" || got["status"] != "scheduled" || got["gameDays"] != 20.0 || got["totalGames"] != 60.0 ||
		got["startsAt"] != "2026-01-05T00:00:00Z" || got["scheduleReport"] != "games 60" {
		t.Errorf("response %v", got)
	}
	if f.override != `{"teams": 6, "gamesPerTeam": 20}` {
		t.Errorf("override %q", f.override)
	}
	f.errs = map[string]error{"create": fmt.Errorf("%w: teams (31) not divisible by leagues×divisions (4)", league.ErrInvalidConfig)}
	wantError(t, post(ts, "/api/v1/admin/seasons", `{"teams": 31}`, true), 422, "invalid_config")
}

func TestSeasonControlRoutes(t *testing.T) {
	f := &fakeSeasons{}
	ts := seasonServer(t, f, &fakeGames{})
	start := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/2026-S1/start", ``, true), 200)
	if start["status"] != "running" || start["gamesBehind"] != 3.0 {
		t.Errorf("start %v", start)
	}
	if got := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/2026-S1/pause", ``, true), 200); got["status"] != "paused" {
		t.Errorf("pause %v", got)
	}
	if got := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/2026-S1/resume", ``, true), 200); got["status"] != "running" {
		t.Errorf("resume %v", got)
	}
	if got := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/2026-S1/speed", `{"paceMultiplier":0.5}`, true), 200); got["paceMultiplier"] != 0.5 || f.pace != 0.5 {
		t.Errorf("speed %v (%v)", got, f.pace)
	}
	wantError(t, post(ts, "/api/v1/admin/seasons/2026-S1/speed", `{}`, true), 400, "bad_request")
	wantError(t, post(ts, "/api/v1/admin/seasons/2026-S1/speed", `{"pace":1}`, true), 400, "bad_request")
	if got := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/2026-S1/fast-forward", `{"throughGameDay":4}`, true), 202); got["games"] != 12.0 || f.through != 4 {
		t.Errorf("fast-forward %v (%d)", got, f.through)
	}
	if decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/2026-S1/fast-forward", ``, true), 202); f.through != 0 {
		t.Errorf("fast-forward without a body: through %d", f.through)
	}
	st := decodeAs[map[string]any](t, get(ts, "/api/v1/admin/seasons/2026-S1/status", true), 200)
	if st["status"] != "running" || st["currentGameDay"] != 4.0 || st["nextSlotAt"] != "2026-01-05T00:08:00Z" || st["live"] != 3.0 || st["paceMultiplier"] != 0.5 {
		t.Errorf("status %v", st)
	}
}

// Illegal transitions are 409 invalid_state, unknown seasons 404, bad
// values 422.
func TestSeasonRouteErrors(t *testing.T) {
	f := &fakeSeasons{errs: map[string]error{
		"resume":       fmt.Errorf("%w: 2026-S1 is scheduled, not paused", league.ErrBadTransition),
		"start":        fmt.Errorf("%w: season nope", store.ErrNotFound),
		"speed":        fmt.Errorf("%w (got -1)", league.ErrBadPace),
		"fast-forward": fmt.Errorf("%w: 2026-S1 is completed", league.ErrBadTransition),
		"status":       fmt.Errorf("%w: season nope", store.ErrNotFound),
		"create":       league.ErrCycleManaged,
	}}
	ts := seasonServer(t, f, &fakeGames{})
	wantError(t, post(ts, "/api/v1/admin/seasons/2026-S1/resume", ``, true), 409, CodeInvalidState)
	wantError(t, post(ts, "/api/v1/admin/seasons/nope/start", ``, true), 404, "not_found")
	wantError(t, post(ts, "/api/v1/admin/seasons/2026-S1/speed", `{"paceMultiplier":-1}`, true), 422, "invalid_value")
	wantError(t, post(ts, "/api/v1/admin/seasons/2026-S1/fast-forward", `{}`, true), 409, CodeInvalidState)
	wantError(t, get(ts, "/api/v1/admin/seasons/nope/status", true), 404, "not_found")
	// On the persistent league the weekly cycle creates seasons (E16.4).
	wantError(t, post(ts, "/api/v1/admin/seasons", `{}`, true), 409, "cycle_managed")
}

func TestFailedGamesRoute(t *testing.T) {
	f := &fakeSeasons{}
	ts := seasonServer(t, f, &fakeGames{})
	got := decodeAs[struct {
		Games []map[string]any `json:"games"`
	}](t, get(ts, "/api/v1/admin/games?status=failed&seasonId=2026-S1", true), 200)
	if len(got.Games) != 1 || got.Games[0]["failureReason"] != "determinism_mismatch at seq 7" || got.Games[0]["gameDay"] != 3.0 || f.failedOf != "2026-S1" {
		t.Errorf("failed games %v (season %q)", got, f.failedOf)
	}
	wantError(t, get(ts, "/api/v1/admin/games?status=final", true), 400, "bad_request")
}

// Season games force-run through the scheduler; exhibitions go to E3.5.
func TestRunRoutesSeasonGamesToTheScheduler(t *testing.T) {
	f, g := &fakeSeasons{}, &fakeGames{}
	ts := seasonServer(t, f, g)
	got := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/games/2026-S1-G0004/run?mode=fast", ``, true), 202)
	if got["mode"] != "fast" || got["status"] != "in_progress" || f.forced != "2026-S1-G0004" || f.mode != runner.ModeFast || g.runID != "" {
		t.Errorf("run %v, forced %q %s, games.Run %q", got, f.forced, f.mode, g.runID)
	}
	f.errs = map[string]error{"run": fmt.Errorf("%w: EX-1", league.ErrNotSeasonGame)}
	decodeAs[map[string]any](t, post(ts, "/api/v1/admin/games/EX-1/run", ``, true), 202)
	if g.runID != "EX-1" {
		t.Errorf("an exhibition wasn't passed to the game service: %q", g.runID)
	}
	for err, code := range map[error]string{
		fmt.Errorf("%w: a team has an earlier game", league.ErrTeamBusy): CodeInvalidState,
		fmt.Errorf("%w: it is in_progress", league.ErrGameNotScheduled):  CodeInvalidState,
		fmt.Errorf("%w: 2026-S1-G0004", games.ErrGameFailed):             "game_failed",
	} {
		f.errs = map[string]error{"run": err}
		wantError(t, post(ts, "/api/v1/admin/games/2026-S1-G0004/run", ``, true), 409, code)
	}
	f.errs = nil
	wantError(t, post(ts, "/api/v1/admin/games/2026-S1-G0004/run?mode=headless", ``, true), 400, "bad_request")
}
