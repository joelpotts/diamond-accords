package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/bip"
	"baseball-sim/internal/engine/chaos"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/pitch"
	"baseball-sim/internal/stats"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// playSaved plays a real game between two saved teams (rosters of the
// test season) and returns its events.
func playSaved(t testing.TB, s *store.Store, gameID, away, home string, seed uint64) []events.Envelope {
	t.Helper()
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	snap := func(id string) engine.TeamSnapshot {
		team, players, err := s.LoadTeam(context.Background(), domain.TeamID(id), season)
		if err != nil {
			t.Fatal(err)
		}
		ts, err := engine.NewTeamSnapshot(team, players)
		if err != nil {
			t.Fatal(err)
		}
		return ts
	}
	setup := engine.Setup{
		GameID: gameID, Seed: seed, Away: snap(away), Home: snap(home), Rules: engine.DefaultRules(),
		Version: engine.Version(c), Constants: c, Pitch: pitch.NewResolver(c.Pitch).WithBunts(c.Chaos.Bunt), BIP: bip.NewTableResolver(c.BIP).WithBunts(c.Chaos.Bunt), Chaos: chaos.NewResolver(c.Chaos),
	}
	return enginetest.RunGame(t, setup)
}

// startedGame creates a game, marks it in progress and stores its events.
func startedGame(t testing.TB, s *store.Store, p db.CreateGameParams) []events.Envelope {
	t.Helper()
	ctx := context.Background()
	createGame(t, s, p)
	if err := s.MarkInProgress(ctx, p.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	evts := playSaved(t, s, p.ID, p.AwayTeamID, p.HomeTeamID, uint64(p.Seed))
	insertEvents(t, s, evts)
	return evts
}

func exhibition(id, away, home string, seed int64) db.CreateGameParams {
	p := gameParams(id, away, home)
	p.SeasonID, p.Kind, p.Seed = nil, "exhibition", seed
	return p
}

func count(t *testing.T, s *store.Store, table, gameID string) int {
	t.Helper()
	var n int
	if err := s.ReadDB().QueryRow("SELECT count(*) FROM "+table+" WHERE game_id = ?", gameID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestFinishGame(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	createGame(t, s, exhibition("EX1", away, home, 7))
	if err := s.MarkInProgress(ctx, "EX1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkInProgress(ctx, "EX1", time.Now()); !errors.Is(err, store.ErrNotScheduled) {
		t.Fatalf("second start: %v", err)
	}
	evts := playSaved(t, s, "EX1", away, home, 7)

	// Most events are stored already; the rest are still in the writer
	// and go in with the end-of-game transaction.
	w := store.NewEventWriter(s, "EX1", store.WriterOptions{FlushEvery: 100_000})
	insertEvents(t, s, evts[:len(evts)-37])
	for _, ev := range evts[len(evts)-37:] {
		if err := w.Append(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "EX1", Writer: w}); err != nil {
		t.Fatal(err)
	}

	g, err := s.R.GetGame(ctx, "EX1")
	if err != nil {
		t.Fatal(err)
	}
	end := evts[len(evts)-1].Payload.(events.GameEnd)
	if g.Status != "final" || *g.AwayScore != int64(end.Away) || *g.HomeScore != int64(end.Home) ||
		*g.Innings != int64(end.Innings) || g.EndedAt == nil {
		t.Fatalf("game row %+v", g)
	}
	if n := count(t, s, "game_events", "EX1"); n != len(evts) || w.Pending() != 0 {
		t.Fatalf("%d events stored of %d, %d pending", n, len(evts), w.Pending())
	}
	if b, p, f, tl := count(t, s, "batting_lines", "EX1"), count(t, s, "pitching_lines", "EX1"), count(t, s, "fielding_lines", "EX1"),
		count(t, s, "team_lines", "EX1"); b != 18 || p != 2 || f != 18 || tl != 2 {
		t.Fatalf("lines: %d batting, %d pitching, %d fielding, %d team", b, p, f, tl)
	}
	box, _ := stats.FromEvents(evts)
	var fs store.FinalState
	if err := json.Unmarshal([]byte(*g.FinalState), &fs); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fs.LineScore, box.LineScore) || fs.Decisions != box.Decisions ||
		fs.RHE.Away.R != end.Away || fs.RHE.Home.H != box.Totals[1].H || fs.State != evts[len(evts)-1].State {
		t.Fatalf("final state %+v", fs)
	}
	if rows, _ := s.R.ListSeasonStandings(ctx, season); len(rows) != 0 {
		t.Fatalf("an exhibition touched standings: %v", rows)
	}

	// Again: ErrAlreadyFinal, nothing changes.
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "EX1"}); !errors.Is(err, store.ErrAlreadyFinal) {
		t.Fatalf("second finish: %v", err)
	}
	if count(t, s, "batting_lines", "EX1") != 18 || count(t, s, "game_events", "EX1") != len(evts) {
		t.Fatal("second finish changed rows")
	}
}

func TestFinishGameIsAtomic(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	p := gameParams("S1", away, home) // a season game, so standings are written too
	evts := startedGame(t, s, p)
	t.Cleanup(func() { store.SetFinishFault(nil) })
	// "standings" and "totals" fail after the team lines (E18.1) are written.
	for _, step := range []string{"lines", "standings", "totals"} {
		boom := errors.New("injected at " + step)
		store.SetFinishFault(func(s string) error {
			if s == step {
				return boom
			}
			return nil
		})
		if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "S1", Events: evts}); !errors.Is(err, boom) {
			t.Fatalf("%s: err %v", step, err)
		}
		g, _ := s.R.GetGame(ctx, "S1")
		if g.Status != "in_progress" || g.FinalState != nil {
			t.Fatalf("%s: game %s", step, g.Status)
		}
		if count(t, s, "batting_lines", "S1")+count(t, s, "pitching_lines", "S1")+count(t, s, "fielding_lines", "S1")+
			count(t, s, "team_lines", "S1") != 0 {
			t.Fatalf("%s: lines left behind", step)
		}
		if rows, _ := s.R.ListSeasonStandings(ctx, season); len(rows) != 0 {
			t.Fatalf("%s: standings written", step)
		}
	}
	store.SetFinishFault(nil)
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "S1", Events: evts}); err != nil {
		t.Fatal(err)
	}
}

// standing is the expected standings row, computed independently.
type standing struct {
	w, l, rs, ra, streak int
	last10               []string
}

func (x *standing) add(won bool, rs, ra int) {
	x.rs += rs
	x.ra += ra
	mark := "L"
	switch {
	case won && x.streak > 0:
		x.streak++
	case won:
		x.streak = 1
	case x.streak < 0:
		x.streak--
	default:
		x.streak = -1
	}
	if won {
		x.w++
		mark = "W"
	} else {
		x.l++
	}
	x.last10 = append([]string{mark}, x.last10...)
	if len(x.last10) > 10 {
		x.last10 = x.last10[:10]
	}
}

func checkStandings(t *testing.T, s *store.Store, want map[string]*standing) {
	t.Helper()
	rows, err := s.R.ListSeasonStandings(context.Background(), season)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(want) {
		t.Fatalf("%d standings rows, want %d", len(rows), len(want))
	}
	for _, r := range rows {
		x := want[r.TeamID]
		var last10 []string
		_ = json.Unmarshal([]byte(r.Last10), &last10)
		if int(r.W) != x.w || int(r.L) != x.l || int(r.Rs) != x.rs || int(r.Ra) != x.ra || int(r.Streak) != x.streak ||
			!reflect.DeepEqual(last10, x.last10) {
			t.Fatalf("%s: got w%d l%d rs%d ra%d streak%d %v, want %+v", r.TeamID, r.W, r.L, r.Rs, r.Ra, r.Streak, last10, *x)
		}
	}
}

func TestStandings(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	want := map[string]*standing{away: {}, home: {}}
	streakFlips := 0
	n := 50 // the acceptance criterion; 16 with -short, which CI runs under the race detector
	if testing.Short() {
		n = 16
	}
	for i := range n {
		p := gameParams(fmt.Sprintf("S%02d", i), away, home)
		if i%2 == 1 {
			p.AwayTeamID, p.HomeTeamID = home, away
		}
		p.GameDay, p.Seed = ptr(int64(i+1)), int64(1000+i)
		evts := startedGame(t, s, p)
		if err := s.FinishGame(ctx, store.FinishGameInput{GameID: p.ID}); err != nil {
			t.Fatal(err)
		}
		end := evts[len(evts)-1].Payload.(events.GameEnd)
		before := want[away].streak
		want[p.AwayTeamID].add(end.Away > end.Home, end.Away, end.Home)
		want[p.HomeTeamID].add(end.Home > end.Away, end.Home, end.Away)
		if (before > 0) != (want[away].streak > 0) {
			streakFlips++
		}
		checkStandings(t, s, want)
	}
	if streakFlips == 0 {
		t.Errorf("no streak changed sign in %d games; the test isn't exercising it", n)
	}
	// Rebuilding from the games gives the same table.
	if err := s.RecomputeStandings(ctx, season); err != nil {
		t.Fatal(err)
	}
	checkStandings(t, s, want)
}

func TestMarkFailedAndAborted(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	startedGame(t, s, exhibition("F", away, home, 1))
	if err := s.MarkFailed(ctx, "F", "engine exploded"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFailed(ctx, "F", "again"); err != nil {
		t.Fatalf("repeat: %v", err)
	}
	g, _ := s.R.GetGame(ctx, "F")
	if g.Status != "failed" || g.FailureReason == nil || *g.FailureReason != "engine exploded" || g.FinalState != nil || g.EndedAt == nil {
		t.Fatalf("failed game %+v", g)
	}
	if count(t, s, "batting_lines", "F") != 0 {
		t.Fatal("lines written for a failed game")
	}

	evts := startedGame(t, s, exhibition("FIN", away, home, 2))
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "FIN", Events: evts}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFailed(ctx, "FIN", "late"); !errors.Is(err, store.ErrNotInProgress) {
		t.Fatalf("failing a final game: %v", err)
	}
	if err := s.MarkAborted(ctx, "FIN"); !errors.Is(err, store.ErrNotInProgress) {
		t.Fatalf("aborting a final game: %v", err)
	}
	if g, _ := s.R.GetGame(ctx, "FIN"); g.Status != "final" {
		t.Fatalf("final game became %s", g.Status)
	}

	startedGame(t, s, exhibition("AB", away, home, 3))
	if err := s.MarkAborted(ctx, "AB"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkAborted(ctx, "AB"); err != nil {
		t.Fatalf("repeat: %v", err)
	}
	if g, _ := s.R.GetGame(ctx, "AB"); g.Status != "aborted" || g.FailureReason != nil || g.FinalState != nil {
		t.Fatalf("aborted game %+v", g)
	}
	if err := s.MarkFailed(ctx, "nope", "x"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown game: %v", err)
	}
}

func TestResetFailedGame(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	evts := startedGame(t, s, exhibition("R", away, home, 4))
	if err := s.ResetFailedGame(ctx, "R", "v2"); !errors.Is(err, store.ErrNotFailed) {
		t.Fatalf("resetting an in-progress game: %v", err)
	}
	if err := s.MarkFailed(ctx, "R", "bug"); err != nil {
		t.Fatal(err)
	}

	boom := errors.New("injected")
	store.SetFinishFault(func(step string) error {
		if step == "reset" {
			return boom
		}
		return nil
	})
	t.Cleanup(func() { store.SetFinishFault(nil) })
	if err := s.ResetFailedGame(ctx, "R", "v2"); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	if g, _ := s.R.GetGame(ctx, "R"); g.Status != "failed" || count(t, s, "game_events", "R") != len(evts) {
		t.Fatalf("after a failed reset: %s, %d events", g.Status, count(t, s, "game_events", "R"))
	}
	store.SetFinishFault(nil)

	if err := s.ResetFailedGame(ctx, "R", "v2"); err != nil {
		t.Fatal(err)
	}
	g, _ := s.R.GetGame(ctx, "R")
	if g.Status != "scheduled" || g.EngineVersion != "v2" || g.FailureReason != nil || g.EndedAt != nil ||
		g.StartedAt != nil || count(t, s, "game_events", "R") != 0 {
		t.Fatalf("reset game %+v", g)
	}
}

// Final states record each team's LOB; one written before that field
// existed is brought up to date by ReplaceLines (recompute-stats).
func TestFinalStateLOBAndRecompute(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	evts := startedGame(t, s, exhibition("G-LOB", away, home, 9))
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "G-LOB"}); err != nil {
		t.Fatal(err)
	}
	box, err := stats.FromEvents(evts)
	if err != nil {
		t.Fatal(err)
	}
	lob := func() store.FinalState {
		g, err := s.GameInfo(ctx, "G-LOB")
		if err != nil || g.Final == nil {
			t.Fatalf("%+v %v", g, err)
		}
		return *g.Final
	}
	if f := lob(); f.LOB.Away != box.Totals[0].LOB || f.LOB.Home != box.Totals[1].LOB || f.LOB.Away+f.LOB.Home == 0 {
		t.Fatalf("lob %+v, want %d/%d", f.LOB, box.Totals[0].LOB, box.Totals[1].LOB)
	}
	// As if finished before the field existed.
	if _, err := s.WriteDB().ExecContext(ctx, `UPDATE games SET final_state = json_remove(final_state, '$.lob') WHERE id = 'G-LOB'`); err != nil {
		t.Fatal(err)
	}
	if f := lob(); f.LOB.Away != 0 {
		t.Fatal("lob not removed")
	}
	changed, err := s.ReplaceLines(ctx, "G-LOB", false)
	if err != nil || !changed {
		t.Fatalf("changed %v, %v", changed, err)
	}
	if f := lob(); f.LOB.Away != box.Totals[0].LOB {
		t.Fatalf("after recompute: %+v", f.LOB)
	}
	if changed, _ := s.ReplaceLines(ctx, "G-LOB", false); changed {
		t.Fatal("a second recompute changed something")
	}
}
