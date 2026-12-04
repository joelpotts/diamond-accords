package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/api/dto"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/realtime"
	"baseball-sim/internal/stats"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

type gamesEnv struct {
	st    *store.Store
	h     http.Handler
	teams []string
	live  *fakeLive
}

type fakeLive map[string]realtime.LiveGameView

func (f fakeLive) LiveView(id string) (realtime.LiveGameView, bool) {
	v, ok := f[id]
	return v, ok
}

func newGamesEnv(t *testing.T) *gamesEnv {
	t.Helper()
	st := storetest.New(t)
	live := &fakeLive{}
	return &gamesEnv{
		st: st, teams: storetest.League(t, st, 4), live: live,
		h: New(Deps{Logger: discardLogger(), GameReader: st, LiveState: live}),
	}
}

func (e *gamesEnv) get(t *testing.T, path string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	return v
}

// partialGame stores a game in progress with its first n events.
func (e *gamesEnv) partialGame(t *testing.T, id string, away, home int, n int, scheduledAt string) []events.Envelope {
	t.Helper()
	ctx := context.Background()
	if err := e.st.W.CreateGame(ctx, db.CreateGameParams{
		ID: id, Kind: "exhibition", AwayTeamID: e.teams[away], HomeTeamID: e.teams[home], Seed: 7,
		ScheduledAt: &scheduledAt, EngineVersion: "test", SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}",
	}); err != nil {
		t.Fatal(err)
	}
	if n < 0 {
		return nil // scheduled
	}
	if err := e.st.MarkInProgress(ctx, id, time.Now()); err != nil {
		t.Fatal(err)
	}
	evts := enginetest.RunGame(t, storetest.Setup(t, e.st, id, e.teams[away], e.teams[home], 7))[:n]
	w := store.NewEventWriter(e.st, id, store.WriterOptions{FlushEvery: 1 << 20})
	for _, ev := range evts {
		if err := w.Append(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	return evts
}

func TestFinalGameDetail(t *testing.T) {
	e := newGamesEnv(t)
	evts := storetest.FinishedGame(t, e.st, "EX-F", e.teams[0], e.teams[1], 42)
	want, err := stats.FromEvents(evts)
	if err != nil {
		t.Fatal(err)
	}
	rec := e.get(t, "/api/v1/games/EX-F", nil)
	g := decode[dto.Game](t, rec)
	end := evts[len(evts)-1].State
	if g.Status != "final" || g.Partial || g.Score == nil || g.Score.Away != end.Score.Away || g.Score.Home != end.Score.Home {
		t.Fatalf("detail %+v", g)
	}
	if fmt.Sprint(g.LineScore.Away, g.LineScore.Home) != fmt.Sprint(want.LineScore[0], want.LineScore[1]) || g.Innings != want.Innings {
		t.Fatalf("line score %v, want %v", g.LineScore, want.LineScore)
	}
	if g.RHE == nil || g.RHE.Away != (dto.RHE{R: want.Totals[0].R, H: want.Totals[0].H, E: want.Totals[0].E}) ||
		g.RHE.Home != (dto.RHE{R: want.Totals[1].R, H: want.Totals[1].H, E: want.Totals[1].E}) {
		t.Fatalf("rhe %+v", g.RHE)
	}
	if g.Decisions == nil || g.Decisions.W == nil || g.Decisions.W.ID != string(want.Decisions.W) ||
		g.Decisions.L.ID != string(want.Decisions.L) || g.Decisions.W.LastName == "" || g.Decisions.W.DisplayName == "" {
		t.Fatalf("decisions %+v, want %+v", g.Decisions, want.Decisions)
	}
	if g.Away.Abbrev == "" || g.Away.Colors[0] == "" || g.State == nil || g.FailureReason != nil {
		t.Fatalf("teams or state missing: %+v", g)
	}
	if g.AsOfSeq != int64(len(evts)) {
		t.Fatalf("asOfSeq %d, want %d", g.AsOfSeq, len(evts))
	}
	// Lineups: the batting orders as announced, with visible ratings.
	lineups := evts[1].Payload.(events.LineupsAnnounced)
	if g.Lineups == nil || len(g.Lineups.Away) != 9 || len(g.Lineups.Home) != 9 {
		t.Fatalf("lineups %+v", g.Lineups)
	}
	for i, lp := range g.Lineups.Home {
		want := lineups.Home.Entries[i]
		if lp.Player.ID != string(want.PlayerID) || lp.Order != i+1 || lp.Pos != want.Position.String() ||
			lp.Bats != want.Bats.String() || lp.Ratings == nil || lp.Ratings.Overall == 0 || lp.Player.LastName == "" {
			t.Fatalf("home %d: %+v, want %+v", i, lp, want)
		}
	}

	// Cacheable, with a working ETag.
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=3600" {
		t.Fatalf("Cache-Control %q", cc)
	}
	etag := rec.Header().Get("ETag")
	if again := e.get(t, "/api/v1/games/EX-F", map[string]string{"If-None-Match": etag}); again.Code != http.StatusNotModified || again.Body.Len() != 0 {
		t.Fatalf("If-None-Match: %d %q", again.Code, again.Body)
	}
}

func TestFinalBoxScoreMatchesTheEvents(t *testing.T) {
	e := newGamesEnv(t)
	evts := storetest.FinishedGame(t, e.st, "EX-F", e.teams[0], e.teams[1], 42)
	rec := e.get(t, "/api/v1/games/EX-F/boxscore", nil)
	got := decode[dto.BoxScore](t, rec)
	if got.Partial || got.Status != "final" || rec.Header().Get("ETag") == "" {
		t.Fatalf("box %s partial %v", got.Status, got.Partial)
	}

	// The stored lines give exactly what scoring the events gives.
	fromEvents, _ := stats.FromEvents(evts)
	g, _ := e.st.GameInfo(context.Background(), "EX-F")
	names, _ := e.st.PlayerNames(context.Background(), dto.PlayerIDs(fromEvents))
	wantBox := dto.NewBoxScore(g, fromEvents, false, names)
	wantBox.AsOfSeq = int64(len(evts))
	want, _ := json.Marshal(wantBox)
	if have, _ := json.Marshal(got); string(have) != string(want) {
		t.Fatalf("stored box score differs from the events':\n%s\n%s", have, want)
	}

	for side, tb := range []dto.TeamBox{got.Teams.Away, got.Teams.Home} {
		if len(tb.Batting) != 9 || len(tb.Pitching) != 1 || len(tb.Fielding) != 9 {
			t.Fatalf("side %d: %d batters, %d pitchers, %d fielders", side, len(tb.Batting), len(tb.Pitching), len(tb.Fielding))
		}
		r, h, ab := 0, 0, 0
		for i, l := range tb.Batting {
			if l.Order != i+1 || l.Player.DisplayName == "" || l.Pos == "" {
				t.Fatalf("side %d batter %d: %+v", side, i, l)
			}
			r, h, ab = r+l.R, h+l.H, ab+l.AB
		}
		if tb.Totals.R != r || tb.Totals.H != h || tb.Totals.AB != ab || tb.Totals.R != fromEvents.Totals[side].R ||
			tb.Totals.E != fromEvents.Totals[side].E || tb.Totals.LOB != fromEvents.Totals[side].LOB {
			t.Fatalf("side %d totals %+v", side, tb.Totals)
		}
		p := tb.Pitching[0]
		if p.IP != dto.IP(p.Outs) || p.Pitches == 0 {
			t.Fatalf("pitching %+v", p)
		}
	}
}

func TestInProgressGame(t *testing.T) {
	e := newGamesEnv(t)
	evts := e.partialGame(t, "EX-P", 0, 1, 300, "2026-04-01T19:00:00Z")
	rec := e.get(t, "/api/v1/games/EX-P", nil)
	g := decode[dto.Game](t, rec)
	last := evts[len(evts)-1].State
	if !g.Partial || g.Status != "in_progress" || g.State == nil || g.State.Inning != last.Inning || g.Score.Away != last.Score.Away ||
		g.Decisions != nil || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("ETag") != "" {
		t.Fatalf("in progress: %+v (%s)", g, rec.Header())
	}
	box := decode[dto.BoxScore](t, e.get(t, "/api/v1/games/EX-P/boxscore", nil))
	if !box.Partial || len(box.Teams.Away.Batting) != 9 || len(box.Teams.Away.Pitching) != 1 || box.AsOfSeq != 300 {
		t.Fatalf("partial box %+v", box)
	}
	if g.AsOfSeq != 300 || g.Lineups == nil {
		t.Fatalf("in-progress asOfSeq %d, lineups %v", g.AsOfSeq, g.Lineups != nil)
	}
}

func TestScheduledAndFailedGames(t *testing.T) {
	e := newGamesEnv(t)
	e.partialGame(t, "EX-S", 0, 1, -1, "2026-04-01T19:00:00Z")
	g := decode[dto.Game](t, e.get(t, "/api/v1/games/EX-S", nil))
	if g.Status != "scheduled" || g.State != nil || g.Score != nil || g.Partial || len(g.LineScore.Away) != 0 || g.LineScore.Away == nil ||
		g.Lineups != nil || g.AsOfSeq != 0 {
		t.Fatalf("scheduled %+v", g)
	}
	box := decode[dto.BoxScore](t, e.get(t, "/api/v1/games/EX-S/boxscore", nil))
	if len(box.Teams.Away.Batting) != 0 || box.Teams.Away.Batting == nil {
		t.Fatalf("scheduled box %+v", box)
	}

	e.partialGame(t, "EX-X", 2, 3, 50, "2026-04-01T19:00:00Z")
	if err := e.st.MarkFailed(context.Background(), "EX-X", "determinism_mismatch at seq 41"); err != nil {
		t.Fatal(err)
	}
	f := decode[dto.Game](t, e.get(t, "/api/v1/games/EX-X", nil))
	if f.Status != "failed" || f.FailureReason == nil || *f.FailureReason != "determinism_mismatch at seq 41" || f.State == nil {
		t.Fatalf("failed %+v", f)
	}
}

func TestLiveGames(t *testing.T) {
	e := newGamesEnv(t)
	storetest.FinishedGame(t, e.st, "EX-F", e.teams[0], e.teams[1], 42) // not live
	e.partialGame(t, "EX-B", 0, 1, 120, "2026-04-01T19:05:00Z")
	stored := e.partialGame(t, "EX-A", 2, 3, 80, "2026-04-01T19:00:00Z")
	e.partialGame(t, "EX-C", 1, 2, -1, "2026-04-01T18:00:00Z") // scheduled: not live
	(*e.live)["EX-B"] = realtime.LiveGameView{S: realtime.SummaryState{Inn: 7, Half: "B", O: 2, Score: [2]int{4, 5}}}

	rec := e.get(t, "/api/v1/games/live", nil)
	got := decode[dto.LiveGames](t, rec)
	if len(got.Games) != 2 || got.Games[0].ID != "EX-A" || got.Games[1].ID != "EX-B" {
		t.Fatalf("live games %+v", got.Games)
	}
	a, b := got.Games[0], got.Games[1]
	last := stored[len(stored)-1].State
	if a.Score == nil || a.Score.Away != last.Score.Away || *a.Inning != last.Inning || *a.Half != last.Half {
		t.Fatalf("EX-A from the store: %+v", a)
	}
	if *b.Inning != 7 || *b.Half != events.Bottom || *b.Outs != 2 || b.Score.Home != 5 || b.Away.Abbrev == "" {
		t.Fatalf("EX-B from the hub: %+v", b)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("live list is cacheable")
	}
	empty := newGamesEnv(t)
	if body := empty.get(t, "/api/v1/games/live", nil).Body.String(); strings.TrimSpace(body) != `{"games":[]}` {
		t.Fatalf("no live games: %s", body)
	}
}

func TestUnknownGameIs404(t *testing.T) {
	e := newGamesEnv(t)
	ts := testServer{h: e.h}
	for _, p := range []string{"/api/v1/games/nope", "/api/v1/games/nope/boxscore"} {
		wantError(t, ts.do(http.MethodGet, p, nil), http.StatusNotFound, "not_found")
	}
}

// No response may carry hidden attributes, the setup snapshot, the seed
// or daily form (E24.3).
func TestNoHiddenAttributesInResponses(t *testing.T) {
	e := newGamesEnv(t)
	storetest.FinishedGame(t, e.st, "EX-F", e.teams[0], e.teams[1], 42)
	e.partialGame(t, "EX-P", 2, 3, 200, "2026-04-01T19:00:00Z")
	forbidden := map[string]bool{"setup_snapshot": true, "setupsnapshot": true, "seed": true, "attrs": true, "attributes": true, "hidden": true,
		"form": true, "offset": true}
	for _, d := range domain.AllAttrs() {
		forbidden[strings.ToLower(d.Key)] = true
	}
	for _, p := range []string{"/api/v1/games/live", "/api/v1/games/EX-F", "/api/v1/games/EX-F/boxscore", "/api/v1/games/EX-P", "/api/v1/games/EX-P/boxscore",
		"/api/v1/games/EX-F/events?limit=1000", "/api/v1/games/EX-P/events"} {
		var v any
		if err := json.Unmarshal(e.get(t, p, nil).Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		walkKeys(v, false, func(k string, inRatings bool) {
			// Visible ratings share some names with hidden attributes
			// ("power"): inside a ratings object only those keys may appear.
			if inRatings {
				if !visibleRatings[k] {
					t.Errorf("%s: ratings key %q is not a visible rating", p, k)
				}
				return
			}
			if forbidden[strings.ToLower(k)] {
				t.Errorf("%s: key %q", p, k)
			}
		})
	}
}

var visibleRatings = map[string]bool{
	"batting": true, "power": true, "running": true, "fielding": true, "catching": true, "pitching": true, "overall": true,
}

func walkKeys(v any, inRatings bool, fn func(key string, inRatings bool)) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			fn(k, inRatings)
			// The event log's envelopes are the public event format the
			// game stream sends (docs/events.md, checked by the event
			// catalog's tests). A pitch's "velocity" and game_start's
			// "seed" are public event data, not the hidden attributes.
			if k == "events" {
				continue
			}
			walkKeys(child, inRatings || k == "ratings", fn)
		}
	case []any:
		for _, child := range x {
			walkKeys(child, inRatings, fn)
		}
	}
}

// countingReader counts EventsBoxScore calls.
type countingReader struct {
	GameReader
	calls int
}

func (c *countingReader) EventsBoxScore(ctx context.Context, id string) (store.EventsScore, error) {
	c.calls++
	return c.GameReader.EventsBoxScore(ctx, id)
}

func TestInProgressBoxScoresAreCachedBriefly(t *testing.T) {
	e := newGamesEnv(t)
	e.partialGame(t, "EX-P", 0, 1, 100, "2026-04-01T19:00:00Z")
	now := time.Date(2026, 4, 1, 19, 0, 0, 0, time.UTC)
	c := &boxCache{now: func() time.Time { return now }}
	r := &countingReader{GameReader: e.st}
	for range 5 {
		if _, err := c.get(context.Background(), r, "EX-P"); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(boxCacheTTL)
	_, _ = c.get(context.Background(), r, "EX-P")
	if r.calls != 2 {
		t.Fatalf("%d scorings, want 2", r.calls)
	}
}

// A game lists its hooks (E8.5): IDs, kinds and versions, no params.
// Games stored before E8.5 ("[]") list none.
func TestGameListsHooks(t *testing.T) {
	e := newGamesEnv(t)
	e.partialGame(t, "EX-S", 0, 1, -1, "2026-11-11T10:00:00Z")
	if g := decode[dto.Game](t, e.get(t, "/api/v1/games/EX-S", nil)); g.Hooks == nil || len(g.Hooks) != 0 {
		t.Fatalf("hooks %v, want []", g.Hooks)
	}
	manifest := `{"formatVersion":1,"hooks":[` +
		`{"id":"weather","kind":"global","factory":"gameevents.weather","version":"1.0.0","priority":10},` +
		`{"id":"flavor","kind":"global","factory":"gameevents.flavor","version":"1.0.0","priority":50,"params":{"ratePerGame":1}}]}`
	if _, err := e.st.WriteDB().Exec(`UPDATE games SET hooks = ? WHERE id = ?`, manifest, "EX-S"); err != nil {
		t.Fatal(err)
	}
	rec := e.get(t, "/api/v1/games/EX-S", nil)
	g := decode[dto.Game](t, rec)
	want := []dto.HookRef{{ID: "weather", Kind: "global", Version: "1.0.0"}, {ID: "flavor", Kind: "global", Version: "1.0.0"}}
	if !reflect.DeepEqual(g.Hooks, want) {
		t.Errorf("hooks %+v", g.Hooks)
	}
	if strings.Contains(rec.Body.String(), "ratePerGame") || strings.Contains(rec.Body.String(), "factory") {
		t.Error("params or factories leaked")
	}
}
