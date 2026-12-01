package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/config"
	"baseball-sim/internal/games"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
)

// fakeGames records calls and returns err (or a started game).
type fakeGames struct {
	err      error
	exReq    games.ExhibitionRequest
	runID    string
	runMode  runner.Mode
	runPace  *float64
	replayed bool
}

func (f *fakeGames) CreateExhibition(_ context.Context, req games.ExhibitionRequest) (games.Started, error) {
	f.exReq = req
	seed := uint64(7)
	if req.Seed != nil {
		seed = *req.Seed
	}
	mode := req.Mode
	if mode == "" {
		mode = runner.ModeLive
	}
	return games.Started{GameID: "EX-1", Status: "in_progress", Mode: mode, Seed: seed}, f.err
}

func (f *fakeGames) Run(_ context.Context, id string, mode runner.Mode, pace *float64) (games.Started, error) {
	f.runID, f.runMode, f.runPace = id, mode, pace
	return games.Started{GameID: id, Status: "in_progress", Mode: mode}, f.err
}

func (f *fakeGames) Replay(ctx context.Context, id string, mode runner.Mode, pace *float64) (games.Started, error) {
	f.replayed = true
	return f.Run(ctx, id, mode, pace)
}

func (f *fakeGames) Runners() []runner.Status {
	return []runner.Status{{GameID: "EX-1", Mode: runner.ModeLive, State: runner.StateRunning, LastSeq: 42, Pace: 1,
		StartedAt: time.Date(2026, 4, 1, 19, 0, 0, 0, time.UTC)}}
}

const token = "s3cret"

func gameServer(t *testing.T, f *fakeGames, adminToken string) testServer {
	t.Helper()
	return newTestServer(t, Deps{Config: config.Config{AdminToken: adminToken}, Games: f})
}

func post(ts testServer, path, body string, auth bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if auth {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	ts.h.ServeHTTP(rec, req)
	return rec
}

func TestGameRoutesNeedAdmin(t *testing.T) {
	ts := gameServer(t, &fakeGames{}, token)
	for _, path := range []string{"/api/v1/admin/exhibition", "/api/v1/admin/games/G/run", "/api/v1/admin/games/G/replay"} {
		wantError(t, post(ts, path, `{}`, false), 401, "unauthorized")
	}
	disabled := gameServer(t, &fakeGames{}, "")
	wantError(t, post(disabled, "/api/v1/admin/exhibition", `{}`, true), 503, "unavailable")
}

func TestCreateExhibition(t *testing.T) {
	f := &fakeGames{}
	ts := gameServer(t, f, token)
	rec := post(ts, "/api/v1/admin/exhibition",
		`{"awayTeamId":"t_1","homeTeamId":"t_2","seed":"18446744073709551615","mode":"fast","pace":0.5}`, true)
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"gameId": "EX-1", "status": "in_progress", "mode": "fast", "seed": "18446744073709551615",
		"streamUrl": "/api/v1/stream/games/EX-1", "gameUrl": "/api/v1/games/EX-1"}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("%s = %q, want %q", k, body[k], v)
		}
	}
	if *f.exReq.Seed != 1<<64-1 || f.exReq.Mode != "fast" || *f.exReq.Pace != 0.5 || f.exReq.AwayTeamID != "t_1" {
		t.Errorf("request %+v", f.exReq)
	}
	// The events override (E10.5) goes through as given: a block or "off".
	post(ts, "/api/v1/admin/exhibition", `{"awayTeamId":"a","homeTeamId":"b","events":{"wind":{"ft_per_mph":4}}}`, true)
	if string(f.exReq.Events) != `{"wind":{"ft_per_mph":4}}` {
		t.Errorf("events %s", f.exReq.Events)
	}
	post(ts, "/api/v1/admin/exhibition", `{"awayTeamId":"a","homeTeamId":"b","events":"off"}`, true)
	if string(f.exReq.Events) != `"off"` {
		t.Errorf("events %s", f.exReq.Events)
	}
	// A seed as a JSON number works too.
	if rec := post(ts, "/api/v1/admin/exhibition", `{"awayTeamId":"a","homeTeamId":"b","seed":9223372036854775808}`, true); rec.Code != 201 || *f.exReq.Seed != 1<<63 {
		t.Errorf("numeric seed: %d, %v", rec.Code, *f.exReq.Seed)
	}
	if rec := post(ts, "/api/v1/admin/exhibition", `{"awayTeamId":"a","homeTeamId":"b"}`, true); rec.Code != 201 || f.exReq.Seed != nil {
		t.Errorf("no seed: %d", rec.Code)
	}
}

func TestExhibitionValidation(t *testing.T) {
	ts := gameServer(t, &fakeGames{}, token)
	for name, body := range map[string]string{
		"not json":      `{`,
		"unknown field": `{"awayTeamId":"a","homeTeamId":"b","colour":"red"}`,
		"missing team":  `{"awayTeamId":"a"}`,
		"bad seed":      `{"awayTeamId":"a","homeTeamId":"b","seed":"-1"}`,
		"huge seed":     `{"awayTeamId":"a","homeTeamId":"b","seed":"18446744073709551616"}`,
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, post(ts, "/api/v1/admin/exhibition", body, true), 400, "bad_request")
		})
	}
}

func TestGameErrorMapping(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("x: %w", games.ErrTeamNotFound), 404, "not_found"},
		{store.ErrNotFound, 404, "not_found"},
		{games.ErrSameTeam, 400, "bad_request"},
		{games.ErrBadMode, 400, "bad_request"},
		{games.ErrBadPace, 400, "bad_request"},
		{fmt.Errorf("%w: events.wnid: unknown key", games.ErrBadEvents), 400, "bad_request"},
		{games.ErrInvalidRoster, 422, "invalid_roster"},
		{runner.ErrAtCapacity, 503, "at_capacity"},
		{runner.ErrShuttingDown, 503, "unavailable"},
		{runner.ErrAlreadyRunning, 409, "already_running"},
		{games.ErrGameFinal, 409, "game_final"},
		{games.ErrGameFailed, 409, "game_failed"},
		{games.ErrGameAborted, 409, "game_aborted"},
		{games.ErrNotRunning, 409, "not_running"},
		{store.ErrNotFailed, 409, "not_failed"},
		{fmt.Errorf("%w: S1 closed", games.ErrSeasonClosed), 409, "season_closed"},
		{fmt.Errorf("disk on fire"), 500, "internal"},
	} {
		ts := gameServer(t, &fakeGames{err: tc.err}, token)
		wantError(t, post(ts, "/api/v1/admin/games/G/run", "", true), tc.status, tc.code)
		wantError(t, post(ts, "/api/v1/admin/exhibition", `{"awayTeamId":"a","homeTeamId":"b"}`, true), tc.status, tc.code)
	}
}

func TestRunAndReplay(t *testing.T) {
	f := &fakeGames{}
	ts := gameServer(t, f, token)
	rec := post(ts, "/api/v1/admin/games/2026-S1-G0001/run?mode=fast&pace=0", "", true)
	if rec.Code != 202 || rec.Body.String() != `{"gameId":"2026-S1-G0001","status":"in_progress","mode":"fast"}`+"\n" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if f.runID != "2026-S1-G0001" || f.runMode != "fast" || f.runPace == nil || *f.runPace != 0 {
		t.Errorf("run call: %q %q %v", f.runID, f.runMode, f.runPace)
	}
	wantError(t, post(ts, "/api/v1/admin/games/G/run?pace=fast", "", true), 400, "bad_request")
	if rec := post(ts, "/api/v1/admin/games/G/replay", "", true); rec.Code != 202 || !f.replayed || f.runPace != nil {
		t.Errorf("replay: %d %v", rec.Code, f.replayed)
	}
	wantError(t, ts.do("GET", "/api/v1/admin/games/G/run", map[string]string{"Authorization": "Bearer " + token}), 405, "method_not_allowed")
}

func TestListRunners(t *testing.T) {
	ts := gameServer(t, &fakeGames{}, token)
	rec := ts.do("GET", "/api/v1/admin/runners", map[string]string{"Authorization": "Bearer " + token})
	want := `[{"gameId":"EX-1","mode":"live","state":"running","lastSeq":42,"pace":1,"startedAt":"2026-04-01T19:00:00Z"}]` + "\n"
	if rec.Code != 200 || rec.Body.String() != want {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
