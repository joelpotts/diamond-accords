package abilities

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseball-sim/internal/engine/events"
)

// fakeSource serves games built in memory.
type fakeSource map[string][]Row

func (f fakeSource) Games(ctx context.Context, _ string, fn func(string, []Row) error) error {
	for _, id := range []string{"G-1", "G-2", "G-3"} {
		if rows, ok := f[id]; ok {
			if err := fn(id, rows); err != nil {
				return err
			}
		}
	}
	return nil
}

// rows stores events as game_events rows.
func rows(t *testing.T, evs []events.Event) []Row {
	t.Helper()
	out := make([]Row, len(evs))
	for i, e := range evs {
		p, err := json.Marshal(e.Payload)
		if err != nil {
			t.Fatal(err)
		}
		s, err := json.Marshal(e.State)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = Row{Seq: int64(i + 1), Type: string(e.Payload.EventType()), Source: "engine", Payload: string(p), State: string(s), Tags: e.Tags}
	}
	return out
}

func lineups() events.Event {
	return ev(events.LineupsAnnounced{
		Away: events.TeamLineup{TeamID: "A", Entries: []events.LineupEntry{{PlayerID: "b1"}, {PlayerID: "b2"}}},
		Home: events.TeamLineup{TeamID: "H", Entries: []events.LineupEntry{{PlayerID: "P"}}},
	})
}

func loggedGame(complete bool) []events.Event {
	evs := append([]events.Event{lineups()}, smallGame()...)
	evs = append(evs[:3], append([]events.Event{trigger("P")}, evs[3:]...)...) // an announcement mid-game
	if !complete {
		return evs[:len(evs)-1]
	}
	return evs
}

func TestFromLogs(t *testing.T) {
	cfg := testConfig(t)
	src := fakeSource{
		"G-1": rows(t, loggedGame(true)),
		"G-2": rows(t, loggedGame(true)),
		"G-3": rows(t, loggedGame(false)), // never finished
	}
	lookup := func(id string) (Ability, bool) {
		if id == "x" {
			return Ability{ID: "x", Name: "X", Role: RolePitcher, Polarity: "positive"}, true
		}
		return Ability{}, false
	}
	res, games, err := FromLogs(context.Background(), src, "S1", lookup, cfg, flatWE())
	if err != nil {
		t.Fatal(err)
	}
	if games != 2 {
		t.Errorf("games = %d, want the 2 that finished", games)
	}
	if len(res) != 1 {
		t.Fatalf("%d abilities, want 1: %+v", len(res), res)
	}
	r := res[0]
	if r.ID != "x" || r.Mode != ModeLog || r.Role != RolePitcher {
		t.Errorf("identity = %+v", r.Ability)
	}
	// Every announcement counts, finished game or not; per game, only
	// finished ones (the holder pitched in two).
	if r.Procs != 3 || r.Games != 2 || r.ProcsPerGame != 1 {
		t.Errorf("procs %d (3), games %d (2), per game %v (1)", r.Procs, r.Games, r.ProcsPerGame)
	}
	if r.WinPctDelta != nil || r.RunsPerGameDelta != nil {
		t.Error("a log has no team deltas")
	}
	if _, ok := r.RateDeltas["k_pct"]; !ok {
		t.Errorf("a pitcher's log result has K%%: %v", r.RateDeltas)
	}
	// Active here means the announcement's plate appearance: the strikeout.
	if r.ActivePAsPerGame <= 0 {
		t.Errorf("active PAs per game = %v", r.ActivePAsPerGame)
	}

	// An ability the lookup doesn't know is reported as a batter's, by ID.
	res, _, err = FromLogs(context.Background(), src, "S1", func(string) (Ability, bool) { return Ability{}, false }, cfg, nil)
	if err != nil || len(res) != 1 || res[0].Role != RoleBatter || res[0].Name != "x" {
		t.Errorf("unknown ability: %+v, %v", res, err)
	}
}

func TestFromLogsErrors(t *testing.T) {
	cfg := testConfig(t)
	broken := rows(t, loggedGame(true))
	broken[1].Payload = `{"outcome": "garbage"}` // plate_appearance_start with the wrong shape
	if _, _, err := FromLogs(context.Background(), fakeSource{"G-1": broken}, "S1", func(string) (Ability, bool) { return Ability{}, false }, cfg, nil); err == nil || !strings.Contains(err.Error(), "seq 2") {
		t.Errorf("a payload that doesn't decode: err = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := FromLogs(ctx, canceledSource{}, "S1", nil, cfg, nil); err == nil {
		t.Error("a canceled run returned no error")
	}
}

type canceledSource struct{}

func (canceledSource) Games(ctx context.Context, _ string, _ func(string, []Row) error) error {
	return ctx.Err()
}

func TestParquetSourceFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := (ParquetSource{Path: filepath.Join(dir, "nope")}).file("S1"); err == nil {
		t.Error("a missing path resolved")
	}
	if _, err := (ParquetSource{Path: dir}).file("S1"); err == nil || !strings.Contains(err.Error(), "game_events.parquet") {
		t.Errorf("an empty directory: err = %v", err)
	}
	season := filepath.Join(dir, "season=S1")
	want := filepath.Join(season, "game_events.parquet")
	if err := os.MkdirAll(season, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := (ParquetSource{Path: dir}).file("S1"); err != nil || got != want {
		t.Errorf("the export root: %q, %v", got, err)
	}
	if got, err := (ParquetSource{Path: season}).file("S1"); err != nil || got != want {
		t.Errorf("the season directory: %q, %v", got, err)
	}
	if got, err := (ParquetSource{Path: want}).file("S1"); err != nil || got != want {
		t.Errorf("the file: %q, %v", got, err)
	}
}
