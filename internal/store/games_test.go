package store_test

import (
	"context"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

func ptr[T any](v T) *T { return &v }

// gameStore has two teams and a season, ready for games.
func gameStore(t testing.TB) (*store.Store, string, string) {
	t.Helper()
	s := newStore(t)
	gl := league(t, 2, 1, 1)
	save(t, s, gl)
	return s, string(gl.Teams[0].ID), string(gl.Teams[1].ID)
}

func gameParams(id, away, home string) db.CreateGameParams {
	return db.CreateGameParams{
		ID: id, SeasonID: ptr(season), Kind: "season", AwayTeamID: away, HomeTeamID: home,
		ScheduledAt: ptr("2026-04-01T19:05:00Z"), Seed: 42, EngineVersion: "0.2.0+abc",
		SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: `{"away":{},"home":{}}`,
	}
}

func createGame(t testing.TB, s *store.Store, p db.CreateGameParams) {
	t.Helper()
	if err := s.W.CreateGame(context.Background(), p); err != nil {
		t.Fatal(err)
	}
}

func TestCreateAndGetGame(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	createGame(t, s, gameParams("G1", away, home))
	g, err := s.R.GetGame(ctx, "G1")
	if err != nil {
		t.Fatal(err)
	}
	if g.Status != "scheduled" || g.Kind != "season" || g.Hooks != "[]" || g.FinalState != nil || !strings.HasSuffix(g.CreatedAt, "Z") {
		t.Fatalf("defaults: %+v", g)
	}

	// Status changes; started_at is kept when not given.
	if n, err := s.W.UpdateGameStatus(ctx, db.UpdateGameStatusParams{Status: "in_progress", StartedAt: ptr("2026-04-01T19:06:00Z"), ID: "G1"}); err != nil || n != 1 {
		t.Fatalf("update: %d %v", n, err)
	}
	if _, err := s.W.UpdateGameStatus(ctx, db.UpdateGameStatusParams{Status: "final", ID: "G1"}); err != nil {
		t.Fatal(err)
	}
	g, _ = s.R.GetGame(ctx, "G1")
	if g.Status != "final" || g.StartedAt == nil || *g.StartedAt != "2026-04-01T19:06:00Z" {
		t.Fatalf("after updates: %+v", g)
	}

	createGame(t, s, gameParams("G2", away, home))
	createGame(t, s, gameParams("G3", home, away))
	_, _ = s.W.UpdateGameStatus(ctx, db.UpdateGameStatusParams{Status: "in_progress", StartedAt: ptr("2026-04-01T19:07:00Z"), ID: "G3"})
	sched, err := s.R.ListGamesByStatus(ctx, "scheduled")
	if err != nil || len(sched) != 1 || sched[0].ID != "G2" {
		t.Fatalf("scheduled: %v %v", sched, err)
	}
	live, err := s.R.ListInProgressGames(ctx)
	if err != nil || len(live) != 1 || live[0].ID != "G3" {
		t.Fatalf("in progress: %v %v", live, err)
	}
}

func TestExhibitionGame(t *testing.T) {
	s, away, home := gameStore(t)
	p := gameParams("EX-01", away, home)
	p.SeasonID, p.Kind = nil, "exhibition"
	createGame(t, s, p)

	// A season game needs a season.
	p = gameParams("G-bad", away, home)
	p.SeasonID = nil
	if err := s.W.CreateGame(context.Background(), p); err == nil {
		t.Fatal("season game without a season accepted")
	}
}

func TestSeedRoundTrip(t *testing.T) {
	s, away, home := gameStore(t)
	for i, seed := range []uint64{0, 42, 1 << 63, math.MaxUint64, 0xdeadbeefcafef00d} {
		p := gameParams("S"+string(rune('a'+i)), away, home)
		p.Seed = int64(seed) // bit-cast, as the column comment says
		createGame(t, s, p)
		g, err := s.R.GetGame(context.Background(), p.ID)
		if err != nil || uint64(g.Seed) != seed {
			t.Errorf("seed %d came back %d (%v)", seed, uint64(g.Seed), err)
		}
	}
}

func TestGameConstraints(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	createGame(t, s, gameParams("G1", away, home))
	for name, mutate := range map[string]func(*db.CreateGameParams){
		"same teams":       func(p *db.CreateGameParams) { p.HomeTeamID = p.AwayTeamID },
		"unknown team":     func(p *db.CreateGameParams) { p.HomeTeamID = "nope" },
		"bad kind":         func(p *db.CreateGameParams) { p.Kind = "playoff" },
		"invalid snapshot": func(p *db.CreateGameParams) { p.SetupSnapshot = "{not json" },
		"invalid hooks":    func(p *db.CreateGameParams) { p.Hooks = "[" },
		"duplicate id":     func(p *db.CreateGameParams) { p.ID = "G1" },
	} {
		p := gameParams("G-"+name, away, home)
		mutate(&p)
		if err := s.W.CreateGame(ctx, p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := s.W.UpdateGameStatus(ctx, db.UpdateGameStatusParams{Status: "suspended", ID: "G1"}); err == nil {
		t.Error("status suspended accepted")
	}
	for _, status := range []string{"in_progress", "final", "failed", "aborted"} {
		if _, err := s.W.UpdateGameStatus(ctx, db.UpdateGameStatusParams{Status: status, ID: "G1"}); err != nil {
			t.Errorf("status %s rejected: %v", status, err)
		}
	}
}

// allEvents is one envelope of every event type with a payload, with the
// runner's fields filled in so they round-trip too.
func allEvents(gameID string) []events.Envelope {
	var out []events.Envelope
	for i, info := range events.MVP() {
		ev := events.ExampleEvent(info, int64(i+1))
		ev.GameID = gameID
		ev.DisplayMs = 1000 + i
		if i%2 == 0 {
			ev.Narration = "Line " + string(info.Type)
			ev.Tags = []string{"bases_empty", "risp"}
		}
		if i%3 == 0 {
			ev.SimTime.Half = events.Bottom
			ev.State.Half = events.Bottom
		}
		out = append(out, ev)
	}
	return out
}

func insertEvents(t testing.TB, s *store.Store, evs []events.Envelope) {
	t.Helper()
	for _, ev := range evs {
		row, err := store.EnvelopeToRow(ev)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.W.InsertGameEvent(context.Background(), store.InsertEventParams(row)); err != nil {
			t.Fatalf("seq %d %s: %v", ev.Seq, ev.Type, err)
		}
	}
}

func TestEnvelopeRoundTrip(t *testing.T) {
	s, away, home := gameStore(t)
	createGame(t, s, gameParams("G1", away, home))
	want := allEvents("G1")
	insertEvents(t, s, want)

	got, err := s.ListEventsAfter(context.Background(), "G1", 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("%d events back, want %d", len(got), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("%s:\n got %+v\nwant %+v", want[i].Type, got[i], want[i])
		}
		gj, _ := json.Marshal(got[i])
		wj, _ := json.Marshal(want[i])
		if string(gj) != string(wj) {
			t.Errorf("%s JSON:\n got %s\nwant %s", want[i].Type, gj, wj)
		}
	}
}

func TestEventConstraints(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	createGame(t, s, gameParams("G1", away, home))
	ev := allEvents("G1")[0]
	insertEvents(t, s, []events.Envelope{ev})
	row, _ := store.EnvelopeToRow(ev)

	for name, mutate := range map[string]func(*db.InsertGameEventParams){
		"duplicate seq":   func(*db.InsertGameEventParams) {},
		"invalid payload": func(p *db.InsertGameEventParams) { p.Seq, p.Payload = 2, "{" },
		"invalid state":   func(p *db.InsertGameEventParams) { p.Seq, p.State = 2, "nope" },
		"invalid tags":    func(p *db.InsertGameEventParams) { p.Seq, p.Tags = 2, "[x" },
		"bad half":        func(p *db.InsertGameEventParams) { p.Seq, p.Half = 2, "top" },
		"seq 0":           func(p *db.InsertGameEventParams) { p.Seq = 0 },
		"unknown game":    func(p *db.InsertGameEventParams) { p.Seq, p.GameID = 2, "nope" },
	} {
		p := store.InsertEventParams(row)
		mutate(&p)
		if err := s.W.InsertGameEvent(ctx, p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// pitches inserts n pitch events with seq 1..n.
func pitches(t *testing.T, s *store.Store, gameID string, n int) {
	t.Helper()
	info, _ := events.Lookup(events.TypePitch)
	evs := make([]events.Envelope, n)
	for i := range evs {
		evs[i] = events.ExampleEvent(info, int64(i+1))
		evs[i].GameID = gameID
	}
	insertEvents(t, s, evs)
}

func TestEventQueries(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	createGame(t, s, gameParams("G", away, home))
	createGame(t, s, gameParams("Other", away, home))

	if last, err := s.R.GetLastSeq(ctx, "G"); err != nil || last != 0 {
		t.Fatalf("empty game: last seq %d %v", last, err)
	}
	pitches(t, s, "G", 200)
	pitches(t, s, "Other", 5)

	page, err := s.ListEventsAfter(ctx, "G", 100, 50)
	if err != nil || len(page) != 50 {
		t.Fatalf("page: %d %v", len(page), err)
	}
	for i, ev := range page {
		if ev.Seq != int64(101+i) || ev.GameID != "G" {
			t.Fatalf("page[%d] = seq %d of %s", i, ev.Seq, ev.GameID)
		}
	}
	if last, _ := s.R.GetLastSeq(ctx, "G"); last != 200 {
		t.Errorf("last seq %d", last)
	}
	if n, _ := s.R.CountEvents(ctx, "G"); n != 200 {
		t.Errorf("count %d", n)
	}
	if all, _ := s.R.ListAllEvents(ctx, "Other"); len(all) != 5 || all[4].Seq != 5 {
		t.Errorf("all events of Other: %d", len(all))
	}

	// The page is a primary-key range search, already in seq order (no sort).
	reader, _ := s.Handles()
	rows, err := reader.QueryContext(ctx,
		"EXPLAIN QUERY PLAN SELECT * FROM game_events WHERE game_id = ? AND seq > ? ORDER BY seq LIMIT ?", "G", 100, 50)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	// A composite primary key on a rowid table is stored as the automatic
	// index sqlite_autoindex_game_events_1: that is the primary key.
	p := strings.Join(plan, "; ")
	pk := strings.Contains(p, "SEARCH game_events USING PRIMARY KEY") ||
		strings.Contains(p, "SEARCH game_events USING INDEX sqlite_autoindex_game_events_1 (game_id=? AND seq>?)")
	if !pk || strings.Contains(p, "TEMP B-TREE") {
		t.Errorf("query plan: %s", p)
	}
}

func TestDeletingAGameDeletesItsEvents(t *testing.T) {
	s, away, home := gameStore(t)
	ctx := context.Background()
	createGame(t, s, gameParams("G", away, home))
	pitches(t, s, "G", 3)
	_, writer := s.Handles()
	if _, err := writer.ExecContext(ctx, "DELETE FROM games WHERE id = 'G'"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.R.CountEvents(ctx, "G"); n != 0 {
		t.Fatalf("%d events left", n)
	}
}
