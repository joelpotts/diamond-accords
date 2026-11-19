package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/config"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/games"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/storetest"
)

// devSeason is the dev season, starting on a Monday in 2027 so its slots are
// in the future: only what the admin forces or fast-forwards runs. Pace 0:
// any game that does run is fast.
const devSeason = `{"name": "Dev", "teams": 6, "leagues": 2, "divisionsPerLeague": 1, "gamesPerTeam": 20,
 "seasonDuration": "48m", "slotLength": "2m", "restDays": [], "paceMultiplier": 0, "startsAt": "2027-01-04T00:00:00Z"}`

// A dev season operated end to end through the HTTP API with the real
// scheduler, runner and database.
func TestAdminSeasonOverHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("plays a 60-game season")
	}
	root := storetest.Root(t)
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 6, 2, 1)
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
	manager := runner.NewManager(4, games.NewFactory(games.FactoryDeps{Store: st, Hub: hub, Narration: lib, Logger: log, Pacing: runner.DefaultPacing()}),
		&games.Lifecycle{Store: st, Logger: log}, log)
	b := &games.Builder{Store: st, Constants: c}
	sched := league.NewSeasonScheduler(league.SchedulerDeps{Store: st, Games: manager, Setups: league.BuilderSetups{Builder: b}, Hub: hub,
		Poll: 20 * time.Millisecond, Logger: log})
	admin := &league.Admin{Store: st, Scheduler: sched, Generate: schedule.Games, RosterFrom: storetest.Season, Logger: log}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = sched.Run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		<-done
		sctx, scancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer scancel()
		_ = manager.Shutdown(sctx)
		hub.Close()
	})
	ts := newTestServer(t, Deps{Config: config.Config{AdminToken: token}, Store: st, Seasons: admin,
		Games: &games.Service{Store: st, Manager: manager, Builder: b, Logger: log}})

	// Create: 201, scheduled, 60 games; the same request again makes a second season.
	created := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons", devSeason, true), 201)
	if created["id"] != "2027-S1" || created["status"] != "scheduled" || created["totalGames"] != 60.0 || !strings.Contains(created["scheduleReport"].(string), "games 60") {
		t.Fatalf("created %v", created)
	}
	if again := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons", devSeason, true), 201); again["id"] != "2027-S2" {
		t.Fatalf("second season %v", again)
	}
	season := "2027-S1"
	rows := func() map[string]string {
		games, err := st.R.ListSeasonGames(context.Background(), &season)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, g := range games {
			out[g.ID] = g.Status
		}
		return out
	}
	if n := len(rows()); n != 60 {
		t.Fatalf("%d games stored", n)
	}
	wantError(t, post(ts, "/api/v1/admin/seasons", `{"teams": 31, "leagues": 2, "divisionsPerLeague": 3}`, true), 422, "invalid_config")
	// The stored league has 6 teams: a 20-team season doesn't fit it.
	wantError(t, post(ts, "/api/v1/admin/seasons", `{}`, true), 422, "invalid_config")

	// Force-run: a day-2 game's teams have day-1 games left (409); a day-1
	// game runs, with its setup stored.
	wantError(t, post(ts, "/api/v1/admin/games/2027-S1-G0004/run", ``, true), 409, CodeInvalidState)
	decodeAs[map[string]any](t, post(ts, "/api/v1/admin/games/2027-S1-G0001/run?mode=fast", ``, true), 202)
	waitUntil(t, "the forced game", func() bool { return rows()["2027-S1-G0001"] == store.StatusFinal })
	g, err := st.R.GetGame(context.Background(), "2027-S1-G0001")
	if err != nil || len(g.SetupSnapshot) < 1000 || g.EngineVersion == "" {
		t.Fatalf("forced game setup %d bytes, version %q (%v)", len(g.SetupSnapshot), g.EngineVersion, err)
	}

	// Transitions.
	start := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/"+season+"/start", ``, true), 200)
	if start["status"] != "running" || start["gamesBehind"] != 0.0 {
		t.Fatalf("start %v", start)
	}
	decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/"+season+"/start", ``, true), 200) // no-op
	wantError(t, post(ts, "/api/v1/admin/seasons/2027-S2/resume", ``, true), 409, CodeInvalidState)
	wantError(t, post(ts, "/api/v1/admin/seasons/nope/start", ``, true), 404, "not_found")

	// Fast-forward through day 5: those 15 games final, the rest untouched.
	ff := decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/"+season+"/fast-forward", `{"throughGameDay": 5}`, true), 202)
	if ff["games"] != 14.0 {
		t.Errorf("fast-forward %v, want 14 games (one already forced)", ff)
	}
	day := map[string]int{}
	all, _ := st.R.ListSeasonGames(context.Background(), &season)
	for _, r := range all {
		day[r.ID] = int(*r.GameDay)
	}
	waitUntil(t, "days 1 to 5", func() bool {
		for id, status := range rows() {
			if day[id] <= 5 && status != store.StatusFinal {
				return false
			}
		}
		return true
	})
	for id, status := range rows() {
		if day[id] > 5 && status != store.StatusScheduled {
			t.Errorf("%s (day %d) is %s after fast-forwarding through day 5", id, day[id], status)
		}
	}
	checkStandings(t, st, season, 15)

	// The rest, to completion; the status shows it.
	decodeAs[map[string]any](t, post(ts, "/api/v1/admin/seasons/"+season+"/fast-forward", `{}`, true), 202)
	waitUntil(t, "the season to complete", func() bool {
		s, err := st.R.GetSeason(context.Background(), season)
		return err == nil && s.Status == league.StatusCompleted
	})
	checkStandings(t, st, season, 60)
	status := decodeAs[map[string]any](t, get(ts, "/api/v1/admin/seasons/"+season+"/status", true), 200)
	if status["status"] != "completed" || status["final"] != 60.0 || status["currentGameDay"] != 20.0 || status["nextSlotAt"] != nil {
		t.Errorf("status %v", status)
	}
	failed := decodeAs[struct {
		Games []json.RawMessage `json:"games"`
	}](t, get(ts, "/api/v1/admin/games?status=failed", true), 200)
	if len(failed.Games) != 0 {
		t.Errorf("%d failed games", len(failed.Games))
	}
	// A completed season can't be started or fast-forwarded.
	wantError(t, post(ts, "/api/v1/admin/seasons/"+season+"/start", ``, true), 409, CodeInvalidState)
	wantError(t, post(ts, "/api/v1/admin/seasons/"+season+"/fast-forward", `{}`, true), 409, CodeInvalidState)
}

// checkStandings: total wins equal total losses equal the final games.
func checkStandings(t *testing.T, st *store.Store, season string, finals int64) {
	t.Helper()
	rows, err := st.R.ListSeasonStandings(context.Background(), season)
	if err != nil {
		t.Fatal(err)
	}
	var w, l int64
	for _, r := range rows {
		w, l = w+r.W, l+r.L
	}
	if w != finals || l != finals {
		t.Errorf("standings %d wins, %d losses; want %d each", w, l, finals)
	}
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
