package main

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	balance "baseball-sim/internal/calibration/abilities"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/export"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// seasonWithAbilities stores n finished games of a season in which every
// pitcher has Strikeout Artist and Grudge Holder and one batter in each
// lineup has Clutch Gene.
func seasonWithAbilities(t *testing.T, e env, n int) *store.Store {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	teams := storetest.League(t, st, 4)
	for i := range n {
		id := fmt.Sprintf("G-%03d", i)
		away, home := teams[i%4], teams[(i+1+i/4%3)%4]
		setup := storetest.Setup(t, st, id, away, home, uint64(100+i))
		for _, ts := range []*engine.TeamSnapshot{&setup.Away, &setup.Home} {
			pitcher := holderFor(*ts, balance.RolePitcher, domain.PosRF, false)
			*ts = withAbility(*ts, pitcher, "strikeout_artist")
			*ts = withAbility(*ts, pitcher, "grudge_holder")
			*ts = withAbility(*ts, holderFor(*ts, balance.RoleBatter, domain.PosRF, false), "clutch_gene")
		}
		hs, err := e.abilities.BuildRoster(setup.Away, setup.Home)
		if err != nil {
			t.Fatal(err)
		}
		setup.Hooks = append(setup.Hooks, hs...)
		evs := enginetest.RunGame(t, setup)

		if err := st.W.CreateGame(ctx, db.CreateGameParams{
			ID: id, Kind: "exhibition", AwayTeamID: away, HomeTeamID: home, Seed: int64(100 + i),
			EngineVersion: "test", SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}",
		}); err != nil {
			t.Fatal(err)
		}
		if err := st.MarkInProgress(ctx, id, time.Now()); err != nil {
			t.Fatal(err)
		}
		w := store.NewEventWriter(st, id, store.WriterOptions{FlushEvery: 1 << 20})
		for _, ev := range evs {
			if err := w.Append(ctx, ev); err != nil {
				t.Fatal(err)
			}
		}
		if err := st.FinishGame(ctx, store.FinishGameInput{GameID: id, Writer: w}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.WriteDB().Exec(`UPDATE games SET kind = 'season', season_id = ?, game_day = 1`, storetest.Season); err != nil {
		t.Fatal(err)
	}
	return st
}

func logLookup(e env) balance.Lookup {
	return func(id string) (balance.Ability, bool) {
		info, ok := e.abilities.Info(id)
		if !ok {
			return balance.Ability{}, false
		}
		return balance.Ability{ID: id, Name: info.Name, Role: balance.RoleOf(info.Owner), Polarity: info.Polarity}, true
	}
}

// Log mode lists every ability that triggered, with the trigger counts
// SQL gives, and a Parquet export of the season gives the same report.
func TestAbilityReportLogMode(t *testing.T) {
	e := reportEnv(t)
	n := 24
	if testing.Short() {
		n = 8
	}
	st := seasonWithAbilities(t, e, n)
	cfg, err := balance.LoadConfig("../../config/ability_balance.yaml")
	if err != nil {
		t.Fatal(err)
	}
	we, err := balance.LoadWE("../../config/win_expectancy.json")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	fromDB, games, err := balance.FromLogs(ctx, balance.SQLiteSource{DB: st.ReadDB()}, storetest.Season, logLookup(e), cfg, we)
	if err != nil {
		t.Fatal(err)
	}
	if games != n {
		t.Errorf("games = %d, want %d", games, n)
	}

	// The acceptance criterion's query.
	rows, err := st.ReadDB().Query(`SELECT json_extract(payload, '$.abilityId'), count(*) FROM game_events
		WHERE type = 'custom' AND json_extract(payload, '$.subtype') = 'ability_triggered'
		GROUP BY json_extract(payload, '$.abilityId')`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{}
	for rows.Next() {
		var id string
		var c int
		if err := rows.Scan(&id, &c); err != nil {
			t.Fatal(err)
		}
		want[id] = c
	}
	rows.Close()
	got := map[string]int{}
	for _, a := range fromDB {
		got[a.ID] = a.Procs
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("triggers by ability = %v, SQL says %v", got, want)
	}
	for _, id := range []string{"strikeout_artist", "grudge_holder", "clutch_gene"} {
		if got[id] == 0 {
			t.Errorf("%s never triggered in %d games", id, n)
		}
	}
	for _, a := range fromDB {
		if a.Flag == balance.FlagStrong || a.Flag == balance.FlagUnexpectedSign {
			t.Errorf("%s: log mode flagged %s (%s), but its rates are confounded", a.ID, a.Flag, a.FlagReason)
		}
		if a.Mode != balance.ModeLog || a.WinPctDelta != nil || a.RunsPerGameDelta != nil {
			t.Errorf("%s: a log result has mode %q and team deltas %v %v", a.ID, a.Mode, a.WinPctDelta, a.RunsPerGameDelta)
		}
	}
	sa := resultOf(t, fromDB, "strikeout_artist")
	if sa.Role != balance.RolePitcher || sa.ActivePAsPerGame <= 0 || len(sa.RateDeltas) == 0 {
		t.Errorf("strikeout_artist: %+v", sa)
	}

	// The same season as Parquet.
	out := t.TempDir()
	if _, err := export.Export(ctx, st.ReadDB(), export.Scope{Season: storetest.Season}, export.Options{Out: out, Tables: []string{export.TableEvents}}); err != nil {
		t.Fatal(err)
	}
	fromParquet, pgames, err := balance.FromLogs(ctx, balance.ParquetSource{Path: out}, storetest.Season, logLookup(e), cfg, we)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(fromDB)
	b, _ := json.Marshal(fromParquet)
	if pgames != games || string(a) != string(b) {
		t.Errorf("Parquet and SQLite disagree (%d and %d games):\n%s\n%s", pgames, games, b, a)
	}
}

// The command reads the database read-only and writes the JSON report.
func TestAbilitiesReportCommandLog(t *testing.T) {
	e := reportEnv(t)
	st := seasonWithAbilities(t, e, 4)
	var path string
	if err := st.ReadDB().QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	cfg, _ := balance.LoadConfig("../../config/ability_balance.yaml")
	we, _ := balance.LoadWE("../../config/win_expectancy.json")
	var r balance.Report
	if err := e.abilityLogs(context.Background(), &r, storetest.Season, path, "", cfg, we); err != nil {
		t.Fatal(err)
	}
	if r.Season != storetest.Season || len(r.Abilities) == 0 || r.Note != balance.ObservationalNote {
		t.Errorf("report = %+v", r)
	}
	// Read-only: a write through the same handle fails.
	db, err := balance.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DELETE FROM game_events`); err == nil {
		t.Error("the report's connection could write")
	}
	if _, err := balance.OpenReadOnly(path + ".missing"); err == nil {
		t.Error("opening a missing database succeeded")
	}
}

func resultOf(t *testing.T, rs []balance.AbilityResult, id string) balance.AbilityResult {
	t.Helper()
	for _, a := range rs {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("no result for %s", id)
	return balance.AbilityResult{}
}
