package api

import (
	"testing"

	"baseball-sim/internal/league"
)

// E23.1: GET /cycle, the public cycle read.
func TestPublicCycle(t *testing.T) {
	f := &fakeCycle{status: league.CycleStatus{
		Persistent: true, SeasonID: "S3", Number: 3, SeasonStatus: "completed", State: league.CycleAudited,
		Times: league.CycleTimes{StartsAt: at("2026-12-14T00:00:00Z"), CloseAt: at("2026-12-18T18:00:00Z"), AuditAt: at("2026-12-19T00:00:00Z"),
			RevealAt: at("2026-12-20T12:00:00Z"), NextSeasonAt: at("2026-12-21T00:00:00Z")},
		Next: league.StepReveal, NextDueAt: at("2026-12-20T12:00:00Z"), WaitingFor: "time", CanAdvance: true,
		Failing: &league.StepRecord{Step: league.StepReveal, Attempts: 1, LastError: "internal detail"},
		Recent:  []league.StepRecord{{SeasonID: "S3", Step: league.StepAudit, Status: "done"}},
	}}
	ts := cycleServer(t, f)
	rec := get(ts, "/api/v1/cycle", false)
	want := `{"enabled":true,"state":"audited","seasonId":"S3","seasonNumber":3,` +
		`"auditAt":"2026-12-19T00:00:00Z","revealAt":"2026-12-20T12:00:00Z","nextSeasonAt":"2026-12-21T00:00:00Z"}` + "\n"
	if rec.Code != 200 || rec.Body.String() != want {
		t.Errorf("%d\n%s\nwant\n%s", rec.Code, rec.Body, want)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=15" {
		t.Errorf("Cache-Control %q", got)
	}

	// Exact keys: no failure, history, next step or advance flag.
	got := decodeAs[map[string]any](t, get(ts, "/api/v1/cycle", false), 200)
	if k := keys(got); k != "auditAt,enabled,nextSeasonAt,revealAt,seasonId,seasonNumber,state" {
		t.Errorf("keys %s", k)
	}

	// Before season 1, and without a cycle (a random league).
	f.status = league.CycleStatus{Persistent: true, Next: league.StepFirstSeason}
	if rec := get(ts, "/api/v1/cycle", false); rec.Body.String() != `{"enabled":true}`+"\n" {
		t.Errorf("before season 1: %s", rec.Body)
	}
	for name, c := range map[string]CycleAdmin{"no cycle": nil, "a random league": &fakeCycle{}} {
		if rec := get(cycleServer(t, c), "/api/v1/cycle", false); rec.Code != 200 || rec.Body.String() != `{"enabled":false}`+"\n" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}
