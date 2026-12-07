package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/api/dto/admin"
	"baseball-sim/internal/config"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/offseason/weekend"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

const adminToken = "league-test-token"

// leagueEnv is a league of four teams in the storetest season with a few
// final games: game days 1 and 2, on the 5th and 6th of June.
type leagueEnv struct {
	st    *store.Store
	teams []string
	h     http.Handler
	games []string
	// revealer is set by audit (offseason_test.go), for the Reveal.
	revealer *weekend.Revealer
}

func newLeagueEnv(t *testing.T) *leagueEnv {
	t.Helper()
	st := storetest.New(t)
	e := &leagueEnv{st: st, teams: storetest.League(t, st, 4)}
	ctx := context.Background()
	// The season is a running one with a config that has a public part and a secret.
	if _, err := st.WriteDB().ExecContext(ctx, `UPDATE seasons SET status = 'running', starts_at = '2026-06-05T00:00:00Z',
config = '{"teams": 4, "gamesPerTeam": 6, "slotLength": 30, "ruleset": {"dh": false}, "seed": 987654321, "events": {"flavor": {"enabled": true}}}' WHERE id = ?`, storetest.Season); err != nil {
		t.Fatal(err)
	}
	pairs := [][2]int{{0, 1}, {2, 3}, {0, 2}, {1, 3}}
	for i, p := range pairs {
		day := 1 + i/2
		id := fmt.Sprintf("2026-S1-G%04d", i+1)
		at := time.Date(2026, 6, 4+day, 12, 0, i%2, 0, time.UTC).Format(time.RFC3339)
		e.seasonGame(t, id, e.teams[p[0]], e.teams[p[1]], uint64(100+i), int64(day), at)
		e.games = append(e.games, id)
	}
	// And one still scheduled, and an exhibition that must never show.
	sched := time.Date(2026, 6, 7, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	season, day := storetest.Season, int64(3)
	if err := st.W.CreateGame(ctx, db.CreateGameParams{ID: "2026-S1-G0005", SeasonID: &season, Kind: "season", GameDay: &day,
		AwayTeamID: e.teams[0], HomeTeamID: e.teams[3], ScheduledAt: &sched, Seed: 1, EngineVersion: "test",
		SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}"}); err != nil {
		t.Fatal(err)
	}
	storetest.FinishedGame(t, st, "EX-LEAGUE", e.teams[0], e.teams[1], 9)
	e.h = New(Deps{Logger: discardLogger(), Teams: st, League: st, Config: config.Config{AdminToken: adminToken}})
	return e
}

// seasonGame plays and finishes a season game.
func (e *leagueEnv) seasonGame(t *testing.T, id, away, home string, seed uint64, day int64, at string) {
	t.Helper()
	ctx := context.Background()
	season := storetest.Season
	if err := e.st.W.CreateGame(ctx, db.CreateGameParams{ID: id, SeasonID: &season, Kind: "season", GameDay: &day,
		AwayTeamID: away, HomeTeamID: home, ScheduledAt: &at, Seed: int64(seed), EngineVersion: "test",
		SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}"}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkInProgress(ctx, id, time.Now()); err != nil {
		t.Fatal(err)
	}
	evs := runGame(t, e.st, id, away, home, seed)
	w := store.NewEventWriter(e.st, id, store.WriterOptions{FlushEvery: 1 << 20})
	for _, ev := range evs {
		if err := w.Append(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.st.FinishGame(ctx, store.FinishGameInput{GameID: id, Writer: w}); err != nil {
		t.Fatal(err)
	}
}

func (e *leagueEnv) get(path string) *httptest.ResponseRecorder {
	return httpGet(e.h, path)
}

func getJSON[T any](t *testing.T, e *leagueEnv, path string) T {
	t.Helper()
	return decode[T](t, e.get(path))
}

// raw is a response as untyped JSON, to check its exact key set.
func raw(t *testing.T, e *leagueEnv, path string) map[string]any {
	t.Helper()
	return getJSON[map[string]any](t, e, path)
}

func keys(m map[string]any) string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	return strings.Join(sortedStrings(ks), ",")
}

func sortedStrings(s []string) []string {
	out := append([]string(nil), s...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string }
	}
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Error.Code != code {
		t.Fatalf("status %d body %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}

func TestLeagueTeams(t *testing.T) {
	e := newLeagueEnv(t)
	got := getJSON[teamsResponse](t, e, "/api/v1/teams")
	played := 0
	for _, tm := range got.Teams {
		if tm.Record != nil {
			played++
			if tm.Record.W+tm.Record.L != 2 {
				t.Errorf("%s: record %+v after two games", tm.ID, tm.Record)
			}
		}
	}
	if played != 4 {
		t.Errorf("%d teams with a record, want 4", played)
	}
	d := getJSON[dto.TeamDetail](t, e, "/api/v1/teams/"+e.teams[0])
	if d.ID != e.teams[0] || d.Park == "" || d.Season != storetest.Season || len(d.Lineup) != 9 || d.PitcherID == "" || d.Record == nil {
		t.Fatalf("team detail %+v", d.TeamSummary)
	}
	for i, l := range d.Lineup {
		if l.Slot != i+1 || l.Player.ID == "" || l.Player.Ratings.Overall == 0 || len(l.Player.Positions) == 0 {
			t.Fatalf("lineup entry %d: %+v", i, l)
		}
	}
	if d.Stats.Games != 2 || d.Stats.Batting.PA == 0 || d.Stats.Pitching.IP == "" || d.Stats.RS+d.Stats.RA == 0 {
		t.Errorf("team stats %+v", d.Stats)
	}
	// E12.4: names, the place in the division, and each player's season lines.
	if d.LeagueName == "" || d.DivisionRank < 1 || d.DivisionRank > 4 { // one unnamed division here
		t.Errorf("team names and rank: %q %q %d", d.LeagueName, d.DivisionName, d.DivisionRank)
	}
	pitchers := 0
	for _, l := range d.Lineup {
		if l.Batting == nil || l.Batting.G != 2 {
			t.Errorf("%s: season batting %+v", l.Player.ID, l.Batting)
		}
		if l.Abilities == nil {
			t.Errorf("%s: abilities missing (want [] for none)", l.Player.ID)
		}
		if (l.Position == "P") != (len(l.Pitches) > 0) {
			t.Errorf("%s (%s): %d pitches, want a repertoire on the pitcher only", l.Player.ID, l.Position, len(l.Pitches))
		}
		if l.Pitching != nil {
			pitchers++
			if l.Position != "P" || l.Player.ID != d.PitcherID || l.Pitching.G != 2 {
				t.Errorf("pitching line on %s (%s)", l.Player.ID, l.Position)
			}
		}
	}
	if pitchers != 1 {
		t.Errorf("%d pitching lines, want the pitcher's", pitchers)
	}
	errCode(t, e.get("/api/v1/teams/nope"), 404, "not_found")
	errCode(t, e.get("/api/v1/teams/"+e.teams[0]+"?season=nope"), 404, "not_found")
}

func TestLeaguePlayers(t *testing.T) {
	e := newLeagueEnv(t)
	all := getJSON[dto.Page[dto.PlayerSummary]](t, e, "/api/v1/players?limit=200")
	if all.Total != 36 || len(all.Items) != 36 {
		t.Fatalf("total %d, %d items", all.Total, len(all.Items))
	}
	team := getJSON[dto.Page[dto.PlayerSummary]](t, e, "/api/v1/players?team="+e.teams[1])
	if team.Total != 9 {
		t.Errorf("team filter: %d", team.Total)
	}
	for _, p := range team.Items {
		if p.Team == nil || p.Team.ID != e.teams[1] {
			t.Errorf("player %s on %+v", p.ID, p.Team)
		}
	}
	// A page of a filtered, sorted list: SS by overall, best first.
	full := getJSON[dto.Page[dto.PlayerSummary]](t, e, "/api/v1/players?position=SS&sort=-overall&limit=200")
	page := getJSON[dto.Page[dto.PlayerSummary]](t, e, "/api/v1/players?position=SS&sort=-overall&limit=2&offset=1")
	if page.Total != full.Total || page.Total == 0 || len(page.Items) != min(2, full.Total-1) || page.Offset != 1 || page.Limit != 2 {
		t.Fatalf("page %+v of %d", page, full.Total)
	}
	for i, p := range page.Items {
		if p.ID != full.Items[i+1].ID {
			t.Errorf("page item %d is %s, want %s", i, p.ID, full.Items[i+1].ID)
		}
		if i > 0 && p.Ratings.Overall > page.Items[i-1].Ratings.Overall {
			t.Error("not sorted best first")
		}
		if !hasString(p.Positions, "SS") {
			t.Errorf("%s: positions %v", p.ID, p.Positions)
		}
	}
	byName := getJSON[dto.Page[dto.PlayerSummary]](t, e, "/api/v1/players?sort=name&limit=200")
	for i := 1; i < len(byName.Items); i++ {
		if byName.Items[i].LastName < byName.Items[i-1].LastName {
			t.Fatal("not sorted by name")
		}
	}
	for _, bad := range []string{"limit=0", "limit=x", "offset=-1", "sort=attrs", "sort=-eye"} {
		errCode(t, e.get("/api/v1/players?"+bad), 400, "bad_request")
	}
	if huge := getJSON[dto.Page[dto.PlayerSummary]](t, e, "/api/v1/players?limit=9999"); huge.Limit != 200 {
		t.Errorf("limit clamped to %d", huge.Limit)
	}
}

func hasString(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func TestLeaguePlayerDetail(t *testing.T) {
	e := newLeagueEnv(t)
	team := getJSON[dto.TeamDetail](t, e, "/api/v1/teams/"+e.teams[0])
	pitcher := team.PitcherID
	d := getJSON[dto.PlayerDetail](t, e, "/api/v1/players/"+pitcher)
	if d.ID != pitcher || d.Team == nil || d.Ratings.Pitching == 0 || len(d.Pitches) == 0 {
		t.Fatalf("pitcher %+v", d.PlayerSummary)
	}
	if d.Season.ID != storetest.Season || d.Season.Pitching == nil || d.Season.Batting == nil || d.Season.Pitching.G != 2 {
		t.Fatalf("season %+v", d.Season)
	}
	if d.GameLog.Total != 2 || len(d.GameLog.Items) != 2 {
		t.Fatalf("game log %+v", d.GameLog)
	}
	for _, r := range d.GameLog.Items {
		if r.Opponent == "" || r.Pitching == nil || r.Batting == nil {
			t.Errorf("log row %+v", r)
		}
	}
	// A page of the log.
	one := getJSON[dto.PlayerDetail](t, e, "/api/v1/players/"+pitcher+"?gameLogLimit=1&gameLogOffset=1")
	if len(one.GameLog.Items) != 1 || one.GameLog.Items[0].GameID != d.GameLog.Items[1].GameID || one.GameLog.Total != 2 {
		t.Errorf("log page %+v", one.GameLog)
	}
	// The Live Game cards' season line.
	if d.Season.ERA == nil || d.Season.AVG == nil && d.Season.Batting.AB > 0 {
		t.Errorf("season line %+v", d.Season)
	}
	// A position player has a batting line and no pitching.
	var fielder string
	for _, l := range team.Lineup {
		if l.Position != "P" {
			fielder = l.Player.ID
			break
		}
	}
	f := getJSON[dto.PlayerDetail](t, e, "/api/v1/players/"+fielder)
	if f.Season.Batting == nil || f.Season.Pitching != nil || len(f.Pitches) != 0 {
		t.Errorf("fielder %+v", f.Season)
	}
	errCode(t, e.get("/api/v1/players/nope"), 404, "not_found")
}

func TestLeagueSeasons(t *testing.T) {
	e := newLeagueEnv(t)
	list := getJSON[struct{ Seasons []dto.SeasonDTO }](t, e, "/api/v1/seasons")
	if len(list.Seasons) != 1 || list.Seasons[0].ID != storetest.Season || list.Seasons[0].Status != "running" {
		t.Fatalf("seasons %+v", list)
	}
	s := getJSON[dto.SeasonDTO](t, e, "/api/v1/seasons/"+storetest.Season)
	var cfg map[string]any
	if err := json.Unmarshal(s.Config, &cfg); err != nil {
		t.Fatal(err)
	}
	if keys(cfg) != "gamesPerTeam,ruleset,slotLength,teams" {
		t.Errorf("public config keys %s", keys(cfg))
	}
	if strings.Contains(e.get("/api/v1/seasons/"+storetest.Season).Body.String(), "987654321") {
		t.Error("the season seed is public")
	}
	// The detail adds the game-days: the last game is on day 3, which is
	// in the past, so "now" is in day 3.
	d := getJSON[dto.SeasonDetail](t, e, "/api/v1/seasons/"+storetest.Season)
	if d.GameDays != 3 || d.CurrentGameDay != 3 || d.ID != storetest.Season {
		t.Errorf("season detail %+v", d)
	}
	errCode(t, e.get("/api/v1/seasons/nope"), 404, "not_found")
}

// The exact keys of a season: "number" only on a numbered (persistent
// league) season, E16.3. The link to the previous season stays internal.
func TestSeasonResponseKeys(t *testing.T) {
	e := newLeagueEnv(t)
	ctx := context.Background()
	n := int64(1)
	if err := e.st.W.CreateNumberedSeason(ctx, db.CreateNumberedSeasonParams{ID: "S1", Name: "Season 1", Config: "{}", Number: &n}); err != nil {
		t.Fatal(err)
	}
	seasons := raw(t, e, "/api/v1/seasons")["seasons"].([]any)
	byID := map[string]map[string]any{}
	for _, s := range seasons {
		m := s.(map[string]any)
		byID[m["id"].(string)] = m
	}
	plain, numbered := byID[storetest.Season], byID["S1"]
	delete(plain, "endsAt") // only a season with an end
	if got := keys(plain); got != "config,id,name,startsAt,statsSealed,status" {
		t.Errorf("season keys %s", got)
	}
	if got := keys(numbered); got != "config,id,name,number,statsSealed,status" || numbered["number"] != 1.0 {
		t.Errorf("numbered season %v", numbered)
	}
	if got := raw(t, e, "/api/v1/seasons/S1"); got["number"] != 1.0 || got["previousSeasonId"] != nil {
		t.Errorf("season detail %v", got)
	}
}

func TestLeagueSchedule(t *testing.T) {
	e := newLeagueEnv(t)
	base := "/api/v1/seasons/" + storetest.Season + "/schedule"
	all := getJSON[dto.Page[dto.ScheduleGame]](t, e, base)
	if all.Total != 5 || len(all.Items) != 5 {
		t.Fatalf("%d games (exhibitions never show)", all.Total)
	}
	for i := 1; i < len(all.Items); i++ {
		if *all.Items[i].ScheduledAt < *all.Items[i-1].ScheduledAt {
			t.Error("not in scheduled order")
		}
	}
	if g := all.Items[0]; g.Status != "final" || g.AwayScore == nil || g.Away.Abbrev == "" || g.Home.ID == "" {
		t.Errorf("first game %+v", g)
	}
	if g := all.Items[4]; g.Status != "scheduled" || g.AwayScore != nil {
		t.Errorf("scheduled game %+v", g)
	}
	mine := getJSON[dto.Page[dto.ScheduleGame]](t, e, base+"?team="+e.teams[0])
	if mine.Total != 3 {
		t.Errorf("team filter: %d", mine.Total)
	}
	for _, g := range mine.Items {
		if g.Away.ID != e.teams[0] && g.Home.ID != e.teams[0] {
			t.Errorf("game %s isn't theirs", g.GameID)
		}
	}
	day := getJSON[dto.Page[dto.ScheduleGame]](t, e, base+"?gameDay=2")
	if day.Total != 2 {
		t.Errorf("gameDay=2: %d", day.Total)
	}
	if date := getJSON[dto.Page[dto.ScheduleGame]](t, e, base+"?date=2026-06-05"); date.Total != 2 {
		t.Errorf("date 06-05: %d, want game day 1's two games", date.Total)
	}
	if date := getJSON[dto.Page[dto.ScheduleGame]](t, e, base+"?date=2026-06-07"); date.Total != 1 || date.Items[0].Status != "scheduled" {
		t.Errorf("date 06-07: %+v", date)
	}
	page := getJSON[dto.Page[dto.ScheduleGame]](t, e, base+"?limit=2&offset=4")
	if len(page.Items) != 1 || page.Total != 5 {
		t.Errorf("page %+v", page)
	}
	for _, bad := range []string{"date=June", "date=2026-13-01", "gameDay=0", "gameDay=x", "limit=0"} {
		errCode(t, e.get(base+"?"+bad), 400, "bad_request")
	}
	errCode(t, e.get("/api/v1/seasons/nope/schedule"), 404, "not_found")
}

func TestLeagueStandings(t *testing.T) {
	e := newLeagueEnv(t)
	s := getJSON[dto.Standings](t, e, "/api/v1/seasons/"+storetest.Season+"/standings")
	if len(s.Leagues) != 1 || len(s.Leagues[0].Divisions) != 1 || len(s.Leagues[0].Divisions[0].Teams) != 4 {
		t.Fatalf("standings %+v", s)
	}
	rows := s.Leagues[0].Divisions[0].Teams
	if rows[0].GB != "-" {
		t.Errorf("the leader is %s games behind", rows[0].GB)
	}
	wins, losses := 0, 0
	for i, r := range rows {
		wins, losses = wins+r.W, losses+r.L
		if r.W+r.L != 2 || r.RS == nil || *r.Diff != *r.RS-*r.RA || len(r.Last10) != 2 || r.Streak == "" || r.Pct == "" {
			t.Errorf("row %+v", r)
		}
		if i > 0 && r.W > rows[i-1].W {
			t.Error("not best first")
		}
	}
	if wins != 4 || losses != 4 {
		t.Errorf("%d wins and %d losses in four games", wins, losses)
	}
	// The same numbers as the stored rows.
	stored, err := e.st.R.ListSeasonStandings(context.Background(), storetest.Season)
	if err != nil || len(stored) != 4 {
		t.Fatal(err)
	}
	for _, sr := range stored {
		for _, r := range rows {
			if r.Team.ID == sr.TeamID && (int64(r.W) != sr.W || int64(r.L) != sr.L || int64(*r.RS) != sr.Rs || int64(*r.RA) != sr.Ra) {
				t.Errorf("%s: %+v vs the stored %+v", r.Team.ID, r, sr)
			}
		}
	}
	if pct := dtoPct(t); pct != ".667" {
		t.Errorf("pct %q", pct)
	}
	errCode(t, e.get("/api/v1/seasons/nope/standings"), 404, "not_found")
}

func dtoPct(t *testing.T) string {
	t.Helper()
	s := dto.NewStandings("s", []store.StandingRow{{Team: store.TeamSummary{TeamRef: store.TeamRef{ID: "a"}}, LeagueName: "L", DivisionName: "D", W: 2, L: 1, HasRecord: true}}, dto.StandingsOptions{})
	return s.Leagues[0].Divisions[0].Teams[0].Pct
}

func TestLeagueLeaders(t *testing.T) {
	e := newLeagueEnv(t)
	base := "/api/v1/seasons/" + storetest.Season + "/leaders"
	// Counting stats equal the sums of the stored lines.
	for stat, col := range map[string]string{"hr": "hr", "rbi": "rbi", "h": "h", "so": "so", "bb": "bb"} {
		l := getJSON[dto.Leaders](t, e, base+"?stat="+stat+"&limit=3")
		if l.Stat != stat || l.Qualified || len(l.Rows) == 0 || len(l.Rows) > 3 || l.Rows[0].Rank != 1 {
			t.Fatalf("%s: %+v", stat, l)
		}
		var want float64
		err := e.st.ReadDB().QueryRow(`SELECT COALESCE(max(s), 0) FROM (SELECT sum(bl.`+col+`) AS s FROM batting_lines bl
JOIN games g ON g.id = bl.game_id WHERE g.season_id = ? AND g.status = 'final' GROUP BY bl.player_id)`, storetest.Season).Scan(&want)
		if err != nil || l.Rows[0].Value != want {
			t.Errorf("%s: top %v, the lines say %v (%v)", stat, l.Rows[0].Value, want, err)
		}
		for i := 1; i < len(l.Rows); i++ {
			if l.Rows[i].Value > l.Rows[i-1].Value {
				t.Errorf("%s: not best first", stat)
			}
		}
	}
	// A rate stat ranks qualified players only: three games a team has
	// played would need 6.2 plate appearances; every lineup has that.
	avg := getJSON[dto.Leaders](t, e, base+"?stat=avg")
	if !avg.Qualified || len(avg.Rows) == 0 {
		t.Fatalf("avg %+v", avg)
	}
	era := getJSON[dto.Leaders](t, e, base+"?stat=era&limit=2")
	if !era.Qualified || len(era.Rows) == 0 || (len(era.Rows) == 2 && era.Rows[1].Value < era.Rows[0].Value) {
		t.Errorf("era (lowest first) %+v", era)
	}
	if k := getJSON[dto.Leaders](t, e, base+"?stat=k"); len(k.Rows) == 0 || k.Rows[0].Name == "" || k.Rows[0].TeamAbbrev == "" {
		t.Errorf("k %+v", k)
	}
	errCode(t, e.get(base+"?stat=eye"), 400, "bad_request")
	errCode(t, e.get(base), 400, "bad_request")
	errCode(t, e.get(base+"?stat=hr&limit=0"), 400, "bad_request")
	errCode(t, e.get("/api/v1/seasons/nope/leaders?stat=hr"), 404, "not_found")
}

func TestLeagueAdminAttributes(t *testing.T) {
	e := newLeagueEnv(t)
	team := getJSON[dto.TeamDetail](t, e, "/api/v1/teams/"+e.teams[0])
	path := "/api/v1/admin/players/" + team.Lineup[0].Player.ID + "/attributes"
	for _, auth := range []string{"", "Bearer wrong"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		errCode(t, rec, 401, "unauthorized")
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	a := decode[admin.PlayerAttributes](t, rec)
	if a.Version < 1 || len(a.Attrs) == 0 || a.PlayerID != team.Lineup[0].Player.ID || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("attributes %+v, %q", a, rec.Header().Get("Cache-Control"))
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/players/nope/attributes", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec = httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	errCode(t, rec, 404, "not_found")
}

// ---------------------------------------------------------------- hidden attributes

// No public DTO can hold the hidden attributes: no field of a type with
// domain.Attributes in it, no map of attribute values, and no JSON key
// "attrs" or "hidden". (Power is both a hidden attribute and a visible
// rating, so the names can't be the test.) The admin type is the exception,
// and lives in its own package.
func TestPublicDTOsHoldNoAttributes(t *testing.T) {
	attrs := reflect.TypeFor[domain.Attributes]()
	seen := map[reflect.Type]bool{}
	var walk func(path string, ty reflect.Type)
	walk = func(path string, ty reflect.Type) {
		for ty.Kind() == reflect.Pointer || ty.Kind() == reflect.Slice || ty.Kind() == reflect.Array {
			ty = ty.Elem()
		}
		if ty == attrs {
			t.Errorf("%s holds domain.Attributes", path)
		}
		switch ty.Kind() {
		case reflect.Map:
			if ty.Elem().Kind() == reflect.Int {
				t.Errorf("%s is a map of ints: where the hidden attributes would go", path)
			}
			walk(path+"[]", ty.Elem())
		case reflect.Struct:
			if seen[ty] {
				return
			}
			seen[ty] = true
			for i := range ty.NumField() {
				f := ty.Field(i)
				name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				if name == "attrs" || name == "hidden" || name == "attributes" {
					t.Errorf("%s.%s is JSON %q", path, f.Name, name)
				}
				walk(path+"."+f.Name, f.Type)
			}
		}
	}
	for name, ty := range map[string]reflect.Type{
		"TeamSummary": reflect.TypeFor[dto.TeamSummary](), "TeamDetail": reflect.TypeFor[dto.TeamDetail](),
		"PlayerSummary": reflect.TypeFor[dto.PlayerSummary](), "PlayerDetail": reflect.TypeFor[dto.PlayerDetail](),
		"Ratings": reflect.TypeFor[dto.Ratings](), "SeasonDTO": reflect.TypeFor[dto.SeasonDTO](),
		"ScheduleGame": reflect.TypeFor[dto.ScheduleGame](), "Standings": reflect.TypeFor[dto.Standings](),
		"Leaders": reflect.TypeFor[dto.Leaders](), "Game": reflect.TypeFor[dto.Game](),
		"HeadToHead": reflect.TypeFor[dto.HeadToHead](),
	} {
		walk(name, ty)
	}
}

// The exact keys of the public player and team responses: a new key needs a
// conscious change here.
func TestLeagueResponseKeys(t *testing.T) {
	e := newLeagueEnv(t)
	team := getJSON[dto.TeamDetail](t, e, "/api/v1/teams/"+e.teams[0])
	tm := raw(t, e, "/api/v1/teams/"+e.teams[0])
	delete(tm, "divisionName") // only a named division
	if got := keys(tm); got != "abbrev,allTime,city,colors,crowns,division,divisionRank,id,league,leagueName,lineup,name,park,pitcherId,record,season,stats,teamAbilities,titles" {
		t.Errorf("team keys %s", got)
	}
	player := tm["lineup"].([]any)[0].(map[string]any)
	delete(player, "pitching") // the pitcher's entry only
	delete(player, "pitches")
	if got := keys(player); got != "abilities,batting,player,position,slot" {
		t.Errorf("lineup keys %s", got)
	}
	lp := player["player"].(map[string]any)
	delete(lp, "nickname") // only players with one
	if got := keys(lp); got != "bats,displayName,firstName,id,lastName,positions,ratings,team,throws" {
		t.Errorf("lineup player keys %s", got)
	}
	if got := keys(player["player"].(map[string]any)["ratings"].(map[string]any)); !strings.HasPrefix(got, "batting,") || strings.Contains(got, "stamina") {
		t.Errorf("rating keys %s", got)
	}
	pl := raw(t, e, "/api/v1/players/"+team.PitcherID)
	delete(pl, "nickname") // only players with one
	if got := keys(pl); got != "abilities,bats,career,displayName,firstName,gameLog,gear,id,lastName,pitches,positions,ratings,season,team,throws" {
		t.Errorf("player keys %s", got)
	}
}

// A hidden attribute set to a value no visible rating can have never shows in
// a public response about that player (or their team).
func TestLeagueHidesHiddenAttributes(t *testing.T) {
	e := newLeagueEnv(t)
	team := getJSON[dto.TeamDetail](t, e, "/api/v1/teams/"+e.teams[0])
	id := team.Lineup[0].Player.ID
	ctx := context.Background()
	var attrs string
	if err := e.st.ReadDB().QueryRow(`SELECT attrs FROM player_attributes WHERE player_id = ? ORDER BY version DESC LIMIT 1`, id).Scan(&attrs); err != nil {
		t.Fatal(err)
	}
	var m map[string]int
	if err := json.Unmarshal([]byte(attrs), &m); err != nil {
		t.Fatal(err)
	}
	// 977 can't be a rating (1-100), a grade, or a stat of a short season.
	for k := range m {
		m[k] = 977
	}
	b, _ := json.Marshal(m)
	if _, err := e.st.WriteDB().ExecContext(ctx, `UPDATE player_attributes SET attrs = ? WHERE player_id = ?`, string(b), id); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/players/" + id, "/api/v1/teams/" + team.ID, "/api/v1/players?limit=200", "/api/v1/players?team=" + team.ID,
		"/api/v1/seasons/" + storetest.Season + "/standings", "/api/v1/seasons/" + storetest.Season + "/leaders?stat=h"} {
		if body := e.get(path).Body.String(); strings.Contains(body, "977") {
			t.Errorf("%s shows a hidden attribute", path)
		}
	}
	// The admin route does.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/players/"+id+"/attributes", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "977") {
		t.Errorf("the admin route doesn't show it: %s", rec.Body)
	}
}

// Without a league reader there are no league routes, and /teams has no records.
func TestLeagueRoutesNeedAReader(t *testing.T) {
	h := New(Deps{Logger: discardLogger()})
	for _, p := range []string{"/api/v1/teams/x", "/api/v1/players", "/api/v1/seasons"} {
		if rec := httpGet(h, p); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

// runGame plays a game between two saved teams.
func runGame(t *testing.T, st *store.Store, id, away, home string, seed uint64) []events.Envelope {
	t.Helper()
	return enginetest.RunGame(t, storetest.Setup(t, st, id, away, home, seed))
}

// ---------------------------------------------------------------- sealed stats (E17.1)

// seal marks the env's season sealed until a planned Audit.
func (e *leagueEnv) seal(t *testing.T) {
	t.Helper()
	if _, err := e.st.WriteDB().Exec("UPDATE seasons SET stats_sealed = 1, unseals_at = '2026-06-13T00:00:00Z' WHERE id = ?", storetest.Season); err != nil {
		t.Fatal(err)
	}
}

func (e *leagueEnv) body(t *testing.T, path string) string {
	t.Helper()
	rec := e.get(path)
	if rec.Code != 200 {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func TestSealedSeason(t *testing.T) {
	e := newLeagueEnv(t)
	team := e.teams[0]
	player := raw(t, e, "/api/v1/teams/"+team)["lineup"].([]any)[0].(map[string]any)["player"].(map[string]any)["id"].(string)
	paths := []string{
		"/api/v1/seasons/" + storetest.Season,
		"/api/v1/seasons",
		"/api/v1/seasons/" + storetest.Season + "/leaders?stat=hr",
		"/api/v1/seasons/" + storetest.Season + "/leaders?stat=avg",
		"/api/v1/teams/" + team,
		"/api/v1/players/" + player,
		"/api/v1/seasons/" + storetest.Season + "/standings",
	}
	before := map[string]string{}
	for _, p := range paths {
		before[p] = e.body(t, p)
	}
	e.seal(t)

	season := raw(t, e, "/api/v1/seasons/"+storetest.Season)
	if season["statsSealed"] != true || season["unsealsAt"] != "2026-06-13T00:00:00Z" {
		t.Errorf("season %v", season)
	}
	leaders := raw(t, e, "/api/v1/seasons/"+storetest.Season+"/leaders?stat=avg")
	if leaders["sealed"] != true || len(leaders["rows"].([]any)) != 0 || leaders["qualified"] != true || leaders["unsealsAt"] != "2026-06-13T00:00:00Z" {
		t.Errorf("leaders %v", leaders)
	}
	errCode(t, e.get("/api/v1/seasons/"+storetest.Season+"/leaders?stat=nope"), 400, "bad_request")
	errCode(t, e.get("/api/v1/seasons/"+storetest.Season+"/leaders"), 400, "bad_request")

	tm := raw(t, e, "/api/v1/teams/"+team)
	delete(tm, "divisionName") // only a named division
	if got := keys(tm); got != "abbrev,allTime,city,colors,crowns,division,divisionRank,id,league,leagueName,lineup,name,park,pitcherId,record,sealed,season,teamAbilities,titles,unsealsAt" {
		t.Errorf("sealed team keys %s", got)
	}
	if tm["sealed"] != true || tm["stats"] != nil || tm["record"] == nil || tm["divisionRank"] == nil {
		t.Errorf("team %v", tm)
	}
	for _, l := range tm["lineup"].([]any) {
		entry := l.(map[string]any)
		if entry["batting"] != nil || entry["pitching"] != nil {
			t.Errorf("lineup entry with season lines while sealed: %v", entry)
		}
	}

	pl := raw(t, e, "/api/v1/players/"+player)
	ps := pl["season"].(map[string]any)
	if got := keys(ps); got != "id,sealed,unsealsAt" {
		t.Errorf("player season keys %s", got)
	}
	if log := pl["gameLog"].(map[string]any); log["total"] != 0.0 || len(log["items"].([]any)) != 0 {
		t.Errorf("game log %v", log)
	}

	st := raw(t, e, "/api/v1/seasons/"+storetest.Season+"/standings")
	if st["sealed"] != true {
		t.Errorf("standings %v", st)
	}
	for _, l := range st["leagues"].([]any) {
		for _, d := range l.(map[string]any)["divisions"].([]any) {
			for _, r := range d.(map[string]any)["teams"].([]any) {
				row := r.(map[string]any)
				if _, ok := row["rs"]; ok {
					t.Errorf("row with runs while sealed: %v", row)
				}
				if _, ok := row["diff"]; ok {
					t.Errorf("row with a diff while sealed: %v", row)
				}
			}
		}
	}

	// The store still has every number: the Audit's view.
	ctx := context.Background()
	if _, rows, err := e.st.Leaders(ctx, storetest.Season, "hr", 10); err != nil || len(rows) == 0 {
		t.Errorf("store leaders while sealed: %d rows, %v", len(rows), err)
	}
	if bat, pit, err := e.st.PlayerSeasonLines(ctx, player, storetest.Season); err != nil || (bat == nil && pit == nil) {
		t.Errorf("store lines while sealed: %v", err)
	}
	if _, total, err := e.st.PlayerGameLog(ctx, player, storetest.Season, 20, 0); err != nil || total == 0 {
		t.Errorf("store game log while sealed: %d, %v", total, err)
	}

	// Unsealed, every response is what it was before the seal.
	if err := e.st.UnsealSeasonStats(ctx, storetest.Season); err != nil {
		t.Fatal(err)
	}
	if err := e.st.UnsealSeasonStats(ctx, storetest.Season); err != nil {
		t.Errorf("unsealing twice: %v", err)
	}
	for _, p := range paths {
		after := e.body(t, p)
		if p == "/api/v1/seasons/"+storetest.Season || p == "/api/v1/seasons" {
			// The planned Audit stays on the row; only the seal is lifted.
			after = strings.ReplaceAll(after, `,"unsealsAt":"2026-06-13T00:00:00Z"`, "")
		}
		if after != before[p] {
			t.Errorf("%s changed after the round trip:\n%s\nwas\n%s", p, after, before[p])
		}
	}
	if err := e.st.UnsealSeasonStats(ctx, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown season: %v", err)
	}
}

// Two teams with the same record are ordered by id while sealed, whatever
// their run differential (it would leak through the order or the rank).
func TestSealedStandingsHideTheDifferential(t *testing.T) {
	e := newLeagueEnv(t)
	e.seal(t)
	st := getJSON[dto.Standings](t, e, "/api/v1/seasons/"+storetest.Season+"/standings")
	for _, l := range st.Leagues {
		for _, d := range l.Divisions {
			for i := 1; i < len(d.Teams); i++ {
				a, b := d.Teams[i-1], d.Teams[i]
				if a.W == b.W && a.L == b.L && a.Team.ID > b.Team.ID {
					t.Errorf("%s before %s with the same record", a.Team.ID, b.Team.ID)
				}
			}
		}
	}
}

// ---------------------------------------------------------------- head-to-head (E17.2)

func TestHeadToHead(t *testing.T) {
	e := newLeagueEnv(t)
	path := "/api/v1/seasons/" + storetest.Season + "/head-to-head"
	rec := e.get(path)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") == "" {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	body := raw(t, e, path)
	if got := keys(body); got != "records,season" {
		t.Errorf("keys %s", got)
	}
	if got := keys(body["records"].([]any)[0].(map[string]any)); got != "l,opponent,team,w" {
		t.Errorf("record keys %s", got)
	}
	// Every pair that met in the four final games, both ways; the scheduled
	// game and the exhibition don't count.
	want := map[[2]string]dto.PairRecord{}
	for _, id := range e.games {
		g, err := e.st.R.GetGame(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		awayWon := *g.AwayScore > *g.HomeScore
		for _, side := range [][2]string{{g.AwayTeamID, g.HomeTeamID}, {g.HomeTeamID, g.AwayTeamID}} {
			r := want[side]
			r.Team, r.Opponent = side[0], side[1]
			if awayWon == (side[0] == g.AwayTeamID) {
				r.W++
			} else {
				r.L++
			}
			want[side] = r
		}
	}
	h := getJSON[dto.HeadToHead](t, e, path)
	if h.Season != storetest.Season || len(h.Records) != len(want) || len(want) != 8 {
		t.Fatalf("head-to-head %+v, want %v", h, want)
	}
	for _, r := range h.Records {
		if r != want[[2]string{r.Team, r.Opponent}] {
			t.Errorf("%+v, want %+v", r, want[[2]string{r.Team, r.Opponent}])
		}
	}
	// Visible while sealed, unchanged.
	before := rec.Body.String()
	e.seal(t)
	if after := e.body(t, path); after != before {
		t.Errorf("sealed: %s, was %s", after, before)
	}
	errCode(t, e.get("/api/v1/seasons/nope/head-to-head"), 404, "not_found")
}

// Two teams with the same record and different run differentials are
// ordered by their head-to-head game, not the differential (or their ids),
// on the standings and the team page's division rank, sealed or not.
func TestStandingsOrderFollowsHeadToHead(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	teams := storetest.League(t, st, 4)
	sorted := sortedStrings(teams)
	b, a, c, d := sorted[0], sorted[1], sorted[2], sorted[3] // a has the higher id of the tied pair
	for i, g := range []struct {
		away, home string
		as, hs     int
	}{
		{a, b, 1, 0},  // a beats b
		{b, c, 10, 0}, // b's big win: 1-1 at +9
		{a, d, 0, 1},  // a loses: 1-1 at 0
	} {
		if _, err := st.WriteDB().ExecContext(ctx, `INSERT INTO games (id, season_id, kind, away_team_id, home_team_id, status, seed,
  engine_version, schema_version, setup_snapshot, away_score, home_score) VALUES (?, ?, 'season', ?, ?, 'final', 1, 't', 1, '{}', ?, ?)`,
			fmt.Sprintf("HH%d", i), storetest.Season, g.away, g.home, g.as, g.hs); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RecomputeStandings(ctx, storetest.Season); err != nil {
		t.Fatal(err)
	}
	e := &leagueEnv{st: st, teams: teams, h: New(Deps{Logger: discardLogger(), Teams: st, League: st})}
	for _, sealed := range []bool{false, true} {
		if sealed {
			e.seal(t)
		}
		rows := getJSON[dto.Standings](t, e, "/api/v1/seasons/"+storetest.Season+"/standings").Leagues[0].Divisions[0].Teams
		var order []string
		for _, r := range rows {
			order = append(order, r.Team.ID)
		}
		if want := []string{d, a, b, c}; !slices.Equal(order, want) {
			t.Errorf("sealed %v: order %v, want %v", sealed, order, want)
		}
		if !sealed && (*rows[1].Diff != 0 || *rows[2].Diff != 9) {
			t.Errorf("differentials %d and %d", *rows[1].Diff, *rows[2].Diff)
		}
		for team, rank := range map[string]int{a: 2, b: 3} {
			if got := getJSON[dto.TeamDetail](t, e, "/api/v1/teams/"+team).DivisionRank; got != rank {
				t.Errorf("sealed %v: %s is ranked %d, want %d", sealed, team, got, rank)
			}
		}
	}
}

// ---------------------------------------------------------------- career (E17.3)

// A player's career has every unsealed season, oldest first, with totals
// whose rates come from the summed counts; a sealed season's line never
// shows, whatever ?season= asks for.
func TestPlayerCareer(t *testing.T) {
	e := newLeagueEnv(t)
	team := getJSON[dto.TeamDetail](t, e, "/api/v1/teams/"+e.teams[0])
	id := team.Lineup[0].Player.ID
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO seasons (id, name, status, starts_at, number) VALUES ('S7', 'Season 7', 'completed', '2026-07-06T00:00:00Z', 7)`,
		`INSERT INTO seasons (id, name, status, starts_at, number, stats_sealed) VALUES ('S8', 'Season 8', 'running', '2026-07-13T00:00:00Z', 8, 1)`,
		`INSERT INTO season_batting (season_id, player_id, team_id, g, pa, ab, h, hr) VALUES ('S7', '` + id + `', '` + team.ID + `', 3, 13, 12, 5, 1)`,
		`INSERT INTO season_batting (season_id, player_id, team_id, g, pa, ab, h, hr) VALUES ('S8', '` + id + `', '` + team.ID + `', 2, 9, 8, 7, 4)`,
	} {
		if _, err := e.st.WriteDB().ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	var ex dto.SeasonBatting
	for _, path := range []string{"/api/v1/players/" + id, "/api/v1/players/" + id + "?season=S8"} {
		p := getJSON[dto.PlayerDetail](t, e, path)
		c := p.Career
		if len(c.Seasons) != 2 || c.Seasons[0].Season.ID != storetest.Season || c.Seasons[1].Season != (dto.CareerSeasonRef{ID: "S7", Name: "Season 7"}) {
			t.Fatalf("%s: career seasons %+v", path, c.Seasons)
		}
		if c.Seasons[1].Team.ID != team.ID || c.Seasons[1].Batting == nil || c.Seasons[1].Batting.H != 5 {
			t.Errorf("%s: S7 row %+v", path, c.Seasons[1])
		}
		ex = *c.Seasons[0].Batting
		h, ab := ex.H+5, ex.AB+12
		if c.Batting == nil || c.Batting.H != h || c.Batting.AB != ab || *c.Batting.AVG != math.Round(1000*float64(h)/float64(ab))/1000 {
			t.Errorf("%s: career totals %+v, want H %d AB %d", path, c.Batting, h, ab)
		}
	}
	// The sealed S8 line (7 for 8, 4 HR) is nowhere in the response.
	career, _ := json.Marshal(raw(t, e, "/api/v1/players/"+id+"?season=S8")["career"])
	if strings.Contains(string(career), `"S8"`) || strings.Contains(string(career), "Season 8") {
		t.Errorf("a sealed season shows in the career: %s", career)
	}
	// Sealing the exhibition season too leaves S7 alone.
	e.seal(t)
	if c := getJSON[dto.PlayerDetail](t, e, "/api/v1/players/"+id).Career; len(c.Seasons) != 1 || c.Seasons[0].Season.ID != "S7" || c.Batting.H != 5 {
		t.Errorf("career with the exhibition sealed: %+v", c)
	}
	// No rows: [] and no totals.
	if _, err := e.st.WriteDB().ExecContext(ctx, `DELETE FROM season_batting WHERE player_id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.WriteDB().ExecContext(ctx, `DELETE FROM season_pitching WHERE player_id = ?`, id); err != nil {
		t.Fatal(err)
	}
	c := raw(t, e, "/api/v1/players/"+id)["career"].(map[string]any)
	if got := keys(c); got != "seasons" || len(c["seasons"].([]any)) != 0 {
		t.Errorf("empty career %v", c)
	}
}
