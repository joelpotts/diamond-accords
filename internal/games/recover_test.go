package games_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/games"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// crashed stores a game left in_progress by a crash after storing its
// first n events (n < 0: all of them), and returns the uninterrupted
// reference run of the same game.
func (e *env) crashed(t *testing.T, id string, seed uint64, n int, opts ...games.BuildOpt) []events.Envelope {
	t.Helper()
	ctx := context.Background()
	prep, err := e.svc.Builder.Build(ctx, id, e.teams[0], e.teams[1], seed, games.RosterSeason, opts...)
	if err != nil {
		t.Fatal(err)
	}
	setup := prep.Setup
	snap, hooksJSON, err := prep.Rows()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.W.CreateGame(ctx, db.CreateGameParams{
		ID: id, Kind: "exhibition", AwayTeamID: e.teams[0], HomeTeamID: e.teams[1], Seed: int64(seed),
		EngineVersion: setup.Version, SchemaVersion: events.SchemaVersion, Hooks: hooksJSON, SetupSnapshot: snap,
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkInProgress(ctx, id, time.Now()); err != nil {
		t.Fatal(err)
	}
	root := storetest.Root(t)
	lib, _, err := narration.Load(os.DirFS(filepath.Join(root, "content", "narration")))
	if err != nil {
		t.Fatal(err)
	}
	_, ref, err := runner.RunHeadless(ctx, setup, lib, narration.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n < 0 {
		n = len(ref)
	}
	w := store.NewEventWriter(e.st, id, store.WriterOptions{FlushEvery: 1 << 20})
	for _, ev := range ref[:n] {
		if err := w.Append(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	return ref
}

func (e *env) recoverer() *games.Recoverer {
	return &games.Recoverer{Store: e.st, Manager: e.manager, Builder: e.svc.Builder, Logger: e.svc.Logger}
}

func stored(t *testing.T, st *store.Store, id string) []events.Envelope {
	t.Helper()
	evs, err := st.ListEventsAfter(context.Background(), id, 0, 100_000)
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func sameLog(t *testing.T, got, want []events.Envelope) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d events stored, want %d", len(got), len(want))
	}
	for i := range want {
		a, _ := json.Marshal(got[i])
		b, _ := json.Marshal(want[i])
		if string(a) != string(b) {
			t.Fatalf("event %d differs from the uninterrupted run:\n%s\n%s", i+1, a, b)
		}
	}
}

func status(t *testing.T, st *store.Store, id string) db.Game {
	t.Helper()
	g, err := st.R.GetGame(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestRecoverCarriesOnWhereItStopped(t *testing.T) {
	e := newEnv(t, 5)
	ref := e.crashed(t, "EX-R", 99, 200)
	rep, err := e.recoverer().Recover(context.Background(), "EX-R", runner.ModeFast, 0)
	if err != nil || rep.Outcome != games.OutcomeResumed || rep.LastSeq != 200 {
		t.Fatalf("%+v %v", rep, err)
	}
	res := e.wait(t)
	if res.Status != runner.StatusFinal {
		t.Fatalf("result %+v", res)
	}
	// The whole stored log equals the uninterrupted run: types, payloads,
	// state, narration. No gap, no repeat.
	sameLog(t, stored(t, e.st, "EX-R"), ref)
	if g := status(t, e.st, "EX-R"); g.Status != "final" {
		t.Fatalf("status %s", g.Status)
	}
}

func TestRecoverLiveRestoresTheHub(t *testing.T) {
	e := newEnv(t, 5)
	e.crashed(t, "EX-L", 7, 120)
	if _, err := e.recoverer().Recover(context.Background(), "EX-L", runner.ModeLive, 1); err != nil {
		t.Fatal(err)
	}
	// Right after the hand-off the hub has the last 50 regenerated events
	// (and, paced at 1 event a second, little more).
	var snap struct {
		Events []struct{ Seq int64 } `json:"events"`
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, b, err := e.hub.SubscribeGame("EX-L", -1); err == nil {
			raw := string(b.Frames[0])
			data := raw[strings.Index(raw, "data: ")+6 : strings.LastIndex(raw, "\n\n")]
			if err := json.Unmarshal([]byte(data), &snap); err != nil {
				t.Fatal(err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the game never reached the hub")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(snap.Events) != 50 || snap.Events[0].Seq > 72 || snap.Events[49].Seq < 120 {
		t.Fatalf("snapshot: %d events, %d..%d", len(snap.Events), snap.Events[0].Seq, snap.Events[len(snap.Events)-1].Seq)
	}
	if st := e.manager.Running(); st != 1 {
		t.Fatalf("%d running: a recovered game counts against the limit", st)
	}
}

func TestRecoverStopsAtADivergedEvent(t *testing.T) {
	e := newEnv(t, 5)
	e.failOK = true
	e.crashed(t, "EX-T", 5, 150)
	if _, err := e.st.WriteDB().Exec(`UPDATE game_events SET type = 'walk' WHERE game_id = 'EX-T' AND seq = 77`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.recoverer().Recover(context.Background(), "EX-T", runner.ModeFast, 0); err != nil {
		t.Fatal(err)
	}
	e.wait(t)
	g := status(t, e.st, "EX-T")
	if g.Status != "failed" || g.FailureReason == nil || !strings.HasPrefix(*g.FailureReason, "determinism_mismatch at seq 77") {
		t.Fatalf("status %s, reason %v", g.Status, g.FailureReason)
	}
	if n, _ := e.st.R.CountEvents(context.Background(), "EX-T"); n != 150 {
		t.Fatalf("%d events stored: something was written after the mismatch", n)
	}
}

func TestRecoverRefusesAnotherEngineVersion(t *testing.T) {
	e := newEnv(t, 5)
	e.crashed(t, "EX-V", 5, 50)
	if _, err := e.st.WriteDB().Exec(`UPDATE games SET engine_version = 'old' WHERE id = 'EX-V'`); err != nil {
		t.Fatal(err)
	}
	rep, err := e.recoverer().Recover(context.Background(), "EX-V", runner.ModeFast, 0)
	if err != nil || rep.Outcome != games.OutcomeFailed || !strings.HasPrefix(rep.Reason, "engine_version_mismatch") {
		t.Fatalf("%+v %v", rep, err)
	}
	if g := status(t, e.st, "EX-V"); g.Status != "failed" || !strings.HasPrefix(*g.FailureReason, "engine_version_mismatch") {
		t.Fatalf("status %s", g.Status)
	}
	if e.manager.Running() != 0 {
		t.Fatal("a mismatched game was started")
	}
}

func TestRecoverFinalizesAnEndedGame(t *testing.T) {
	e := newEnv(t, 5)
	ref := e.crashed(t, "EX-E", 5, -1) // game_end stored, FinishGame never ran
	rep, err := e.recoverer().Recover(context.Background(), "EX-E", runner.ModeLive, 1)
	if err != nil || rep.Outcome != games.OutcomeFinalized || rep.Mode != runner.ModeFast {
		t.Fatalf("%+v %v", rep, err)
	}
	e.wait(t)
	sameLog(t, stored(t, e.st, "EX-E"), ref)
	if g := status(t, e.st, "EX-E"); g.Status != "final" || g.FinalState == nil {
		t.Fatalf("status %s", g.Status)
	}
	if lines, _ := e.st.R.ListBattingLines(context.Background(), "EX-E"); len(lines) != 18 {
		t.Fatalf("%d batting lines", len(lines))
	}
}

func TestRecoverRestartsAGameWithNothingStored(t *testing.T) {
	e := newEnv(t, 5)
	ref := e.crashed(t, "EX-0", 5, 0)
	rep, err := e.recoverer().Recover(context.Background(), "EX-0", runner.ModeFast, 0)
	if err != nil || rep.Outcome != games.OutcomeRestarted {
		t.Fatalf("%+v %v", rep, err)
	}
	e.wait(t)
	sameLog(t, stored(t, e.st, "EX-0"), ref)
}

func TestRecoverAllAndCapacity(t *testing.T) {
	e := newEnv(t, 1)
	e.crashed(t, "EX-A", 5, 100)
	e.crashed(t, "EX-B", 6, 100)
	reps := e.recoverer().RecoverAll(context.Background(), runner.ModeLive, 1)
	if len(reps) != 2 {
		t.Fatalf("%d reports", len(reps))
	}
	started, refused := 0, 0
	for _, r := range reps {
		switch {
		case r.Outcome == games.OutcomeResumed:
			started++
		case strings.Contains(r.Reason, "concurrent game limit"):
			refused++
		}
	}
	if started != 1 || refused != 1 || e.manager.Running() != 1 {
		t.Fatalf("reports %+v", reps)
	}
	// The refused one is still in_progress for later; a second pass skips
	// the one that's running.
	again := e.recoverer().RecoverAll(context.Background(), runner.ModeLive, 1)
	if len(again) != 1 {
		t.Fatalf("second pass: %+v", again)
	}
}

func TestRunRecoversAGameLeftInProgress(t *testing.T) {
	e := newEnv(t, 5)
	e.svc.Recoverer = e.recoverer()
	ref := e.crashed(t, "EX-S", 8, 300)
	started, err := e.svc.Run(context.Background(), "EX-S", runner.ModeFast, nil)
	if err != nil || started.Mode != runner.ModeFast {
		t.Fatalf("%+v %v", started, err)
	}
	e.wait(t)
	sameLog(t, stored(t, e.st, "EX-S"), ref)
	// Without a Recoverer it's refused as before.
	e.svc.Recoverer = nil
	e.crashed(t, "EX-N", 9, 10)
	if _, err := e.svc.Run(context.Background(), "EX-N", runner.ModeFast, nil); !errors.Is(err, games.ErrNotRunning) {
		t.Fatalf("without recovery: %v", err)
	}
}
