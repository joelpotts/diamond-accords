package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/store"
)

const dev = "--seed 1 --teams 6 --leagues 2 --divisions 1"

// env points the command at a fresh database and, because tests run in
// cmd/seed, back at the repo's content and config. Returns the DB path.
func env(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.db")
	t.Setenv("APP_ENV", "test")
	t.Setenv("DATABASE_PATH", path)
	t.Setenv("CONTENT_DIR", "../../content")
	t.Setenv("RATINGS_CONFIG_PATH", "../../config/ratings.yaml")
	t.Setenv("SIM_CONFIG_PATH", "../../config/sim.yaml")
	t.Setenv("LOG_LEVEL", "warn")
	return path
}

func seed(t *testing.T, args string) (stdout string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err = run(context.Background(), strings.Fields(args), &out, &errOut)
	return out.String(), err
}

func mustSeed(t *testing.T, args string) {
	t.Helper()
	if _, err := seed(t, args); err != nil {
		t.Fatalf("seed %s: %v", args, err)
	}
}

var tables = []string{
	"leagues", "divisions", "teams", "players", "player_attributes", "player_pitches",
	"player_abilities", "roster_entries", "lineups", "seasons", "league_meta", "abilities",
	"gear_types", "gear", "gear_events",
}

// dump returns every row of every reference table as text, sorted, with
// timestamp columns left out: they may differ between runs, content may not.
func dump(t *testing.T, path string) map[string][]string {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	q := st.ReadDB()

	out := map[string][]string{}
	for _, table := range tables {
		rows, err := q.QueryContext(ctx, "SELECT * FROM "+table)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			var b strings.Builder
			for i, c := range cols {
				if c == "created_at" || c == "valid_from" {
					continue
				}
				fmt.Fprintf(&b, "%s=%v|", c, vals[i])
			}
			out[table] = append(out[table], b.String())
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		slices.Sort(out[table])
	}
	return out
}

func TestSeedCreatesLeague(t *testing.T) {
	path := env(t)
	mustSeed(t, dev)
	d := dump(t, path)
	want := map[string]int{
		"teams": 6, "players": 54, "player_attributes": 54, "roster_entries": 54,
		"lineups": 6, "seasons": 1, "league_meta": 1, "leagues": 2, "divisions": 2,
	}
	for table, n := range want {
		if len(d[table]) != n {
			t.Errorf("%s: %d rows, want %d", table, len(d[table]), n)
		}
	}
	// One pitcher per team, each with a repertoire of 2-5 pitches.
	if n := len(d["player_pitches"]); n < 12 || n > 30 {
		t.Errorf("player_pitches: %d rows", n)
	}
	if got := d["seasons"][0]; !strings.Contains(got, "id=exhibition|") || !strings.Contains(got, "status=draft|") {
		t.Errorf("season row = %s", got)
	}
}

func TestSeedIsIdempotent(t *testing.T) {
	path := env(t)
	mustSeed(t, dev)
	first := dump(t, path)
	mustSeed(t, dev)
	if second := dump(t, path); !reflect.DeepEqual(first, second) {
		t.Fatal("second run changed the database")
	}
}

func TestDifferentLeagueNeedsReset(t *testing.T) {
	path := env(t)
	mustSeed(t, dev)
	before := dump(t, path)

	_, err := seed(t, "--seed 2 --teams 6 --leagues 2 --divisions 1")
	if err == nil || !strings.Contains(err.Error(), "--reset") {
		t.Fatalf("err = %v, want a message pointing at --reset", err)
	}
	if !reflect.DeepEqual(dump(t, path), before) {
		t.Fatal("refused run changed the database")
	}

	// Same seed, different size is a different league too.
	if _, err := seed(t, "--seed 1 --teams 4 --leagues 2 --divisions 1"); err == nil {
		t.Fatal("different team count accepted without --reset")
	}

	mustSeed(t, "--seed 2 --teams 4 --leagues 2 --divisions 1 --reset")
	after := dump(t, path)
	if len(after["teams"]) != 4 || len(after["players"]) != 36 || len(after["roster_entries"]) != 36 {
		t.Errorf("after reset: %d teams, %d players, %d roster entries",
			len(after["teams"]), len(after["players"]), len(after["roster_entries"]))
	}
	if !strings.Contains(after["league_meta"][0], "seed=2|") {
		t.Errorf("league_meta = %v", after["league_meta"])
	}
}

func TestSeedAboveInt64Range(t *testing.T) {
	// 2^64-1 doesn't fit SQLite's signed INTEGER; the bit-cast must survive
	// the round trip or the second run would be refused as a different league.
	path := env(t)
	args := "--seed 18446744073709551615 --teams 2 --leagues 1 --divisions 1"
	mustSeed(t, args)
	mustSeed(t, args)
	if got := dump(t, path)["league_meta"][0]; !strings.Contains(got, "seed=-1|") {
		t.Errorf("league_meta = %s, want the seed's bits stored as -1", got)
	}
}

func TestDryRunNeedsNoDatabase(t *testing.T) {
	path := env(t)
	t.Setenv("APP_ENV", "prod") // prod would require DATABASE_PATH...
	t.Setenv("DATABASE_PATH", "")
	os.Unsetenv("DATABASE_PATH")

	out, err := seed(t, "--dry-run "+dev) // ...but not for a dry run
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "players: 54 (pitchers 6)") || !strings.Contains(out, "Contact") {
		t.Errorf("report = %s", out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("dry run created a database file")
	}
}

func TestInvalidInputFailsBeforeDatabase(t *testing.T) {
	path := env(t)
	for _, args := range []string{
		"--teams 7 --leagues 2 --divisions 1", // 7 teams, 2 divisions
		"--mode wild",
		"--season=",
		"--teams 0",
		"extra-arg",
	} {
		if _, err := seed(t, args); err == nil {
			t.Errorf("%q: want error", args)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("invalid input still created the database")
	}
}

// The ability catalog goes into the abilities table (kind data, the
// canonical definition), and seeding again changes nothing. An invalid
// definition stops the command before the database is touched.
func TestSeedWritesAbilities(t *testing.T) {
	path := env(t)
	content := t.TempDir()
	if err := os.CopyFS(filepath.Join(content, "names"), os.DirFS("../../content/names")); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(content, "abilities"), os.DirFS("../../internal/abilities/testdata/plan")); err != nil {
		t.Fatal(err)
	}
	// The repo's gear names abilities this catalog doesn't have (E20.1).
	if err := os.CopyFS(filepath.Join(content, "gear"), os.DirFS("../../internal/gear/testdata/minimal")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONTENT_DIR", content)
	mustSeed(t, dev)
	first := dump(t, path)
	// The plan's two data abilities, the shipped code abilities (E9.3) and
	// the one this test registers.
	rows := abilityRowsByID(first["abilities"])
	if len(rows) != 5 || !strings.Contains(rows["clutch_gene"], "kind=data|") ||
		!strings.Contains(rows["clutch_gene"], `"trigger":"PlateAppearanceStart"`) {
		t.Fatalf("abilities rows %v", rows)
	}
	// A code ability: kind code, its Meta as JSON.
	if row := rows["seed_code"]; !strings.Contains(row, "kind=code|") ||
		!strings.Contains(row, `"Faction":"unaffiliated"`) || !strings.Contains(row, "version=3|") {
		t.Fatalf("code row %v", row)
	}
	mustSeed(t, dev)
	if second := dump(t, path); !reflect.DeepEqual(first, second) {
		t.Fatal("seeding again changed the database")
	}

	bad := filepath.Join(content, "abilities", "plan.yaml")
	b, _ := os.ReadFile(bad)
	if err := os.WriteFile(bad, bytes.Replace(b, []byte("attr: Contact"), []byte("attr: Contactt"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := seed(t, dev); err == nil || !strings.Contains(err.Error(), "Contactt") {
		t.Fatalf("invalid definition: %v", err)
	}
}

// abilityRowsByID keys the abilities table's dumped rows by ID.
func abilityRowsByID(rows []string) map[string]string {
	out := map[string]string{}
	for _, r := range rows {
		id, _, _ := strings.Cut(strings.TrimPrefix(r, "id="), "|")
		out[id] = r
	}
	return out
}

// The repo's content seeds the nine starters (E9.3): seven data, two
// code. Players get abilities at random, each one the abilities table has.
func TestSeedStarterAbilities(t *testing.T) {
	path := env(t)
	mustSeed(t, "--seed 1 --teams 30 --leagues 2 --divisions 3")
	d := dump(t, path)
	rows := abilityRowsByID(d["abilities"])
	kinds := map[string]int{}
	for _, id := range []string{"bases_loaded_calm", "cannon_arm", "clutch_gene", "grudge_holder", "human_vacuum",
		"moonshot", "night_owl", "speed_demon", "strikeout_artist"} {
		row, ok := rows[id]
		if !ok {
			t.Fatalf("no row for %s", id)
		}
		_, kind, _ := strings.Cut(row, "kind=")
		kind, _, _ = strings.Cut(kind, "|")
		kinds[kind]++
	}
	if kinds["data"] != 7 || kinds["code"] != 2 {
		t.Errorf("kinds %v, want 7 data and 2 code", kinds)
	}
	// The first catalog batch (E9.6): 12 more data rows, 21 in all (plus this
	// file's test fixtures).
	for _, id := range []string{"code_of_honor", "high_voltage", "home_cooking", "hydraulic_swing", "overclocked", "pack_mentality",
		"seventh_heaven", "sewer_rat", "showboat", "sugar_rush", "third_eye", "two_way_threat"} {
		row, ok := rows[id]
		if !ok || !strings.Contains(row, "kind=data") {
			t.Errorf("%s: row %q", id, row)
		}
	}
	held := d["player_abilities"]
	// 270 players, about 23% with one or more.
	if len(held) < 30 || len(held) > 100 {
		t.Errorf("%d player abilities for 270 players", len(held))
	}
	for _, r := range held {
		_, id, _ := strings.Cut(r, "ability_id=")
		id, _, _ = strings.Cut(id, "|")
		if _, ok := rows[id]; !ok {
			t.Errorf("a player holds %q, which isn't in the abilities table: %s", id, r)
		}
	}
}

func init() {
	abilities.Register("seed_code", func(domain.PlayerID, int, map[string]any, kit.Scaled) (abilities.CodeHook, error) {
		return nil, nil
	}, abilities.Meta{Name: "Seed Code", Description: "A test code ability.", Faction: "unaffiliated", Origin: "A test.",
		Version: "3", Owner: abilities.OwnerBatter})
}

// E16.2: seed --league.

const leagueFlag = "--league ../../config/league.yaml"

func TestLeagueDryRun(t *testing.T) {
	path := env(t)
	out, err := seed(t, "--dry-run "+leagueFlag)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"teams: 20", "ODI OmniDyne Ironclads", "The Foundry", "omnidyne", "parks:", "players: 180 (pitchers 20)",
		"starting gear: 20 pieces", "Arcade Paddle #0001", "starting gear by type:"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "Cloudtop Park                  exposed") || !strings.Contains(out, "The Pillow                     dome") {
		t.Errorf("parks section:\n%s", out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("dry run created a database file")
	}
}

func TestLeagueFlagExcludesSizeFlags(t *testing.T) {
	env(t)
	for _, extra := range []string{"--teams 6", "--seed 1", "--leagues 2", "--divisions 1", "--mode average"} {
		_, err := seed(t, leagueFlag+" --dry-run "+extra)
		if err == nil || !strings.Contains(err.Error(), "--league takes the seed and size from the file: leave out "+strings.Fields(extra)[0]) {
			t.Errorf("%s: err %v", extra, err)
		}
	}
}

func TestLeagueSeedsThenChecks(t *testing.T) {
	path := env(t)
	mustSeed(t, leagueFlag)
	first := dump(t, path)
	if len(first["teams"]) != 20 || len(first["players"]) != 180 {
		t.Fatalf("%d teams, %d players", len(first["teams"]), len(first["players"]))
	}
	if !strings.Contains(first["league_meta"][0], "file") {
		t.Errorf("league_meta %v", first["league_meta"])
	}
	// Starting gear (E20.1): every type upserted, about 10% of players
	// holding one Standard piece, each with an "issued" event.
	if len(first["gear_types"]) != 33 || len(first["gear"]) != 20 || len(first["gear_events"]) != 20 {
		t.Errorf("%d gear types, %d pieces, %d events", len(first["gear_types"]), len(first["gear"]), len(first["gear_events"]))
	}
	for _, row := range first["gear_types"] {
		if strings.Contains(row, "faction") || strings.Contains(row, "origin") {
			t.Errorf("gear_types leaks design data: %s", row)
		}
	}
	mustSeed(t, leagueFlag) // the boot check: nothing changes
	if again := dump(t, path); !reflect.DeepEqual(again, first) {
		t.Error("seeding the same file again changed the database")
	}
	// A random seed must not overwrite a file league.
	if _, err := seed(t, dev); err == nil || !strings.Contains(err.Error(), "a league from a league file") {
		t.Errorf("random over file: %v", err)
	}
}

func TestLeagueOverRandomNeedsReset(t *testing.T) {
	path := env(t)
	mustSeed(t, dev)
	if r := dump(t, path); len(r["gear"]) != 0 || len(r["gear_types"]) != 33 {
		t.Errorf("a random league has gear (%d pieces) or lacks the types (%d)", len(r["gear"]), len(r["gear_types"]))
	}
	if _, err := seed(t, leagueFlag); err == nil || !strings.Contains(err.Error(), "a random league, 6 teams") || !strings.Contains(err.Error(), "--reset") {
		t.Fatalf("err %v", err)
	}
	mustSeed(t, leagueFlag+" --reset")
	d := dump(t, path)
	if len(d["teams"]) != 20 || !strings.Contains(strings.Join(d["teams"], "\n"), "omnidyne-ironclads") {
		t.Errorf("teams after reset: %v", len(d["teams"]))
	}
	if len(d["gear"]) != 20 || len(d["gear_events"]) != 20 {
		t.Errorf("starting gear after reset: %d pieces, %d events", len(d["gear"]), len(d["gear_events"]))
	}
}
