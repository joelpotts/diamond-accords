package league

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/storetest"
)

// E16.2: seeding the persistent league and the boot check.

type bootFixture struct {
	cfg     gen.Config
	weights ratings.Weights
}

func loadBootFixture(t *testing.T) bootFixture {
	t.Helper()
	root := storetest.Root(t)
	names, err := gen.LoadNames(filepath.Join(root, "content", "names"))
	if err != nil {
		t.Fatal(err)
	}
	w, err := ratings.LoadWeights(filepath.Join(root, "config", "ratings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return bootFixture{cfg: gen.DefaultConfig(names), weights: w}
}

// leagueFile loads a committed league file; every call returns a fresh copy.
func leagueFile(t *testing.T, name string) gen.LeagueFile {
	t.Helper()
	f, err := gen.LoadLeagueFile(filepath.Join(storetest.Root(t), "config", name))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// teamEntry points at the file's team with id.
func teamEntry(t *testing.T, f *gen.LeagueFile, id string) *gen.TeamEntry {
	t.Helper()
	for li := range f.Leagues {
		for di := range f.Leagues[li].Divisions {
			ts := f.Leagues[li].Divisions[di].Teams
			for i := range ts {
				if ts[i].ID == id {
					ts[i].Colors = slices.Clone(ts[i].Colors) // mutations stay in this copy
					return &ts[i]
				}
			}
		}
	}
	t.Fatalf("no team %s", id)
	return nil
}

func (fx bootFixture) boot(t *testing.T, st *store.Store, f gen.LeagueFile, hash string, log *bytes.Buffer) (BootResult, error) {
	t.Helper()
	d := BootDeps{Store: st, File: f, FileHash: hash, Gen: fx.cfg, Weights: fx.weights}
	if log != nil {
		d.Logger = slog.New(slog.NewTextHandler(log, nil))
	}
	return Boot(context.Background(), d)
}

// counts are the row counts of the league's tables.
func counts(t *testing.T, st *store.Store) string {
	t.Helper()
	var out []string
	for _, table := range []string{"leagues", "divisions", "teams", "players", "player_attributes", "roster_entries", "lineups", "league_meta"} {
		var n int
		if err := st.ReadDB().QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%s=%d", table, n))
	}
	return strings.Join(out, " ")
}

func TestBootSeedsOnceThenChecks(t *testing.T) {
	fx := loadBootFixture(t)
	st := storetest.New(t)
	f := leagueFile(t, "league.yaml")

	res, err := fx.boot(t, st, f, "hash-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != BootSeeded || res.Teams != 20 || res.LeagueSeed != f.Seed || !res.Mode.Persistent() {
		t.Fatalf("first boot: %+v", res)
	}
	first := counts(t, st)
	if !strings.Contains(first, "teams=20 players=180") {
		t.Fatalf("counts %s", first)
	}
	meta, err := st.LeagueMeta(context.Background())
	if err != nil || meta.Source != store.SourceFile || meta.ConfigHash != "hash-1" || meta.Seed != f.Seed {
		t.Fatalf("meta %+v, %v", meta, err)
	}

	res, err = fx.boot(t, st, f, "hash-1", nil)
	if err != nil || res.Mode != BootFile || len(res.Changes) != 0 {
		t.Fatalf("second boot: %+v, %v", res, err)
	}
	if again := counts(t, st); again != first {
		t.Fatalf("second boot changed rows: %s, was %s", again, first)
	}
	if m, _ := st.LeagueMeta(context.Background()); m.ConfigHash != "hash-1" {
		t.Fatalf("hash %s", m.ConfigHash)
	}
}

// teamState is a stored team's players (with attributes) and park physics.
func teamState(t *testing.T, st *store.Store, id string) string {
	t.Helper()
	tm, ps, err := st.LoadTeam(context.Background(), domain.TeamID(id), storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	park := tm.Park
	park.Name = ""
	return fmt.Sprintf("%v %+v %+v", tm.Roster, tm.Lineup, park) + fmt.Sprint(ps)
}

func TestBootAppliesCosmeticEdits(t *testing.T) {
	fx := loadBootFixture(t)
	st := storetest.New(t)
	if _, err := fx.boot(t, st, leagueFile(t, "league.dev.yaml"), "h1", nil); err != nil {
		t.Fatal(err)
	}
	before := teamState(t, st, "glamwave-sequins")
	beforeGulp := teamState(t, st, "gulp-city-snackhawks")

	f := leagueFile(t, "league.dev.yaml")
	g := teamEntry(t, &f, "glamwave-sequins")
	g.Mascot, g.Prefix, g.Park = "Supermodels", "Catwalk", "The Runway"
	g.Colors = []string{"#2B1B3D", "#FF4FA3"}
	// Two teams swap abbreviations (abbrev is UNIQUE).
	a, b := teamEntry(t, &f, "aurelian-zephyrs"), teamEntry(t, &f, "dreamdeck-snoozers")
	a.Abbrev, b.Abbrev = b.Abbrev, a.Abbrev
	f.Leagues[1].Divisions[0].Name = "Downtown"
	f.Leagues[0].Name = "Sky League"

	var log bytes.Buffer
	res, err := fx.boot(t, st, f, "h2", &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != BootFile || len(res.Changes) != 7 {
		t.Fatalf("result %+v", res)
	}
	for _, want := range []string{
		`team glamwave-sequins: name "Sequins" → "Supermodels"`,
		`team glamwave-sequins: prefix "Glamwave" → "Catwalk"`,
		"team glamwave-sequins: colours #FF4FA3, #C9C9D6 → #2B1B3D, #FF4FA3",
		"team aurelian-zephyrs: abbrev AZE → DSN",
		"team dreamdeck-snoozers: abbrev DSN → AZE",
		`division L2-D1: name "Uptown" → "Downtown"`,
		`league L1: name "Skyline League" → "Sky League"`,
	} {
		if !slices.Contains(res.Changes, want) || !strings.Contains(log.String(), "league file change applied") {
			t.Errorf("missing change %q in %q", want, res.Changes)
		}
	}
	ctx := context.Background()
	tm, _, err := st.LoadTeam(ctx, "glamwave-sequins", storetest.Season)
	if err != nil {
		t.Fatal(err)
	}
	if tm.Name != "Supermodels" || tm.City != "Catwalk" || tm.Colors != [2]string{"#2B1B3D", "#FF4FA3"} || tm.Park.Name != "The Runway" {
		t.Errorf("team %+v", tm)
	}
	if teamState(t, st, "glamwave-sequins") != before || teamState(t, st, "gulp-city-snackhawks") != beforeGulp {
		t.Error("a cosmetic edit moved players or park physics")
	}
	stored, err := st.ReadStoredLeague(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, tm := range stored.Teams {
		if (tm.ID == "aurelian-zephyrs" && tm.Abbrev != "DSN") || (tm.ID == "dreamdeck-snoozers" && tm.Abbrev != "AZE") {
			t.Errorf("%s abbrev %s", tm.ID, tm.Abbrev)
		}
	}
	if m, _ := st.LeagueMeta(ctx); m.ConfigHash != "h2" {
		t.Errorf("hash %s", m.ConfigHash)
	}
	// Booting the edited file again changes nothing more.
	if res, err := fx.boot(t, st, f, "h2", nil); err != nil || len(res.Changes) != 0 {
		t.Errorf("third boot %+v, %v", res, err)
	}
}

// A park renamed within its sponsor, to one whose fits include the stored
// profile, is cosmetic. The Kennel (sheltered, open) stored as sheltered
// can become The Dog Run (open, gusty) only if it was drawn open.
func TestParkRenameFollowsFits(t *testing.T) {
	fx := loadBootFixture(t)
	st := storetest.New(t)
	f := leagueFile(t, "league.dev.yaml")
	if _, err := fx.boot(t, st, f, "h1", nil); err != nil {
		t.Fatal(err)
	}
	stored, err := st.ReadStoredLeague(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	prof := map[string]string{}
	for _, tm := range stored.Teams {
		prof[tm.ID] = gen.ProfileOf(tm.Park)
	}
	// The Snack Bowl (sheltered, open) → The Lunchbox (dome): never allowed.
	g := teamEntry(t, &f, "gulp-city-snackhawks")
	g.Park = "The Lunchbox"
	_, err = fx.boot(t, st, f, "h2", nil)
	want := fmt.Sprintf("team gulp-city-snackhawks: park The Lunchbox fits [dome], but the stored park is %s (park physics never change)", prof["gulp-city-snackhawks"])
	if !errors.Is(err, ErrLeagueMismatch) || !strings.Contains(err.Error(), want) {
		t.Fatalf("err %v, want %q", err, want)
	}
}

func TestBootRefusesStructuralEdits(t *testing.T) {
	fx := loadBootFixture(t)
	st := storetest.New(t)
	if _, err := fx.boot(t, st, leagueFile(t, "league.dev.yaml"), "h1", nil); err != nil {
		t.Fatal(err)
	}
	before := counts(t, st)

	f := leagueFile(t, "league.dev.yaml")
	f.Seed++
	// Remove sanitron-scrubbers, add petronix-robo-hounds in its place.
	canyon := &f.Leagues[1].Divisions[0]
	canyon.Teams[2] = gen.TeamEntry{ID: "petronix-robo-hounds", Prefix: "Petronix", Mascot: "Robo-Hounds", Abbrev: "PRH", Sponsor: "petronix", Park: "The Kennel", Colors: []string{"#2EC4F1", "#FF8FB1"}}
	// Move a team between leagues (swap with one of the other league).
	sky := &f.Leagues[0].Divisions[0]
	sky.Teams[0], canyon.Teams[0] = canyon.Teams[0], sky.Teams[0]
	// A park whose fits can't include the stored profile.
	teamEntry(t, &f, "dreamdeck-snoozers").Park = "The Snooze Yard" // The Pillow is a dome; the yard is sheltered

	_, err := fx.boot(t, st, f, "h2", nil)
	if !errors.Is(err, ErrLeagueMismatch) {
		t.Fatalf("err %v", err)
	}
	for _, want := range []string{
		fmt.Sprintf("seed %d in the file, %d stored", f.Seed, f.Seed-1),
		"team petronix-robo-hounds is in the file but not in the database (adding teams isn't allowed)",
		"team sanitron-scrubbers is in the database but not in the file (removing teams isn't allowed)",
		"team omnidyne-ironclads moved from L2-D1 (Canyon League / Uptown) to L1-D1 (Skyline League / Uptown)",
		"team aurelian-zephyrs moved from L1-D1 (Skyline League / Uptown) to L2-D1 (Canyon League / Uptown)",
		"team dreamdeck-snoozers: park The Snooze Yard fits [sheltered], but the stored park is dome (park physics never change)",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q:\n%v", want, err)
		}
	}
	if after := counts(t, st); after != before {
		t.Errorf("a refused boot wrote: %s, was %s", after, before)
	}
}

func TestDiffLeagueShape(t *testing.T) {
	fx := loadBootFixture(t)
	f := leagueFile(t, "league.yaml")
	gl, err := gen.GenerateFromFile(f, fx.cfg)
	if err != nil {
		t.Fatal(err)
	}
	stored := storedFrom(f.Seed, gl)
	if c, bad := DiffLeague(f, fx.cfg.Names.Teams, stored); !c.Empty() || len(bad) != 0 {
		t.Fatalf("identical: %+v %v", c, bad)
	}

	one := leagueFile(t, "league.yaml")
	one.Leagues = one.Leagues[:1]
	_, bad := DiffLeague(one, fx.cfg.Names.Teams, stored)
	if !slices.Contains(bad, "2 leagues stored, 1 in the file") {
		t.Errorf("leagues: %v", bad)
	}

	merged := leagueFile(t, "league.yaml")
	for li := range merged.Leagues {
		ds := merged.Leagues[li].Divisions
		merged.Leagues[li].Divisions = []gen.DivisionEntry{{Name: ds[0].Name, Teams: append(ds[0].Teams, ds[1].Teams...)}}
	}
	_, bad = DiffLeague(merged, fx.cfg.Names.Teams, stored)
	if !slices.Contains(bad, "L1 has 2 divisions stored, 1 in the file") || !slices.Contains(bad, "L2 has 2 divisions stored, 1 in the file") {
		t.Errorf("divisions: %v", bad)
	}
}

// storedFrom is what a database seeded with gl holds.
func storedFrom(seed uint64, gl gen.GeneratedLeague) store.StoredLeague {
	s := store.StoredLeague{Seed: seed}
	for _, l := range gl.Leagues {
		s.Leagues = append(s.Leagues, store.StoredName{ID: string(l.ID), Name: l.Name})
	}
	for _, d := range gl.Divisions {
		s.Divisions = append(s.Divisions, store.StoredDivision{ID: string(d.ID), LeagueID: string(d.LeagueID), Name: d.Name})
	}
	for _, t := range gl.Teams {
		s.Teams = append(s.Teams, store.StoredTeam{ID: string(t.ID), City: t.City, Name: t.Name, Abbrev: t.Abbrev,
			Colors: t.Colors, Park: t.Park, DivisionID: string(t.DivisionID), LeagueID: string(t.LeagueID)})
	}
	return s
}

func TestBootLeavesRandomLeagueAlone(t *testing.T) {
	fx := loadBootFixture(t)
	st := storetest.New(t)
	storetest.League(t, st, 6)
	before := counts(t, st)
	res, err := fx.boot(t, st, leagueFile(t, "league.yaml"), "h1", nil)
	if err != nil || res.Mode != BootRandom || res.Mode.Persistent() || res.Teams != 6 {
		t.Fatalf("%+v, %v", res, err)
	}
	if after := counts(t, st); after != before {
		t.Errorf("random league touched: %s, was %s", after, before)
	}
}

// No sponsor key reaches the database: sponsors stay behind the scenes.
// Many keys are also public brands (the team aurelian-zephyrs is called
// Aurelian Zephyrs), so the scan is: no value is exactly a key, nothing
// mentions "sponsor", and the keys that no public name spells out
// (horsehide, church) appear nowhere at all.
func TestNoSponsorInDatabase(t *testing.T) {
	fx := loadBootFixture(t)
	st := storetest.New(t)
	f := leagueFile(t, "league.yaml")
	if _, err := fx.boot(t, st, f, "h1", nil); err != nil {
		t.Fatal(err)
	}
	squash := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' {
				return r
			}
			return -1
		}, strings.ToLower(s))
	}
	var public strings.Builder
	for _, e := range f.Teams() {
		public.WriteString(squash(e.Prefix+e.Mascot+e.Park) + " ")
	}
	var keys, hidden []string
	for _, s := range fx.cfg.Names.Teams.Sponsors {
		keys = append(keys, s.Key)
		if !strings.Contains(public.String(), s.Key) {
			hidden = append(hidden, s.Key)
		}
	}
	if len(keys) != 20 || len(hidden) < 2 {
		t.Fatalf("%d sponsors, hidden %v", len(keys), hidden)
	}
	db := st.ReadDB()
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name != 'goose_db_version'")
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	rows.Close()
	scanned := 0
	for _, table := range tables {
		rows, err := db.Query("SELECT * FROM " + table)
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
			for i, v := range vals {
				var s string
				switch v := v.(type) {
				case string:
					s = v
				case []byte:
					s = string(v)
				default:
					continue
				}
				scanned++
				low := strings.ToLower(s)
				bad := slices.Contains(keys, s) || strings.Contains(low, "sponsor") // keys are lower case; brands (OmniDyne) are not
				for _, k := range hidden {
					bad = bad || strings.Contains(squash(s), k)
				}
				if bad {
					t.Errorf("%s.%s holds a sponsor key: %.80s", table, cols[i], s)
				}
			}
		}
		rows.Close()
	}
	if scanned < 1000 {
		t.Errorf("only %d text values scanned", scanned)
	}
}
