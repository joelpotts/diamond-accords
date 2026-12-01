package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"baseball-sim/internal/config"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/runner/runnertest"
	"baseball-sim/internal/store/storetest"
)

// E16.5: the admin cycle controls.

type fakeCycle struct {
	status  league.CycleStatus
	advance league.AdvanceResult
	err     error
}

func (f *fakeCycle) Status(context.Context) (league.CycleStatus, error) { return f.status, nil }
func (f *fakeCycle) Advance(context.Context) (league.AdvanceResult, error) {
	return f.advance, f.err
}
func (f *fakeCycle) Retry(context.Context) (league.StepName, league.CycleState, error) {
	return league.StepAudit, league.CycleAudited, f.err
}

func cycleServer(t *testing.T, c CycleAdmin) testServer {
	t.Helper()
	d := Deps{Config: config.Config{AdminToken: token}}
	if c != nil {
		d.Cycle = c
	}
	return newTestServer(t, d)
}

func at(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }

func TestCycleStatusBody(t *testing.T) {
	f := &fakeCycle{status: league.CycleStatus{
		Persistent: true, SeasonID: "S3", Number: 3, SeasonStatus: "running", State: league.CycleRunning,
		Times: league.CycleTimes{StartsAt: at("2026-12-14T00:00:00Z"), CloseAt: at("2026-12-18T18:00:00Z"), AuditAt: at("2026-12-19T00:00:00Z"),
			RevealAt: at("2026-12-20T12:00:00Z"), NextSeasonAt: at("2026-12-21T00:00:00Z")},
		Next: league.StepClose, NextDueAt: at("2026-12-18T18:00:00Z"), WaitingFor: "games", CanAdvance: true,
		Recent: []league.StepRecord{{SeasonID: "S2", Step: league.StepNextSeason, Status: "done", Attempts: 1, DueAt: "2026-12-14T00:00:00Z", DoneAt: "2026-12-14T00:00:00Z"}},
	}}
	ts := cycleServer(t, f)
	rec := get(ts, "/api/v1/admin/cycle", true)
	want := `{"enabled":true,"season":{"id":"S3","number":3,"status":"running"},"state":"running",` +
		`"times":{"startsAt":"2026-12-14T00:00:00Z","closeAt":"2026-12-18T18:00:00Z","auditAt":"2026-12-19T00:00:00Z","revealAt":"2026-12-20T12:00:00Z","nextSeasonAt":"2026-12-21T00:00:00Z"},` +
		`"next":{"step":"close","dueAt":null,"waitingFor":"games"},"failed":null,` +
		`"history":[{"seasonId":"S2","step":"next_season","status":"done","attempts":1,"dueAt":"2026-12-14T00:00:00Z","doneAt":"2026-12-14T00:00:00Z","error":null}],"canAdvance":true}` + "\n"
	if rec.Code != 200 || rec.Body.String() != want {
		t.Errorf("%d\n%s\nwant\n%s", rec.Code, rec.Body, want)
	}
	// A failing step.
	f.status.Next, f.status.NextDueAt, f.status.State, f.status.WaitingFor = league.StepAudit, at("2026-12-19T00:00:00Z"), league.CycleClosed, "nothing"
	f.status.Failing = &league.StepRecord{Step: league.StepAudit, Attempts: 2, LastError: "bad category", LastAttemptAt: "2026-12-19T00:01:00Z"}
	f.status.RetryAt = at("2026-12-19T00:03:00Z")
	got := decodeAs[map[string]any](t, get(ts, "/api/v1/admin/cycle", true), 200)
	failed := got["failed"].(map[string]any)
	if failed["step"] != "audit" || failed["attempts"] != 2.0 || failed["error"] != "bad category" || failed["retryAt"] != "2026-12-19T00:03:00Z" ||
		got["next"].(map[string]any)["dueAt"] != "2026-12-19T00:00:00Z" {
		t.Errorf("failing %v", got)
	}
	wantError(t, get(ts, "/api/v1/admin/cycle", false), 401, "unauthorized")
}

func TestCycleRoutesWithoutACycle(t *testing.T) {
	ts := cycleServer(t, nil)
	if rec := get(ts, "/api/v1/admin/cycle", true); rec.Code != 200 || rec.Body.String() != `{"enabled":false}`+"\n" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	wantError(t, post(ts, "/api/v1/admin/cycle/advance", "", true), 404, "not_found")
	wantError(t, post(ts, "/api/v1/admin/cycle/retry", "", true), 404, "not_found")
}

func TestCycleActionCodes(t *testing.T) {
	f := &fakeCycle{advance: league.AdvanceResult{Action: "fast_forward", Games: 24}}
	ts := cycleServer(t, f)
	if rec := post(ts, "/api/v1/admin/cycle/advance", "", true); rec.Code != 202 || rec.Body.String() != `{"action":"fast_forward","games":24}`+"\n" {
		t.Errorf("fast-forward %d %s", rec.Code, rec.Body)
	}
	f.advance = league.AdvanceResult{Action: "step", Step: league.StepAudit, State: league.CycleAudited}
	if rec := post(ts, "/api/v1/admin/cycle/advance", "", true); rec.Code != 200 || rec.Body.String() != `{"action":"step","step":"audit","state":"audited"}`+"\n" {
		t.Errorf("step %d %s", rec.Code, rec.Body)
	}
	if rec := post(ts, "/api/v1/admin/cycle/retry", "", true); rec.Code != 200 || rec.Body.String() != `{"step":"audit","state":"audited"}`+"\n" {
		t.Errorf("retry %d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{league.ErrDevOnly, 403, "dev_only"},
		{fmt.Errorf("%w: S1 is paused; resume it first", league.ErrNothingToDo), 409, CodeInvalidState},
		{fmt.Errorf("%w: audit: bad category", league.ErrStepFailed), 500, "step_failed"},
		{errors.New("disk on fire"), 500, "internal"},
	} {
		f.err = c.err
		wantError(t, post(ts, "/api/v1/admin/cycle/advance", "", true), c.status, c.code)
		wantError(t, post(ts, "/api/v1/admin/cycle/retry", "", true), c.status, c.code)
	}
	wantError(t, post(ts, "/api/v1/admin/cycle/advance", "", false), 401, "unauthorized")
}

// The real cycle behind the routes, on a seeded dev league.
func TestCycleRoutesIntegration(t *testing.T) {
	root := storetest.Root(t)
	names, err := gen.LoadNames(filepath.Join(root, "content", "names"))
	if err != nil {
		t.Fatal(err)
	}
	w, _ := ratings.LoadWeights(filepath.Join(root, "config", "ratings.yaml"))
	f, _ := gen.LoadLeagueFile(filepath.Join(root, "config", "league.dev.yaml"))
	st := storetest.New(t)
	if _, err := league.Boot(context.Background(), league.BootDeps{Store: st, File: f, FileHash: "h", Gen: gen.DefaultConfig(names), Weights: w}); err != nil {
		t.Fatal(err)
	}
	cfg, err := league.LoadCycleConfig(filepath.Join(root, "config", "cycle.dev.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c := league.NewCycle(league.CycleDeps{Store: st, Generate: schedule.Games, Config: cfg, Clock: runnertest.NewFakeClock(false), Dev: true})
	ts := cycleServer(t, c)

	before := decodeAs[map[string]any](t, get(ts, "/api/v1/admin/cycle", true), 200)
	if before["enabled"] != true || before["season"] != nil || before["next"].(map[string]any)["step"] != "first_season" {
		t.Fatalf("before S1 %v", before)
	}
	if rec := post(ts, "/api/v1/admin/cycle/advance", "", true); rec.Code != 200 {
		t.Fatalf("advance %d %s", rec.Code, rec.Body)
	}
	after := decodeAs[map[string]any](t, get(ts, "/api/v1/admin/cycle", true), 200)
	b, _ := json.Marshal(after["next"])
	if after["state"] != "running" || after["season"].(map[string]any)["id"] != "S1" || string(b) != `{"dueAt":null,"step":"close","waitingFor":"games"}` ||
		len(after["history"].([]any)) != 1 || after["canAdvance"] != true {
		t.Errorf("after advance %v", after)
	}
	rec := post(ts, "/api/v1/admin/cycle/retry", "", true)
	wantError(t, rec, 409, CodeInvalidState)
	var body struct{ Error struct{ Message string } }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Error.Message != "no step is failing" {
		t.Errorf("message %q", body.Error.Message)
	}
}
