package store_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/stats"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// miniSeason is 4 teams in 2 divisions with 6 final games of known scores
// (no events: the scores are set directly) and hand-written stat lines.
type miniSeason struct {
	s              *store.Store
	a1, a2, b1, b2 string // a1, a2 share a division; b1, b2 the other
	gl             gen.GeneratedLeague
}

func newMiniSeason(t *testing.T) miniSeason {
	t.Helper()
	s := newStore(t)
	gl := league(t, 4, 1, 2)
	save(t, s, gl)
	m := miniSeason{s: s, gl: gl}
	var a, b []string
	for _, team := range gl.Teams {
		if team.DivisionID == gl.Teams[0].DivisionID {
			a = append(a, string(team.ID))
		} else {
			b = append(b, string(team.ID))
		}
	}
	if len(a) != 2 || len(b) != 2 {
		t.Fatalf("divisions %v %v", a, b)
	}
	m.a1, m.a2, m.b1, m.b2 = a[0], a[1], b[0], b[1]
	return m
}

// finalGame stores a final season game with a score and no events.
func (m miniSeason) finalGame(t *testing.T, id string, day int64, away, home string, ar, hr int64) {
	t.Helper()
	ctx := context.Background()
	p := gameParams(id, away, home)
	p.GameDay = &day
	createGame(t, m.s, p)
	if err := m.s.MarkInProgress(ctx, id, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n, err := m.s.W.FinishGameRow(ctx, db.FinishGameRowParams{FinalState: ptr("{}"), AwayScore: &ar, HomeScore: &hr, Innings: ptr(int64(9)), ID: id}); err != nil || n != 1 {
		t.Fatalf("finish %s: %d %v", id, n, err)
	}
}

func (m miniSeason) player(team string, i int) string {
	for _, tm := range m.gl.Teams {
		if string(tm.ID) == team {
			return string(tm.Roster[i])
		}
	}
	panic(team)
}

func (m miniSeason) batting(t *testing.T, game, team, player string, order, pa, ab, h, d2b, hr, bb, hbp, sf int64) {
	t.Helper()
	if err := m.s.W.InsertBattingLine(context.Background(), db.InsertBattingLineParams{
		GameID: game, PlayerID: player, TeamID: team, BattingOrder: order, Position: "CF",
		Pa: pa, Ab: ab, H: h, D2b: d2b, Hr: hr, Bb: bb, Hbp: hbp, Sf: sf,
	}); err != nil {
		t.Fatal(err)
	}
}

func (m miniSeason) pitching(t *testing.T, game, team, player string, outs, h, er, bb, so int64, decision string) {
	t.Helper()
	if err := m.s.W.InsertPitchingLine(context.Background(), db.InsertPitchingLineParams{
		GameID: game, PlayerID: player, TeamID: team, Outs: outs, H: h, Er: er, Bb: bb, So: so, Decision: &decision,
	}); err != nil {
		t.Fatal(err)
	}
}

// The six games, in schedule order:
//
//	1  A1 3 @ A2 1     4  B2 6 @ A1 2
//	2  B1 2 @ B2 5     5  A1 1 @ B1 0
//	3  A2 4 @ B1 0     6  A2 3 @ B2 4
//
// A1 2-1 (W L W), A2 1-2 (L W L), B1 0-3, B2 3-0.
func (m miniSeason) play(t *testing.T) {
	t.Helper()
	m.finalGame(t, "M1", 1, m.a1, m.a2, 3, 1)
	m.finalGame(t, "M2", 2, m.b1, m.b2, 2, 5)
	m.finalGame(t, "M3", 3, m.a2, m.b1, 4, 0)
	m.finalGame(t, "M4", 4, m.b2, m.a1, 6, 2)
	m.finalGame(t, "M5", 5, m.a1, m.b1, 1, 0)
	m.finalGame(t, "M6", 6, m.a2, m.b2, 3, 4)
	if err := m.s.RecomputeStandings(context.Background(), season); err != nil {
		t.Fatal(err)
	}
}

func TestStandingsOfAMiniSeason(t *testing.T) {
	m := newMiniSeason(t)
	m.play(t)
	rows, err := m.s.SeasonStandings(context.Background(), season)
	if err != nil {
		t.Fatal(err)
	}
	got := dto.NewStandings(season, rows, dto.StandingsOptions{})
	if len(got.Leagues) != 1 || len(got.Leagues[0].Divisions) != 2 {
		t.Fatalf("standings %+v", got)
	}
	type row struct {
		team, pct, gb, streak string
		w, l, rs, ra          int
		last10                []string
	}
	want := map[string][]row{
		got.Leagues[0].Divisions[0].Name: {
			{m.a1, ".667", "-", "W1", 2, 1, 6, 7, []string{"W", "L", "W"}},
			{m.a2, ".333", "1", "L1", 1, 2, 8, 7, []string{"L", "W", "L"}},
		},
		got.Leagues[0].Divisions[1].Name: {
			{m.b2, "1.000", "-", "W3", 3, 0, 15, 7, []string{"W", "W", "W"}},
			{m.b1, ".000", "3", "L3", 0, 3, 2, 10, []string{"L", "L", "L"}},
		},
	}
	var w, l, rs, ra int
	for _, div := range got.Leagues[0].Divisions {
		exp := want[div.Name]
		if len(div.Teams) != len(exp) {
			t.Fatalf("%s: %d teams", div.Name, len(div.Teams))
		}
		for i, r := range div.Teams {
			e := exp[i]
			if r.Team.ID != e.team || r.Pct != e.pct || r.GB != e.gb || r.Streak != e.streak || r.W != e.w || r.L != e.l ||
				r.RS == nil || *r.RS != e.rs || *r.RA != e.ra || !reflect.DeepEqual(r.Last10, e.last10) {
				t.Errorf("%s #%d: got %+v, want %+v", div.Name, i+1, r, e)
			}
			w, l, rs, ra = w+r.W, l+r.L, rs+*r.RS, ra+*r.RA
		}
	}
	if w != 6 || l != 6 || rs != ra {
		t.Errorf("totals: %d W, %d L, %d RS, %d RA", w, l, rs, ra)
	}

	// The season's longest streaks (E18.1): A1 W L W, A2 L W L, B1 L L L,
	// B2 W W W.
	ctx := context.Background()
	streaks := map[string][2]int64{m.a1: {1, 1}, m.a2: {1, 1}, m.b1: {0, 3}, m.b2: {3, 0}}
	st, _ := m.s.R.ListSeasonStandings(ctx, season)
	for _, r := range st {
		if got := [2]int64{r.BestWinStreak, r.WorstLossStreak}; got != streaks[r.TeamID] {
			t.Errorf("%s: best win, worst loss streak %v, want %v", r.TeamID, got, streaks[r.TeamID])
		}
	}

	// v_season_team counts an extra-inning game by the season's ruleset:
	// game 6 (A2 3 @ B2 4) went 11 innings.
	for i, tl := range []db.InsertTeamLineParams{
		{GameID: "M6", TeamID: m.a2, Rs: 3, Ra: 4, Innings: 11},
		{GameID: "M6", TeamID: m.b2, Home: 1, Won: 1, Rs: 4, Ra: 3, Innings: 11},
		{GameID: "M5", TeamID: m.a1, Won: 1, Rs: 1, Ra: 0, Innings: 9},
	} {
		if err := m.s.W.InsertTeamLine(ctx, tl); err != nil {
			t.Fatal(i, err)
		}
	}
	extra := map[string]int64{}
	tr, err := m.s.ReadDB().QueryContext(ctx, `SELECT team_id, extra_inning_g FROM v_season_team WHERE season_id = ?`, season)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	for tr.Next() {
		var id string
		var n int64
		if err := tr.Scan(&id, &n); err != nil {
			t.Fatal(err)
		}
		extra[id] = n
	}
	if want := map[string]int64{m.a1: 0, m.a2: 1, m.b2: 1}; !reflect.DeepEqual(extra, want) {
		t.Errorf("extra-inning games %v, want %v", extra, want)
	}
}

// rates reads a player's rates from the views (NULL as nil).
func rates(t *testing.T, s *store.Store, view, player string, cols ...string) []*float64 {
	t.Helper()
	out := make([]*float64, len(cols))
	dest := make([]any, len(cols))
	for i := range cols {
		dest[i] = &out[i]
	}
	q := "SELECT "
	for i, c := range cols {
		if i > 0 {
			q += ", "
		}
		q += c
	}
	if err := s.ReadDB().QueryRow(q+" FROM "+view+" WHERE season_id = ? AND player_id = ?", season, player).Scan(dest...); err != nil {
		t.Fatal(err)
	}
	return out
}

func near(got *float64, want float64) bool { return got != nil && math.Abs(*got-want) < 0.0005 }

func TestSeasonTotalsAndRates(t *testing.T) {
	m := newMiniSeason(t)
	m.play(t)
	ctx := context.Background()
	p, q, x := m.player(m.a1, 0), m.player(m.a1, 1), m.player(m.a1, 8)
	// p over two games: 14 PA, 10 AB, 4 H (a double and a homer), 2 BB, 1 HBP, 1 SF.
	m.batting(t, "M1", m.a1, p, 1, 7, 5, 2, 1, 0, 1, 0, 1)
	m.batting(t, "M5", m.a1, p, 1, 7, 5, 2, 0, 1, 1, 1, 0)
	// q: one walk, no at-bats.
	m.batting(t, "M1", m.a1, q, 2, 1, 0, 0, 0, 0, 1, 0, 0)
	// x pitched two wins: 27 outs, 6 H, 3 ER, 3 BB, 9 SO.
	m.pitching(t, "M1", m.a1, x, 15, 4, 2, 2, 5, "W")
	m.pitching(t, "M5", m.a1, x, 12, 2, 1, 1, 4, "W")
	// Neither an exhibition nor a game still in progress counts.
	createGame(t, m.s, exhibition("EX", m.a1, m.b1, 1))
	m.batting(t, "EX", m.a1, p, 1, 5, 5, 5, 0, 5, 0, 0, 0)
	live := gameParams("LIVE", m.a1, m.b2)
	createGame(t, m.s, live)
	if err := m.s.MarkInProgress(ctx, "LIVE", time.Now()); err != nil {
		t.Fatal(err)
	}
	m.batting(t, "LIVE", m.a1, p, 1, 5, 5, 5, 0, 5, 0, 0, 0)
	if err := m.s.RecomputeSeasonTotals(ctx, season); err != nil {
		t.Fatal(err)
	}

	b, pt, err := m.s.PlayerSeasonLines(ctx, p, season)
	if err != nil || b == nil || pt != nil {
		t.Fatalf("lines %+v %+v (%v)", b, pt, err)
	}
	if want := (store.BattingTotals{G: 2, PA: 14, AB: 10, H: 4, D2B: 1, HR: 1, BB: 2, HBP: 1, SF: 1}); *b != want {
		t.Errorf("p's season: %+v, want %+v", *b, want)
	}
	// AVG 4/10, OBP 7/14, SLG 8/10, OPS 1.300.
	if r := rates(t, m.s, "v_season_batting", p, "avg", "obp", "slg", "ops"); !near(r[0], .400) || !near(r[1], .500) || !near(r[2], .800) || !near(r[3], 1.300) {
		t.Errorf("p's rates %v %v %v %v", *r[0], *r[1], *r[2], *r[3])
	}
	// No at-bats: AVG and SLG are NULL, OBP is 1.000.
	if r := rates(t, m.s, "v_season_batting", q, "avg", "slg", "obp"); r[0] != nil || r[1] != nil || !near(r[2], 1) {
		t.Errorf("q's rates %v %v %v", r[0], r[1], r[2])
	}
	// ERA 3.00, WHIP 1.00, K/9 9.0 over 9 innings.
	r := rates(t, m.s, "v_season_pitching", x, "era", "whip", "k9")
	var ip string
	if err := m.s.ReadDB().QueryRow("SELECT ip FROM v_season_pitching WHERE player_id = ?", x).Scan(&ip); err != nil {
		t.Fatal(err)
	}
	if !near(r[0], 3) || !near(r[1], 1) || !near(r[2], 9) || ip != "9.0" {
		t.Errorf("x's rates %v %v %v, ip %s", *r[0], *r[1], *r[2], ip)
	}
	if _, pt, _ := m.s.PlayerSeasonLines(ctx, x, season); pt == nil || pt.W != 2 || pt.L != 0 || pt.Outs != 27 {
		t.Errorf("x's season %+v", pt)
	}

	// Leaders: a rate stat ranks only qualified players (A1 has played 3
	// games: 9.3 PA, 9 outs); a counting stat ranks everyone.
	_, obp, err := m.s.Leaders(ctx, season, "obp", 10)
	if err != nil || len(obp) != 1 || obp[0].PlayerID != p {
		t.Errorf("obp leaders %+v (%v): q (1.000 in 1 PA) must not qualify", obp, err)
	}
	_, hrs, err := m.s.Leaders(ctx, season, "hr", 10)
	if err != nil || len(hrs) != 2 || hrs[0].PlayerID != p || hrs[0].Value != 1 || hrs[1].PlayerID != q {
		t.Errorf("hr leaders %+v (%v)", hrs, err)
	}
	if _, era, err := m.s.Leaders(ctx, season, "era", 10); err != nil || len(era) != 1 || era[0].PlayerID != x || era[0].Value != 3 {
		t.Errorf("era leaders %+v (%v)", era, err)
	}
	if _, k9, err := m.s.Leaders(ctx, season, "k9", 10); err != nil || len(k9) != 1 || k9[0].Value != 9 {
		t.Errorf("k9 leaders %+v (%v)", k9, err)
	}
	if _, _, err := m.s.Leaders(ctx, season, "saves", 10); !errors.Is(err, store.ErrUnknownStat) || !errors.Is(err, store.ErrBadArgument) {
		t.Errorf("unknown stat: %v", err)
	}
}

// A real season of 50 games: the totals FinishGame maintains game by game
// are exactly what a rebuild from the lines gives, and they add up.
func TestSeasonTotalsMatchARebuild(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 50 games")
	}
	s := newStore(t)
	gl := league(t, 6, 2, 1)
	save(t, s, gl)
	ctx := context.Background()
	logs := map[string][]events.Envelope{}
	for i := range 50 {
		away, home := gl.Teams[i%6].ID, gl.Teams[(i+1+i/6)%6].ID
		if away == home {
			home = gl.Teams[(i+2)%6].ID
		}
		id := fmt.Sprintf("S%02d", i)
		p := gameParams(id, string(away), string(home))
		p.Seed = int64(i + 1)
		evts := startedGame(t, s, p)
		if err := s.FinishGame(ctx, store.FinishGameInput{GameID: id, Events: evts}); err != nil {
			t.Fatal(err)
		}
		logs[id] = evts
	}
	// One more, mid-game: never counted.
	startedGame(t, s, gameParams("S99", string(gl.Teams[0].ID), string(gl.Teams[1].ID)))

	bat, err := s.R.ListSeasonBatting(ctx, season)
	if err != nil {
		t.Fatal(err)
	}
	pit, err := s.R.ListSeasonPitching(ctx, season)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecomputeSeasonTotals(ctx, season); err != nil {
		t.Fatal(err)
	}
	bat2, _ := s.R.ListSeasonBatting(ctx, season)
	pit2, _ := s.R.ListSeasonPitching(ctx, season)
	if !reflect.DeepEqual(bat, bat2) || !reflect.DeepEqual(pit, pit2) {
		t.Fatal("the incrementally maintained totals differ from a rebuild")
	}
	// Standings too, the streak columns (E18.1) included: these games
	// finished in schedule order.
	st, _ := s.R.ListSeasonStandings(ctx, season)
	if err := s.RecomputeStandings(ctx, season); err != nil {
		t.Fatal(err)
	}
	st2, _ := s.R.ListSeasonStandings(ctx, season)
	for i := range st {
		st[i].UpdatedAt, st2[i].UpdatedAt = "", ""
	}
	if !reflect.DeepEqual(st, st2) {
		t.Fatalf("the incrementally maintained standings differ from a rebuild:\n%+v\n%+v", st, st2)
	}
	checkAuditTotals(t, s, bat, pit, st, logs)
	if len(bat) != 54 || len(pit) != 6 {
		t.Errorf("%d batting rows, %d pitching rows; want 54 and 6", len(bat), len(pit))
	}

	// Invariants: wins = losses = final games, runs scored = runs allowed,
	// and each player's season hits are the sum of his lines.
	var w, l, rs, ra int64
	rows, _ := s.R.ListSeasonStandings(ctx, season)
	for _, r := range rows {
		w, l, rs, ra = w+r.W, l+r.L, rs+r.Rs, ra+r.Ra
	}
	if w != 50 || l != 50 || rs != ra {
		t.Errorf("standings: %d W, %d L, %d RS, %d RA", w, l, rs, ra)
	}
	var wins, games int64
	for _, p := range pit {
		wins, games = wins+p.W, games+p.G
	}
	if wins != 50 || games != 100 {
		t.Errorf("pitching: %d wins over %d pitcher games", wins, games)
	}
	for _, b := range bat {
		var h int64
		if err := s.ReadDB().QueryRow(`SELECT COALESCE(sum(bl.h), 0) FROM batting_lines bl JOIN games g ON g.id = bl.game_id
WHERE g.status = 'final' AND bl.player_id = ?`, b.PlayerID).Scan(&h); err != nil {
			t.Fatal(err)
		}
		if h != b.H {
			t.Errorf("%s: season H %d, lines %d", b.PlayerID, b.H, h)
		}
	}
}

// A failure anywhere in FinishGame leaves the summary tables as they were.
func TestFinishGameFailureLeavesTotalsUnchanged(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	evts := startedGame(t, s, gameParams("T1", away, home))
	t.Cleanup(func() { store.SetFinishFault(nil) })
	boom := errors.New("injected at totals")
	store.SetFinishFault(func(step string) error {
		if step == "totals" {
			return boom
		}
		return nil
	})
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "T1", Events: evts}); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	if bat, _ := s.R.ListSeasonBatting(ctx, season); len(bat) != 0 {
		t.Fatalf("%d season batting rows after a failed finish", len(bat))
	}
	store.SetFinishFault(nil)
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: "T1", Events: evts}); err != nil {
		t.Fatal(err)
	}
	// After a successful finish the game is in the totals at once.
	bat, _ := s.R.ListSeasonBatting(ctx, season)
	pit, _ := s.R.ListSeasonPitching(ctx, season)
	if len(bat) != 18 || len(pit) != 2 || bat[0].G != 1 {
		t.Errorf("%d batting, %d pitching rows after the game", len(bat), len(pit))
	}
}

func TestSeasonGameDays(t *testing.T) {
	m := newMiniSeason(t)
	ctx := context.Background()
	if cur, total, err := m.s.SeasonGameDays(ctx, season, "2026-04-01T00:00:00Z"); err != nil || cur != 0 || total != 0 {
		t.Errorf("no games: %d of %d (%v)", cur, total, err)
	}
	m.play(t) // six game-days, all at 2026-04-01T19:05:00Z
	for now, want := range map[string]int{"2026-04-01T00:00:00Z": 1, "2026-04-02T00:00:00Z": 6} {
		if cur, total, err := m.s.SeasonGameDays(ctx, season, now); err != nil || cur != want || total != 6 {
			t.Errorf("at %s: %d of %d (%v), want %d of 6", now, cur, total, err, want)
		}
	}
}

// checkAuditTotals checks the Audit's counters (E18.1) after a season of
// real games: the new totals aren't all zero, StoredBoxScore equals
// FromEvents, the streaks match the results, and v_season_team equals a
// brute-force count from the event logs.
func checkAuditTotals(t *testing.T, s *store.Store, bat []db.SeasonBatting, pit []db.SeasonPitching, st []db.Standing,
	logs map[string][]events.Envelope) {
	t.Helper()
	ctx := context.Background()
	var seen, fouls, longest, lob int64
	for _, b := range bat {
		seen, fouls, lob = seen+b.PitchesSeen, fouls+b.Fouls, lob+b.Lob
		longest = max(longest, b.HrLongFt)
	}
	var pitches int64
	for _, p := range pit {
		pitches += p.Pitches
	}
	if seen != pitches || fouls == 0 || longest < 300 || lob == 0 {
		t.Errorf("season batting: %d pitches seen (%d thrown), %d fouls, longest HR %d ft, %d LOB", seen, pitches, fouls, longest, lob)
	}

	type team struct{ g, w, oneRunW, oneRunG, comebackW, walkOffL, extra, worstLoss, dps int64 }
	want := map[string]*team{}
	results := map[string][]bool{} // in schedule order (the game IDs sort that way)
	for _, id := range slices.Sorted(maps.Keys(logs)) {
		evts := logs[id]
		box, err := stats.FromEvents(evts)
		if err != nil {
			t.Fatal(err)
		}
		g, err := s.GameInfo(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := s.StoredBoxScore(ctx, g)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(stored, box) {
			t.Errorf("%s: StoredBoxScore differs from FromEvents:\n%+v\n%+v", id, stored, box)
		}

		end := evts[len(evts)-1].Payload.(events.GameEnd)
		score := [2]int{end.Away, end.Home}
		var trailBy [2]int
		for _, ev := range evts {
			sc := ev.State.Score
			trailBy[0], trailBy[1] = max(trailBy[0], sc.Home-sc.Away), max(trailBy[1], sc.Away-sc.Home)
		}
		for side, tid := range []string{g.Away.ID, g.Home.ID} {
			x := want[tid]
			if x == nil {
				x = &team{}
				want[tid] = x
			}
			won := score[side] > score[1-side]
			x.g++
			results[tid] = append(results[tid], won)
			margin := int64(score[side] - score[1-side])
			if won {
				x.w++
			} else {
				x.worstLoss = max(x.worstLoss, -margin)
			}
			if margin == 1 || margin == -1 {
				x.oneRunG++
				if won {
					x.oneRunW++
				}
			}
			if won && trailBy[side] >= 3 {
				x.comebackW++
			}
			if end.WalkOff && side == 0 {
				x.walkOffL++
			}
			if end.Innings > engine.DefaultRules().Innings {
				x.extra++
			}
		}
		for _, ev := range evts {
			if o, ok := ev.Payload.(events.Out); ok && o.OutsOnPlay >= 2 {
				fld := g.Home.ID
				if ev.SimTime.Half == events.Bottom {
					fld = g.Away.ID
				}
				want[fld].dps++
			}
		}
	}

	var sum team
	for _, x := range want {
		sum.oneRunG, sum.walkOffL, sum.worstLoss, sum.dps, sum.comebackW = sum.oneRunG+x.oneRunG, sum.walkOffL+x.walkOffL,
			sum.worstLoss+x.worstLoss, sum.dps+x.dps, sum.comebackW+x.comebackW
	}
	t.Logf("brute force over %d games: %+v", len(logs), sum)
	if sum.oneRunG == 0 || sum.walkOffL == 0 || sum.worstLoss == 0 || sum.dps == 0 {
		t.Errorf("a vacuous comparison: %+v", sum)
	}

	rows, err := s.ReadDB().QueryContext(ctx, `SELECT team_id, g, w, one_run_w, one_run_g, comeback_w, walk_off_l,
	extra_inning_g, worst_loss_margin, dp_turned FROM v_season_team WHERE season_id = ? ORDER BY team_id`, season)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id string
		var got team
		if err := rows.Scan(&id, &got.g, &got.w, &got.oneRunW, &got.oneRunG, &got.comebackW, &got.walkOffL, &got.extra,
			&got.worstLoss, &got.dps); err != nil {
			t.Fatal(err)
		}
		n++
		if want[id] == nil || got != *want[id] {
			t.Errorf("v_season_team %s: got %+v, want %+v", id, got, want[id])
		}
	}
	if err := rows.Err(); err != nil || n != len(want) {
		t.Fatalf("%d v_season_team rows, want %d (%v)", n, len(want), err)
	}

	for _, r := range st {
		var best, worst, run int64
		for _, won := range results[r.TeamID] {
			switch {
			case won && run > 0:
				run++
			case won:
				run = 1
			case run < 0:
				run--
			default:
				run = -1
			}
			best, worst = max(best, run), max(worst, -run)
		}
		if r.BestWinStreak != best || r.WorstLossStreak != worst {
			t.Errorf("%s: streaks %d/%d, want %d/%d", r.TeamID, r.BestWinStreak, r.WorstLossStreak, best, worst)
		}
	}
}

// Migration 00012 (E18.1) backfills season_batting's sh and lob from the
// lines of a season played before it. Simulated by migrating down past it
// (which drops the columns) and up again.
func TestAuditMigrationBackfillsShAndLOB(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	for i := range 3 {
		id := fmt.Sprintf("B%d", i)
		p := gameParams(id, away, home)
		p.Seed = int64(i + 11)
		evts := startedGame(t, s, p)
		if err := s.FinishGame(ctx, store.FinishGameInput{GameID: id, Events: evts}); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.R.ListSeasonBatting(ctx, season)
	if err != nil {
		t.Fatal(err)
	}
	var lob int64
	for _, b := range before {
		lob += b.Lob
	}
	if lob == 0 {
		t.Fatal("no LOB in three games: a vacuous test")
	}

	p, err := s.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 11); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	after, err := s.R.ListSeasonBatting(ctx, season)
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range before {
		a := after[i]
		if a.Sh != b.Sh || a.Lob != b.Lob || a.H != b.H {
			t.Errorf("%s: sh %d lob %d h %d after the migration, want %d %d %d", b.PlayerID, a.Sh, a.Lob, a.H, b.Sh, b.Lob, b.H)
		}
	}
}
