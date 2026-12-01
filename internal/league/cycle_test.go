package league_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/runner/runnertest"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// E16.4: the weekly cycle.

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func defaultCycle(t *testing.T) league.CycleConfig {
	t.Helper()
	c, err := league.LoadCycleConfig(filepath.Join(storetest.Root(t), "config", "cycle.default.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(20, 2, 2); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCycleTimesWorkedExample(t *testing.T) {
	c := defaultCycle(t)
	base, err := c.SeasonBase()
	if err != nil {
		t.Fatal(err)
	}
	got := c.Times(base, mustTime(t, "2026-12-14T00:00:00Z"))
	want := league.CycleTimes{
		StartsAt: mustTime(t, "2026-12-14T00:00:00Z"), CloseAt: mustTime(t, "2026-12-18T18:00:00Z"),
		AuditAt: mustTime(t, "2026-12-19T00:00:00Z"), RevealAt: mustTime(t, "2026-12-20T12:00:00Z"),
		NextSeasonAt: mustTime(t, "2026-12-21T00:00:00Z"),
	}
	if got != want {
		t.Errorf("times %+v, want %+v", got, want)
	}
	for now, want := range map[string]string{
		"2026-12-16T09:30:00Z": "2026-12-14T00:00:00Z", // Wednesday: this week's, under way
		"2026-12-14T00:00:00Z": "2026-12-14T00:00:00Z", // Monday 00:00 exactly
		"2026-12-18T23:59:00Z": "2026-12-14T00:00:00Z", // Friday night: still before the Audit
		"2026-12-19T00:00:00Z": "2026-12-21T00:00:00Z", // the Audit: next week's
		"2026-12-19T08:00:00Z": "2026-12-21T00:00:00Z", // Saturday
		"2025-12-31T12:00:00Z": "2025-12-29T00:00:00Z", // before the anchor
	} {
		if got := c.FirstSeasonStart(base, mustTime(t, now)); !got.Equal(mustTime(t, want)) {
			t.Errorf("first season at %s: %s, want %s", now, got.Format(time.RFC3339), want)
		}
	}
	now := league.CycleConfig{Anchor: league.Anchor{Now: true}, Period: c.Period, AuditAfter: c.AuditAfter, RevealAfter: c.RevealAfter}
	if got := now.FirstSeasonStart(base, mustTime(t, "2026-12-16T09:30:12Z")); !got.Equal(mustTime(t, "2026-12-16T09:00:00Z")) {
		t.Errorf("anchor now: %s", got)
	}
}

func TestCycleConfigValidate(t *testing.T) {
	for name, c := range map[string]struct{ yaml, want string }{
		"audit after reveal": {"anchor: \"2026-01-05T00:00:00Z\"\nperiod: 168h\nauditAfter: 160h\nrevealAfter: 156h\n", "want 0 < auditAfter < revealAfter < period"},
		"games after audit":  {"anchor: \"2026-01-05T00:00:00Z\"\nperiod: 168h\nauditAfter: 96h\nrevealAfter: 156h\n", "after the Audit"},
		"off-slot anchor":    {"anchor: \"2026-01-05T00:30:00Z\"\nperiod: 168h\nauditAfter: 120h\nrevealAfter: 156h\n", "not on a slot boundary"},
		"long season":        {"anchor: \"2026-01-05T00:00:00Z\"\nperiod: 168h\nauditAfter: 120h\nrevealAfter: 156h\nseason: {seasonDuration: 200h}\n", "longer than period"},
		"no anchor":          {"period: 168h\nauditAfter: 120h\nrevealAfter: 156h\n", "anchor: required"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := league.ParseCycleConfig([]byte(c.yaml))
			if err != nil {
				t.Fatal(err)
			}
			if err := cfg.Validate(20, 2, 2); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err %v, want %q", err, c.want)
			}
		})
	}
	// Every problem at once.
	cfg, _ := league.ParseCycleConfig([]byte("anchor: \"2026-01-05T00:30:00Z\"\nperiod: 168h\nauditAfter: 160h\nrevealAfter: 156h\n"))
	if err := cfg.Validate(20, 2, 2); err == nil || !strings.Contains(err.Error(), "slot boundary") || !strings.Contains(err.Error(), "auditAfter <") {
		t.Errorf("err %v", err)
	}
	if _, err := league.ParseCycleConfig([]byte("anchor: now\nperoid: 1h\n")); err == nil || !strings.Contains(err.Error(), "peroid") {
		t.Errorf("unknown key: %v", err)
	}
}

// smallCycle is a 4-hour "week" for the 6-team dev league: 4 games per
// team, a game-day every 5 minutes, the Audit 2h in, the Reveal at 3h.
const smallCycle = `anchor: "2026-03-30T00:00:00Z"
period: 4h
auditAfter: 2h
revealAfter: 3h
season: {gamesPerTeam: 4, slotLength: 5m, seasonDuration: 1h, restDays: [], paceMultiplier: 0, seriesLength: [1, 2]}
`

type cycleEnv struct {
	st    *store.Store
	clock *runnertest.FakeClock
	cfg   league.CycleConfig
}

func newCycleEnv(t *testing.T) *cycleEnv {
	t.Helper()
	root := storetest.Root(t)
	names, err := gen.LoadNames(filepath.Join(root, "content", "names"))
	if err != nil {
		t.Fatal(err)
	}
	w, err := ratings.LoadWeights(filepath.Join(root, "config", "ratings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := gen.LoadLeagueFile(filepath.Join(root, "config", "league.dev.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	st := storetest.New(t)
	if _, err := league.Boot(context.Background(), league.BootDeps{Store: st, File: f, FileHash: "h", Gen: gen.DefaultConfig(names), Weights: w}); err != nil {
		t.Fatal(err)
	}
	cfg, err := league.ParseCycleConfig([]byte(smallCycle))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(6, 2, 1); err != nil {
		t.Fatal(err)
	}
	return &cycleEnv{st: st, clock: runnertest.NewFakeClock(false), cfg: cfg}
}

func (e *cycleEnv) cycle(steps league.CycleSteps) *league.Cycle {
	return league.NewCycle(league.CycleDeps{Store: e.st, Generate: schedule.Games, Config: e.cfg, Steps: steps, Clock: e.clock})
}

func (e *cycleEnv) at(t *testing.T, ts time.Time) {
	t.Helper()
	if d := ts.Sub(e.clock.Now()); d > 0 {
		e.clock.Advance(d)
	}
}

func (e *cycleEnv) tick(t *testing.T, c *league.Cycle) {
	t.Helper()
	if err := c.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// state is "<state> <season>".
func (e *cycleEnv) state(t *testing.T) string {
	t.Helper()
	m, err := e.st.R.GetCycle(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if m.CycleState == nil {
		return "none"
	}
	return *m.CycleState + " " + *m.CycleSeasonID
}

// finish plays the season by decree: every game final, the season completed
// (what the scheduler does when the last game ends).
func (e *cycleEnv) finish(t *testing.T, season string) {
	t.Helper()
	if _, err := e.st.WriteDB().Exec("UPDATE games SET status = 'final' WHERE season_id = ?", season); err != nil {
		t.Fatal(err)
	}
	if err := league.SetStatus(context.Background(), e.st, season, league.StatusCompleted); err != nil {
		t.Fatal(err)
	}
}

func (e *cycleEnv) step(t *testing.T, season string, step league.StepName) db.CycleStep {
	t.Helper()
	row, err := e.st.R.GetStep(context.Background(), db.GetStepParams{SeasonID: season, Step: string(step)})
	if err != nil {
		t.Fatalf("step %s %s: %v", season, step, err)
	}
	return row
}

func (e *cycleEnv) times(t *testing.T, season string) league.CycleTimes {
	t.Helper()
	cfg, err := league.LoadConfig(context.Background(), e.st, season)
	if err != nil {
		t.Fatal(err)
	}
	return e.cfg.Times(cfg, cfg.StartsAt)
}

// A whole run: S1, then twice close → audit → reveal → next season. A new
// Cycle for every tick is a restart between every two steps.
func TestCycleRunsTheWeek(t *testing.T) {
	e := newCycleEnv(t)
	var hooks []string
	steps := league.CycleSteps{
		Close: func(_ context.Context, sc league.StepContext) error {
			hooks = append(hooks, "close "+sc.Season.ID)
			return nil
		},
		Audit: func(_ context.Context, sc league.StepContext) error {
			hooks = append(hooks, "audit "+sc.Season.ID)
			return nil
		},
		Reveal: func(_ context.Context, sc league.StepContext) error {
			hooks = append(hooks, "reveal "+sc.Season.ID)
			return nil
		},
		NewSeason: []league.StepFunc{func(_ context.Context, sc league.StepContext) error {
			hooks = append(hooks, fmt.Sprintf("new %s at %s", sc.Season.ID, sc.At.Format("15:04")))
			return nil
		}},
	}
	tick := func() { e.tick(t, e.cycle(steps)) }

	// The fake clock starts Wednesday 2026-04-01 19:05. The latest start in
	// the anchor's 4-hour chain is 16:00, but its Audit (18:00) has passed,
	// so season 1 is the next one, at 20:00.
	tick()
	if got := e.state(t); got != "running S1" {
		t.Fatalf("state %s", got)
	}
	s1 := e.times(t, "S1")
	if want := mustTime(t, "2026-04-01T20:00:00Z"); !s1.StartsAt.Equal(want) {
		t.Fatalf("S1 starts %s", s1.StartsAt)
	}
	if row, _ := e.st.R.GetSeason(context.Background(), "S1"); row.Status != league.StatusRunning {
		t.Fatalf("S1 is %s", row.Status)
	}
	if r := e.step(t, "S1", league.StepFirstSeason); r.Status != "done" || r.DueAt != "2026-04-01T20:00:00Z" {
		t.Errorf("first_season row %+v", r)
	}

	for n := 1; n <= 2; n++ {
		id, next := fmt.Sprintf("S%d", n), fmt.Sprintf("S%d", n+1)
		ts := e.times(t, id)
		e.at(t, ts.AuditAt.Add(-time.Minute))
		tick() // games not over: no close
		if got := e.state(t); got != "running "+id {
			t.Fatalf("before the games end: %s", got)
		}
		e.finish(t, id)
		tick() // closes; the Audit is a minute away
		if got := e.state(t); got != "closed "+id {
			t.Fatalf("after the games: %s", got)
		}
		var closedAt string
		if err := e.st.ReadDB().QueryRow("SELECT closed_at FROM seasons WHERE id = ?", id).Scan(&closedAt); err != nil || closedAt != ts.CloseAt.Format(time.RFC3339) {
			t.Errorf("closed_at %s, want %s (%v)", closedAt, ts.CloseAt.Format(time.RFC3339), err)
		}
		e.at(t, ts.AuditAt)
		tick()
		if got := e.state(t); got != "audited "+id {
			t.Fatalf("at the Audit: %s", got)
		}
		e.at(t, ts.RevealAt.Add(-time.Second))
		tick()
		if got := e.state(t); got != "audited "+id {
			t.Fatalf("before the Reveal: %s", got)
		}
		e.at(t, ts.RevealAt)
		tick()
		e.at(t, ts.NextSeasonAt)
		tick()
		if got := e.state(t); got != "running "+next {
			t.Fatalf("next season: %s", got)
		}
		row, _ := e.st.R.GetSeason(context.Background(), next)
		if row.Status != league.StatusRunning || row.PreviousSeasonID == nil || *row.PreviousSeasonID != id {
			t.Errorf("%s: %+v", next, row)
		}
		if got := e.times(t, next).StartsAt; !got.Equal(ts.NextSeasonAt) {
			t.Errorf("%s starts %s, want %s", next, got, ts.NextSeasonAt)
		}
		for step, due := range map[league.StepName]time.Time{league.StepClose: ts.CloseAt, league.StepAudit: ts.AuditAt, league.StepReveal: ts.RevealAt, league.StepNextSeason: ts.NextSeasonAt} {
			if r := e.step(t, id, step); r.Status != "done" || r.Attempts != 1 || r.DueAt != due.Format(time.RFC3339) {
				t.Errorf("%s %s: %+v, want due %s", id, step, r, due.Format(time.RFC3339))
			}
		}
	}
	want := "new S1 at 20:00,close S1,audit S1,reveal S1,new S2 at 00:00,close S2,audit S2,reveal S2,new S3 at 04:00"
	if got := strings.Join(hooks, ","); got != want {
		t.Errorf("hooks %s\nwant  %s", got, want)
	}
}

// The close waits on ErrSeasonNotOver without counting it as a failure.
func TestCycleCloseNotOverYet(t *testing.T) {
	e := newCycleEnv(t)
	notOver := 1
	c := e.cycle(league.CycleSteps{Close: func(context.Context, league.StepContext) error {
		if notOver > 0 {
			notOver--
			return league.ErrSeasonNotOver
		}
		return nil
	}})
	e.tick(t, c)
	e.finish(t, "S1")
	e.tick(t, c)
	if got := e.state(t); got != "running S1" {
		t.Fatalf("state %s", got)
	}
	if _, err := e.st.R.GetStep(context.Background(), db.GetStepParams{SeasonID: "S1", Step: "close"}); err == nil {
		t.Error("ErrSeasonNotOver left a step row")
	}
	e.tick(t, c) // no backoff: the next tick closes
	if got := e.state(t); got != "closed S1" {
		t.Fatalf("state %s", got)
	}
}

// dbDump is every row the cycle's steps could touch, for "unchanged".
func dbDump(t *testing.T, st *store.Store) string {
	t.Helper()
	var b strings.Builder
	for _, q := range []string{
		"SELECT id || status || COALESCE(closed_at, '') FROM seasons ORDER BY id",
		"SELECT COALESCE(cycle_state, '') || COALESCE(cycle_season_id, '') || COALESCE(cycle_updated_at, '') FROM league_meta",
		"SELECT count(*) FROM games", "SELECT count(*) FROM roster_entries", "SELECT count(*) FROM abilities",
		"SELECT season_id || step || status FROM cycle_steps WHERE status = 'done' ORDER BY 1",
	} {
		rows, err := st.ReadDB().Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			b.WriteString(s + "\n")
		}
		rows.Close()
	}
	return b.String()
}

// writeSomething writes a row in the step's transaction, so a rollback can
// be checked.
func writeSomething(ctx context.Context, sc league.StepContext) error {
	_, err := sc.Tx.ExecContext(ctx, "INSERT INTO abilities (id, name, description, kind, definition, version) VALUES ('partial', 'x', 'x', 'code', '{}', 1)")
	return err
}

func TestCycleStepFailureBacksOff(t *testing.T) {
	e := newCycleEnv(t)
	fails := 3
	c := e.cycle(league.CycleSteps{Audit: func(ctx context.Context, sc league.StepContext) error {
		if err := writeSomething(ctx, sc); err != nil {
			return err
		}
		if fails > 0 {
			fails--
			return errors.New("the auditors are on strike")
		}
		return nil
	}})
	e.tick(t, c)
	e.finish(t, "S1")
	e.tick(t, c)
	ts := e.times(t, "S1")
	e.at(t, ts.AuditAt)
	before := dbDump(t, e.st)

	e.tick(t, c)
	r := e.step(t, "S1", league.StepAudit)
	if r.Status != "failed" || r.Attempts != 1 || r.LastError == nil || !strings.Contains(*r.LastError, "strike") {
		t.Fatalf("failed row %+v", r)
	}
	if after := dbDump(t, e.st); after != before {
		t.Fatalf("a failed step wrote:\n%s\nwas\n%s", after, before)
	}
	// Retried after 1 minute, then 2, then 4 minutes.
	for i, wait := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		e.clock.Advance(wait - time.Second)
		e.tick(t, c)
		if r := e.step(t, "S1", league.StepAudit); r.Attempts != int64(i+1) {
			t.Fatalf("retried early: attempts %d after %v", r.Attempts, wait-time.Second)
		}
		e.clock.Advance(time.Second)
		e.tick(t, c)
	}
	if r := e.step(t, "S1", league.StepAudit); r.Status != "done" || r.Attempts != 4 {
		t.Errorf("after the retries: %+v", r)
	}
	if got := e.state(t); got != "audited S1" {
		t.Errorf("state %s", got)
	}
	if league.Backoff(7) != time.Hour || league.Backoff(30) != time.Hour || league.Backoff(6) != 32*time.Minute {
		t.Error("backoff caps")
	}
}

func TestCycleStepPanicsAndCancels(t *testing.T) {
	e := newCycleEnv(t)
	e.tick(t, e.cycle(league.CycleSteps{}))
	e.finish(t, "S1")
	e.tick(t, e.cycle(league.CycleSteps{}))
	e.at(t, e.times(t, "S1").AuditAt)

	// A panic: rolled back, recorded as a failure.
	before := dbDump(t, e.st)
	e.tick(t, e.cycle(league.CycleSteps{Audit: func(ctx context.Context, sc league.StepContext) error {
		if err := writeSomething(ctx, sc); err != nil {
			return err
		}
		panic("the ledger caught fire")
	}}))
	if after := dbDump(t, e.st); after != before {
		t.Fatal("a panicking step wrote")
	}
	if r := e.step(t, "S1", league.StepAudit); r.Status != "failed" || !strings.Contains(*r.LastError, "panicked: the ledger caught fire") {
		t.Fatalf("panic row %+v", r)
	}

	// The process dying mid-step (the context ends inside it): rolled back,
	// not a failure, run again by the next tick.
	e.clock.Advance(time.Minute) // past the panic's backoff
	ctx, cancel := context.WithCancel(context.Background())
	err := e.cycle(league.CycleSteps{Audit: func(ctx context.Context, sc league.StepContext) error {
		if err := writeSomething(ctx, sc); err != nil {
			return err
		}
		cancel()
		return ctx.Err()
	}}).Tick(ctx)
	if err == nil {
		t.Fatal("a cancelled tick returned nil")
	}
	if r := e.step(t, "S1", league.StepAudit); r.Attempts != 1 {
		t.Errorf("the cancel counted as a failure: %+v", r)
	}
	if after := dbDump(t, e.st); after != before {
		t.Fatal("a cancelled step wrote")
	}
	e.tick(t, e.cycle(league.CycleSteps{}))
	if got := e.state(t); got != "audited S1" {
		t.Errorf("state %s", got)
	}
}

// Two cycles (two processes' worth) ticking at once run each step once.
func TestCycleConcurrentTicks(t *testing.T) {
	e := newCycleEnv(t)
	var mu sync.Mutex
	runs := 0
	hook := func(context.Context, league.StepContext) error { mu.Lock(); runs++; mu.Unlock(); return nil }
	cycles := []*league.Cycle{e.cycle(league.CycleSteps{NewSeason: []league.StepFunc{hook}}), e.cycle(league.CycleSteps{NewSeason: []league.StepFunc{hook}})}
	var wg sync.WaitGroup
	for _, c := range append(cycles, cycles...) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := c.Tick(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if runs != 1 || e.state(t) != "running S1" {
		t.Errorf("new-season hook ran %d times; state %s", runs, e.state(t))
	}
	if r := e.step(t, "S1", league.StepFirstSeason); r.Attempts != 1 {
		t.Errorf("first_season %+v", r)
	}
	var n int
	_ = e.st.ReadDB().QueryRow("SELECT count(*) FROM seasons WHERE number IS NOT NULL").Scan(&n)
	if n != 1 {
		t.Errorf("%d numbered seasons", n)
	}
}

// Booting on a Saturday with the default config starts season 1 next Monday.
func TestCycleFirstSeasonOnASaturday(t *testing.T) {
	e := newCycleEnv(t)
	e.cfg = defaultCycle(t)
	if err := e.cfg.Validate(6, 2, 1); err != nil {
		t.Fatal(err)
	}
	e.at(t, mustTime(t, "2026-04-04T08:00:00Z")) // a Saturday
	e.tick(t, e.cycle(league.CycleSteps{}))
	if got := e.times(t, "S1"); !got.StartsAt.Equal(mustTime(t, "2026-04-06T00:00:00Z")) || !got.AuditAt.Equal(mustTime(t, "2026-04-11T00:00:00Z")) {
		t.Errorf("S1 %+v", got)
	}
}

func TestCycleStatusAndSealing(t *testing.T) {
	e := newCycleEnv(t)
	c := e.cycle(league.CycleSteps{})
	s, err := c.Status(context.Background())
	if err != nil || !s.Persistent || s.State != "" || s.Next != league.StepFirstSeason {
		t.Fatalf("before S1: %+v, %v", s, err)
	}
	e.tick(t, c)
	s, _ = c.Status(context.Background())
	ts := e.times(t, "S1")
	if s.SeasonID != "S1" || s.Number != 1 || s.State != league.CycleRunning || s.Next != league.StepClose || s.WaitingFor != "games" || s.Times != ts {
		t.Errorf("running: %+v", s)
	}
	if until, sealed, err := c.SealedUntil(context.Background(), "S1"); err != nil || !sealed || !until.Equal(ts.AuditAt) {
		t.Errorf("sealed %v until %s", sealed, until)
	}
	e.finish(t, "S1")
	e.tick(t, c)
	s, _ = c.Status(context.Background())
	if s.Next != league.StepAudit || s.WaitingFor != "time" || !s.NextDueAt.Equal(ts.AuditAt) || len(s.Recent) != 2 {
		t.Errorf("closed: %+v", s)
	}
	e.at(t, ts.AuditAt)
	e.tick(t, c)
	if _, sealed, _ := c.SealedUntil(context.Background(), "S1"); sealed {
		t.Error("still sealed after the Audit")
	}
	if err := c.Healthy(context.Background()); err != nil {
		t.Error(err)
	}
}

func TestCycleOnRandomLeagueDoesNothing(t *testing.T) {
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 6, 2, 1)
	cfg, _ := league.ParseCycleConfig([]byte(smallCycle))
	c := league.NewCycle(league.CycleDeps{Store: st, Generate: schedule.Games, Config: cfg, Clock: runnertest.NewFakeClock(false)})
	if err := c.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = st.ReadDB().QueryRow("SELECT count(*) FROM seasons WHERE number IS NOT NULL").Scan(&n)
	if s, err := c.Status(context.Background()); err != nil || s.Persistent || n != 0 {
		t.Errorf("status %+v, %v; %d numbered seasons", s, err, n)
	}
}

// On the persistent league the cycle owns seasons, and a closed season's
// failed games stay failed.
func TestCycleGuards(t *testing.T) {
	e := newCycleEnv(t)
	ctx := context.Background()
	admin := &league.Admin{Store: e.st, Generate: schedule.Games}
	if _, err := admin.CreateSeason(ctx, nil); !errors.Is(err, league.ErrCycleManaged) {
		t.Errorf("admin create on a file league: %v", err)
	}
	c := e.cycle(league.CycleSteps{})
	e.tick(t, c)
	fail := func(id string) {
		if _, err := e.st.WriteDB().Exec("UPDATE games SET status = 'failed', failure_reason = 'x' WHERE id = ?", id); err != nil {
			t.Fatal(err)
		}
	}
	fail("S1-G0001")
	if err := e.st.ResetFailedGame(ctx, "S1-G0001", "v"); err != nil {
		t.Errorf("replay before the close: %v", err)
	}
	fail("S1-G0001")
	e.finish(t, "S1") // marks every game final; fail one again after
	fail("S1-G0002")
	e.tick(t, c)
	if err := e.st.ResetFailedGame(ctx, "S1-G0002", "v"); !errors.Is(err, store.ErrSeasonClosed) {
		t.Errorf("replay after the close: %v", err)
	}
}

// ---------------------------------------------------------------- E16.5

// The dev cycle validates for the dev league and runs two weeks by Tick
// alone, each season starting half an hour after the one before.
func TestDevCycleRunsTwoWeeks(t *testing.T) {
	e := newCycleEnv(t)
	cfg, err := league.LoadCycleConfig(filepath.Join(storetest.Root(t), "config", "cycle.dev.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(6, 2, 1); err != nil {
		t.Fatal(err)
	}
	e.cfg = cfg
	c := e.cycle(league.CycleSteps{})
	e.tick(t, c)
	s1 := e.times(t, "S1")
	if want := mustTime(t, "2026-04-01T19:04:00Z"); !s1.StartsAt.Equal(want) || s1.CloseAt.Sub(s1.StartsAt) != 20*time.Minute {
		t.Fatalf("S1 %+v", s1)
	}
	for n := 1; n <= 2; n++ {
		id := fmt.Sprintf("S%d", n)
		ts := e.times(t, id)
		if got := count(t, e.st, "SELECT count(*) FROM games WHERE season_id = ?", id); got != 30 {
			t.Errorf("%s has %d games", id, got)
		}
		e.finish(t, id)
		for _, at := range []time.Time{ts.CloseAt, ts.AuditAt, ts.RevealAt, ts.NextSeasonAt} {
			e.at(t, at)
			e.tick(t, c)
		}
		if got, want := e.state(t), fmt.Sprintf("running S%d", n+1); got != want {
			t.Fatalf("after week %d: %s", n, got)
		}
		if got := e.times(t, fmt.Sprintf("S%d", n+1)).StartsAt; !got.Equal(ts.StartsAt.Add(30 * time.Minute)) {
			t.Errorf("S%d starts %s", n+1, got)
		}
	}
}

func cycleWithScheduler(e *cycleEnv, t *testing.T, dev bool, steps league.CycleSteps) *league.Cycle {
	sched := league.NewSeasonScheduler(league.SchedulerDeps{
		Store: e.st, Games: newFakeGames(t, e.st, &clock{now: e.clock.Now()}, 10), Setups: league.BuilderSetups{Builder: builder(t, e.st)},
	})
	return league.NewCycle(league.CycleDeps{Store: e.st, Scheduler: sched, Generate: schedule.Games, Config: e.cfg, Steps: steps, Clock: e.clock, Dev: dev})
}

func TestCycleAdvance(t *testing.T) {
	e := newCycleEnv(t)
	ctx := context.Background()
	if _, err := cycleWithScheduler(e, t, false, league.CycleSteps{}).Advance(ctx); !errors.Is(err, league.ErrDevOnly) {
		t.Errorf("prod advance: %v", err)
	}
	c := cycleWithScheduler(e, t, true, league.CycleSteps{})

	// Before S1, advance creates it.
	if r, err := c.Advance(ctx); err != nil || r.Step != league.StepFirstSeason || r.State != league.CycleRunning {
		t.Fatalf("first advance %+v, %v", r, err)
	}
	// While S1 has games, advance fast-forwards them; a paused season refuses.
	if r, err := c.Advance(ctx); err != nil || r.Action != "fast_forward" || r.Games != 12 {
		t.Fatalf("fast-forward %+v, %v", r, err)
	}
	if err := league.SetStatus(ctx, e.st, "S1", league.StatusPaused); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Advance(ctx); !errors.Is(err, league.ErrNothingToDo) || !strings.Contains(err.Error(), "paused") {
		t.Errorf("paused: %v", err)
	}
	if s, _ := c.Status(ctx); s.WaitingFor != "paused" || !s.CanAdvance {
		t.Errorf("paused status %+v", s)
	}
	e.finish(t, "S1")

	// Then each advance runs the next step, ignoring its time.
	for _, want := range []league.StepName{league.StepClose, league.StepAudit, league.StepReveal, league.StepNextSeason} {
		r, err := c.Advance(ctx)
		if err != nil || r.Action != "step" || r.Step != want {
			t.Fatalf("advance to %s: %+v, %v", want, r, err)
		}
	}
	// S2 started at the current slot, not S1's start + period.
	s2 := e.times(t, "S2")
	if want := mustTime(t, "2026-04-01T19:05:00Z"); !s2.StartsAt.Equal(want) || e.state(t) != "running S2" {
		t.Errorf("S2 starts %s (%s)", s2.StartsAt, e.state(t))
	}
	if r := e.step(t, "S1", league.StepAudit); r.DueAt != e.times(t, "S1").AuditAt.Format(time.RFC3339) {
		t.Errorf("an advanced step records its planned time: %+v", r)
	}
}

func TestCycleRetry(t *testing.T) {
	e := newCycleEnv(t)
	ctx := context.Background()
	broken := true
	c := cycleWithScheduler(e, t, true, league.CycleSteps{Audit: func(context.Context, league.StepContext) error {
		if broken {
			return errors.New("content/audit.yaml: line 3: bad category")
		}
		return nil
	}})
	if _, _, err := c.Retry(ctx); !errors.Is(err, league.ErrNothingToDo) {
		t.Errorf("retry with nothing failing: %v", err)
	}
	e.tick(t, c)
	e.finish(t, "S1")
	e.tick(t, c)
	ts := e.times(t, "S1")
	e.at(t, ts.AuditAt)
	e.tick(t, c) // fails

	s, err := c.Status(ctx)
	if err != nil || s.Failing == nil || s.Failing.Step != league.StepAudit || !strings.Contains(s.Failing.LastError, "bad category") ||
		!s.RetryAt.Equal(ts.AuditAt.Add(time.Minute)) || s.WaitingFor != "nothing" {
		t.Fatalf("failing status %+v, %v", s, err)
	}
	if _, err := c.Advance(ctx); !errors.Is(err, league.ErrNothingToDo) || !strings.Contains(err.Error(), "retry it first") {
		t.Errorf("advance while failing: %v", err)
	}
	if _, _, err := c.Retry(ctx); !errors.Is(err, league.ErrStepFailed) || !strings.Contains(err.Error(), "bad category") {
		t.Errorf("retry, still broken: %v", err)
	}
	if r := e.step(t, "S1", league.StepAudit); r.Attempts != 2 {
		t.Errorf("attempts %d", r.Attempts)
	}
	broken = false
	step, state, err := c.Retry(ctx) // no waiting for the backoff
	if err != nil || step != league.StepAudit || state != league.CycleAudited {
		t.Errorf("retry, fixed: %s %s %v", step, state, err)
	}
}

// ---------------------------------------------------------------- E17.1

// Cycle seasons are created sealed until their Audit, which lifts the seal;
// admin and tool seasons are never sealed.
func TestCycleSealsUntilTheAudit(t *testing.T) {
	e := newCycleEnv(t)
	ctx := context.Background()
	c := e.cycle(league.CycleSteps{})
	e.tick(t, c)
	s1, err := e.st.Season(ctx, "S1")
	ts := e.times(t, "S1")
	if err != nil || !s1.StatsSealed || s1.UnsealsAt == nil || *s1.UnsealsAt != ts.AuditAt.Format(time.RFC3339) {
		t.Fatalf("S1 %+v, %v", s1, err)
	}
	e.finish(t, "S1")
	e.tick(t, c) // closed: still sealed
	if s1, _ = e.st.Season(ctx, "S1"); !s1.StatsSealed {
		t.Error("unsealed at the close")
	}
	e.at(t, ts.AuditAt)
	e.tick(t, c)
	if s1, _ = e.st.Season(ctx, "S1"); s1.StatsSealed {
		t.Error("still sealed after the Audit")
	}
}

func TestCreateSeasonSealOptions(t *testing.T) {
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 6, 2, 1)
	ctx := context.Background()
	cfg := league.Dev()
	audit := mustTime(t, "2026-01-10T00:00:00Z")
	sealed, err := league.CreateSeason(ctx, st, cfg, league.CreateOptions{RosterFrom: storetest.Season, SealStats: true, UnsealsAt: &audit})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := league.CreateSeason(ctx, st, cfg, league.CreateOptions{RosterFrom: storetest.Season})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := st.Season(ctx, sealed)
	b, _ := st.Season(ctx, plain)
	if !a.StatsSealed || a.UnsealsAt == nil || *a.UnsealsAt != "2026-01-10T00:00:00Z" || b.StatsSealed || b.UnsealsAt != nil {
		t.Errorf("sealed %+v, plain %+v", a, b)
	}
	admin := &league.Admin{Store: st, Generate: schedule.Games}
	created, err := admin.CreateSeason(ctx, []byte(`{"teams": 6, "leagues": 2, "divisionsPerLeague": 1, "gamesPerTeam": 4, "restDays": []}`))
	if err != nil {
		t.Fatal(err)
	}
	if si, _ := st.Season(ctx, created.ID); si.StatsSealed {
		t.Error("an admin season is sealed")
	}
}
