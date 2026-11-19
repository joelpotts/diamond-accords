package export_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/parquet-go/parquet-go"

	"baseball-sim/internal/export"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/storetest"
)

// db is a store with three finished games: two in season "exhibition" (the
// test league's season), one plain exhibition.
func db(t *testing.T) *store.Store {
	t.Helper()
	st := storetest.New(t)
	teams := storetest.League(t, st, 4)
	storetest.FinishedGame(t, st, "G-1", teams[0], teams[1], 1)
	storetest.FinishedGame(t, st, "G-2", teams[2], teams[3], 2)
	storetest.FinishedGame(t, st, "X-1", teams[1], teams[2], 3)
	for _, q := range []string{
		`UPDATE games SET kind = 'season', season_id = 'exhibition', game_day = 1 WHERE id IN ('G-1', 'G-2')`,
		// The engine alone sets no narration or tags: add some, so the
		// optional and list columns are exercised.
		`UPDATE game_events SET tags = '["rbi_opportunity","two_outs"]' WHERE seq % 7 = 0`,
		`UPDATE game_events SET narration = 'Ball ' || seq || '.' WHERE seq % 5 = 0`,
	} {
		if _, err := st.WriteDB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func count(t *testing.T, st *store.Store, q string) int64 {
	t.Helper()
	var n int64
	if err := st.ReadDB().QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func read[T any](t *testing.T, path string) []T {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, _ := f.Stat()
	r := parquet.NewGenericReader[T](f)
	defer r.Close()
	rows := make([]T, r.NumRows())
	if _, err := r.Read(rows); err != nil && len(rows) == 0 {
		t.Fatal(err)
	}
	_ = info
	return rows
}

func columns(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, _ := f.Stat()
	pf, err := parquet.OpenFile(f, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, field := range pf.Schema().Fields() {
		out = append(out, field.Name())
	}
	return out
}

func TestExportSeason(t *testing.T) {
	st := db(t)
	out := t.TempDir()
	sum, err := export.Export(context.Background(), st.ReadDB(), export.Scope{Season: "exhibition"}, export.Options{Out: out, RowGroupSize: 300})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(out, "season=exhibition")
	want := map[string]int64{
		"games":          count(t, st, `SELECT count(*) FROM games WHERE season_id = 'exhibition'`),
		"game_events":    count(t, st, `SELECT count(*) FROM game_events WHERE game_id IN ('G-1', 'G-2')`),
		"batting_lines":  count(t, st, `SELECT count(*) FROM batting_lines WHERE game_id IN ('G-1', 'G-2')`),
		"pitching_lines": count(t, st, `SELECT count(*) FROM pitching_lines WHERE game_id IN ('G-1', 'G-2')`),
		"fielding_lines": count(t, st, `SELECT count(*) FROM fielding_lines WHERE game_id IN ('G-1', 'G-2')`),
	}
	if sum.Games != 2 || len(sum.Files) != 5 {
		t.Fatalf("summary %+v", sum)
	}
	for _, f := range sum.Files {
		if f.Rows != want[f.Table] || f.Path != filepath.Join(dir, f.Table+".parquet") || f.Bytes == 0 {
			t.Fatalf("%s: %d rows at %s, want %d", f.Table, f.Rows, f.Path, want[f.Table])
		}
	}
	if want["game_events"] < 600 {
		t.Fatalf("only %d events: the games are too short to test row groups", want["game_events"])
	}

	// game_events reads back equal to the database, every row, every field.
	got := read[export.Event](t, filepath.Join(dir, "game_events.parquet"))
	rows, err := st.ReadDB().Query(`SELECT game_id, seq, type, category, source, importance, inning, half, pitch_of_pa,
		payload, state, narration, display_ms, tags, created_at FROM game_events WHERE game_id IN ('G-1', 'G-2') ORDER BY game_id, seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	i := 0
	for rows.Next() {
		var e export.Event
		var tags string
		if err := rows.Scan(&e.GameID, &e.Seq, &e.Type, &e.Category, &e.Source, &e.Importance, &e.Inning, &e.Half, &e.PitchOfPA,
			&e.Payload, &e.State, &e.Narration, &e.DisplayMs, &tags, &e.CreatedAt); err != nil {
			t.Fatal(err)
		}
		g := got[i]
		if err := json.Unmarshal([]byte(tags), &e.Tags); err != nil || e.Tags == nil {
			e.Tags = []string{}
		}
		// Convenience columns come from the state.
		var state struct {
			Outs, Balls, Strikes int64
			BatterID, PitcherID  string
			Score                struct{ Away, Home int64 }
		}
		_ = json.Unmarshal([]byte(e.State), &state)
		if *g.SeasonID != "exhibition" || g.Outs != state.Outs || g.Balls != state.Balls || g.Strikes != state.Strikes ||
			g.AwayScore != state.Score.Away || g.HomeScore != state.Score.Home || *g.BatterID != state.BatterID || *g.PitcherID != state.PitcherID {
			t.Fatalf("row %d convenience columns %+v, state %+v", i, g, state)
		}
		g.SeasonID, g.BatterID, g.PitcherID, g.Outs, g.Balls, g.Strikes, g.AwayScore, g.HomeScore = nil, nil, nil, 0, 0, 0, 0, 0
		if g.Tags == nil {
			g.Tags = []string{}
		}
		if !reflect.DeepEqual(g, e) {
			t.Fatalf("row %d differs:\n%+v\n%+v", i, g, e)
		}
		i++
	}
	if i != len(got) {
		t.Fatalf("%d rows in the file, %d in the database", len(got), i)
	}
	withTags := 0
	for _, e := range got {
		if len(e.Tags) > 0 {
			withTags++
		}
	}
	if withTags == 0 {
		t.Fatal("no event has tags: the list column isn't tested")
	}

	// No hidden attributes by default.
	for _, c := range columns(t, filepath.Join(dir, "games.parquet")) {
		if c == "setup_snapshot" {
			t.Fatal("games.parquet has setup_snapshot without --include-setup")
		}
	}
	games := read[export.Game](t, filepath.Join(dir, "games.parquet"))
	if len(games) != 2 || games[0].FinalState == nil || games[0].Status != "final" {
		t.Fatalf("games %+v", games)
	}
}

func TestExportIncludeSetupAndScopes(t *testing.T) {
	st := db(t)
	out := t.TempDir()
	if _, err := export.Export(context.Background(), st.ReadDB(), export.Scope{Exhibitions: true},
		export.Options{Out: out, Tables: []string{export.TableGames}, IncludeSetup: true, Compression: "snappy"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(out, "kind=exhibition", "games.parquet")
	cols := columns(t, path)
	if cols[len(cols)-1] != "setup_snapshot" {
		t.Fatalf("columns %v", cols)
	}
	g := read[export.GameWithSetup](t, path)
	if len(g) != 1 || g[0].ID != "X-1" || g[0].SetupSnapshot == "" {
		t.Fatalf("exhibitions: %+v", g)
	}
	if _, err := os.Stat(filepath.Join(out, "kind=exhibition", "game_events.parquet")); !os.IsNotExist(err) {
		t.Fatal("--tables games wrote game_events")
	}

	if _, err := export.Export(context.Background(), st.ReadDB(), export.Scope{Game: "G-2"}, export.Options{Out: out, Tables: []string{"events"}}); err != nil {
		t.Fatal(err)
	}
	evs := read[export.Event](t, filepath.Join(out, "game=G-2", "game_events.parquet"))
	if evs[0].GameID != "G-2" || evs[0].Seq != 1 {
		t.Fatalf("game scope: first row %+v", evs[0])
	}
}

func TestExportErrorsAndLeftovers(t *testing.T) {
	st := db(t)
	out := t.TempDir()
	ctx := context.Background()
	for name, tc := range map[string]struct {
		scope export.Scope
		opts  export.Options
	}{
		"no scope":        {export.Scope{}, export.Options{Out: out}},
		"two scopes":      {export.Scope{Season: "s", Game: "g"}, export.Options{Out: out}},
		"no out":          {export.Scope{Exhibitions: true}, export.Options{}},
		"bad table":       {export.Scope{Exhibitions: true}, export.Options{Out: out, Tables: []string{"players"}}},
		"bad compression": {export.Scope{Exhibitions: true}, export.Options{Out: out, Compression: "lz9"}},
		"no games":        {export.Scope{Season: "nope"}, export.Options{Out: out}},
	} {
		if _, err := export.Export(ctx, st.ReadDB(), tc.scope, tc.opts); err == nil {
			t.Errorf("%s: no error", name)
		}
	}

	// A killed export leaves only .tmp files: the next run removes them.
	dir := filepath.Join(out, "kind=exhibition")
	_ = os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "game_events.parquet.tmp"), []byte("half a file"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A cancelled export writes no .parquet and leaves no .tmp behind.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := export.Export(cctx, st.ReadDB(), export.Scope{Exhibitions: true}, export.Options{Out: out}); err == nil {
		t.Fatal("a cancelled export succeeded")
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}
