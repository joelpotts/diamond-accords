package store_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
)

// OffseasonStats (E18.3) against sums taken straight from the per-game
// line tables and the games, over a 4-team season of real games. An
// exhibition and an unfinished season game between the same teams must
// not count.
func TestOffseasonStats(t *testing.T) {
	s := newStore(t)
	gl := league(t, 4, 1, 2)
	save(t, s, gl)
	ctx := context.Background()
	n := 40 // E24.3: 24 games no longer held a walk-off loss
	if testing.Short() {
		n = 8
	}
	for i := range n {
		away, home := string(gl.Teams[i%4].ID), string(gl.Teams[(i+1+i/4)%4].ID)
		if away == home {
			home = string(gl.Teams[(i+2)%4].ID)
		}
		id := fmt.Sprintf("S%02d", i)
		p := gameParams(id, away, home)
		p.Seed = int64(300 + i)
		evts := startedGame(t, s, p)
		if err := s.FinishGame(ctx, store.FinishGameInput{GameID: id, Events: evts}); err != nil {
			t.Fatal(err)
		}
	}
	ex := exhibition("EX", string(gl.Teams[0].ID), string(gl.Teams[1].ID), 5)
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "EX", Events: startedGame(t, s, ex)}); err != nil {
		t.Fatal(err)
	}
	startedGame(t, s, gameParams("S99", string(gl.Teams[2].ID), string(gl.Teams[3].ID))) // never finished

	got, err := s.OffseasonStats(ctx, season)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Teams) != 4 || len(got.Players) != 36 {
		t.Fatalf("%d teams, %d players", len(got.Teams), len(got.Players))
	}

	// By hand, from the lines of the final season games.
	sum := func(q string, args ...any) map[string]int {
		rows, err := s.ReadDB().QueryContext(ctx, q, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]int{}
		for rows.Next() {
			var k string
			var v int
			if err := rows.Scan(&k, &v); err != nil {
				t.Fatal(err)
			}
			out[k] = v
		}
		return out
	}
	final := `JOIN games g ON g.id = x.game_id WHERE g.season_id = ? AND g.status = 'final'`
	teamHR := sum(`SELECT x.team_id, sum(x.hr) FROM batting_lines x `+final+` GROUP BY x.team_id`, season)
	teamFouls := sum(`SELECT x.team_id, sum(x.fouls) FROM batting_lines x `+final+` GROUP BY x.team_id`, season)
	teamErrors := sum(`SELECT x.team_id, sum(x.e) FROM fielding_lines x `+final+` GROUP BY x.team_id`, season)
	teamDP := sum(`SELECT x.team_id, sum(x.dp_turned) FROM team_lines x `+final+` GROUP BY x.team_id`, season)
	walkOffs := sum(`SELECT x.team_id, sum(x.walk_off_loss) FROM team_lines x `+final+` GROUP BY x.team_id`, season)
	playerLOB := sum(`SELECT x.player_id, sum(x.lob) FROM batting_lines x `+final+` GROUP BY x.player_id`, season)
	playerLong := sum(`SELECT x.player_id, max(x.hr_long_ft) FROM batting_lines x `+final+` GROUP BY x.player_id`, season)
	playerErrors := sum(`SELECT x.player_id, sum(x.e) FROM fielding_lines x `+final+` GROUP BY x.player_id`, season)
	playerChances := sum(`SELECT x.player_id, sum(x.po + x.a) FROM fielding_lines x `+final+` GROUP BY x.player_id`, season)

	// The longest win streak, from the games in schedule order (IDs here).
	rows, err := s.ReadDB().QueryContext(ctx, `SELECT away_team_id, home_team_id, away_score, home_score FROM games
WHERE season_id = ? AND status = 'final' ORDER BY id`, season)
	if err != nil {
		t.Fatal(err)
	}
	run, best := map[string]int{}, map[string]int{}
	for rows.Next() {
		var a, h string
		var as, hs int
		if err := rows.Scan(&a, &h, &as, &hs); err != nil {
			t.Fatal(err)
		}
		for _, x := range []struct {
			team string
			won  bool
		}{{a, as > hs}, {h, hs > as}} {
			if x.won {
				run[x.team]++
			} else {
				run[x.team] = 0
			}
			best[x.team] = max(best[x.team], run[x.team])
		}
	}
	rows.Close()

	var anyDP, anyWalkOff, anyLong, anyFoul, anyChances int
	for _, tm := range got.Teams {
		id := string(tm.TeamID)
		w := struct{ hr, errs, dp, walkOff, streak, fouls int }{teamHR[id], teamErrors[id], teamDP[id], walkOffs[id], best[id], teamFouls[id]}
		g := struct{ hr, errs, dp, walkOff, streak, fouls int }{tm.HR, tm.Errors, tm.DPTurned, tm.WalkOffLosses, tm.BestWinStreak, tm.Fouls}
		if g != w {
			t.Errorf("team %s: got %+v, want %+v", id, g, w)
		}
		anyDP, anyWalkOff, anyFoul = anyDP+tm.DPTurned, anyWalkOff+tm.WalkOffLosses, anyFoul+tm.Fouls
	}
	for _, p := range got.Players {
		id := string(p.PlayerID)
		if p.LOB != playerLOB[id] || p.HRLongFt != playerLong[id] || p.Errors != playerErrors[id] {
			t.Errorf("player %s: lob %d long %d errors %d, want %d %d %d", id, p.LOB, p.HRLongFt, p.Errors,
				playerLOB[id], playerLong[id], playerErrors[id])
		}
		if p.Chances != playerChances[id] { // E19.3
			t.Errorf("player %s: chances %d, want %d", id, p.Chances, playerChances[id])
		}
		anyLong, anyChances = max(anyLong, p.HRLongFt), anyChances+p.Chances
	}
	if anyDP == 0 || anyFoul == 0 || anyLong == 0 || anyChances == 0 || !testing.Short() && anyWalkOff == 0 {
		t.Errorf("a vacuous comparison: %d DPs, %d fouls, longest HR %d, %d walk-off losses", anyDP, anyFoul, anyLong, anyWalkOff)
	}

	// Rankable: every metric reads without panicking, and ranks come out 1..4.
	pool, err := offseason.LoadCategories(os.DirFS("../../content/categories"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range pool.IDs() {
		c, _ := pool.Get(id)
		for i, r := range offseason.Rank(c, got, 1) {
			if r.Rank != i+1 || got.Team(r.TeamID) == nil || c.Scope == offseason.ScopePlayer && got.Player(r.PlayerID) == nil {
				t.Fatalf("%s: %+v", id, r)
			}
		}
	}
	if got.Player(domain.PlayerID("nobody")) != nil {
		t.Error("found nobody")
	}
}

// Games finished before E18.1, without team lines, stop the Audit's read
// until they're recomputed.
func TestOffseasonStatsNeedsTeamLines(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	evts := startedGame(t, s, gameParams("S1", away, home))
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "S1", Events: evts}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteDB().ExecContext(ctx, `DELETE FROM team_lines`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OffseasonStats(ctx, season); err == nil {
		t.Fatal("no error without team lines")
	}
	if _, err := s.ReplaceLines(ctx, "S1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OffseasonStats(ctx, season); err != nil {
		t.Fatal(err)
	}
}
