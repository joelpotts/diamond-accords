package league_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"unicode"

	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

func loadStakes(t *testing.T) []string {
	t.Helper()
	stakes, err := league.LoadStakes(os.DirFS(filepath.Join(storetest.Root(t), "content")))
	if err != nil {
		t.Fatal(err)
	}
	return stakes
}

// The shipped list passes the loader: 200 lines (the most it allows), the
// story's 60 first, in order.
func TestShippedStakes(t *testing.T) {
	stakes := loadStakes(t)
	if len(stakes) != league.MaxStakes || stakes[0] != "the rights to the color teal" || stakes[59] != "the right to name the next pothole" ||
		stakes[199] != "the right to the final out, retroactively" {
		t.Fatalf("%d stakes, first %q, last %q", len(stakes), stakes[0], stakes[len(stakes)-1])
	}
}

// wordsOf splits s into lower-case words of letters and digits.
func wordsOf(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// containsPhrase says whether name's words appear in a row in s's words.
func containsPhrase(s, name string) bool {
	ws, ns := wordsOf(s), wordsOf(name)
	if len(ns) == 0 {
		return false
	}
	for i := 0; i+len(ns) <= len(ws); i++ {
		if slices.Equal(ws[i:i+len(ns)], ns) {
			return true
		}
	}
	return false
}

// No stake names a sponsor, a team prefix or a mascot, from the name files
// or the persistent league, as whole words in any case.
func TestStakesNameNoSponsor(t *testing.T) {
	root := storetest.Root(t)
	names, err := gen.LoadNames(filepath.Join(root, "content", "names"))
	if err != nil {
		t.Fatal(err)
	}
	var banned []string
	for _, s := range names.Teams.Sponsors {
		banned = append(banned, s.Key)
		banned = append(banned, s.Prefixes...)
		banned = append(banned, s.Mascots...)
	}
	data, err := os.ReadFile(filepath.Join(root, "config", "league.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	lf, err := gen.ParseLeagueFile("league.yaml", data)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lf.Leagues {
		for _, d := range l.Divisions {
			for _, tm := range d.Teams {
				banned = append(banned, tm.Sponsor, tm.Prefix, tm.Mascot)
			}
		}
	}
	for _, s := range loadStakes(t) {
		for _, b := range banned {
			if containsPhrase(s, b) {
				t.Errorf("stake %q names %q", s, b)
			}
		}
	}
}

// One case per loader rule; every problem is reported.
func TestLoadStakesValidation(t *testing.T) {
	ok := make([]string, league.MinStakes)
	for i := range ok {
		ok[i] = fmt.Sprintf("stake number %d", i)
	}
	file := func(extra ...string) fstest.MapFS {
		body := "# a comment\n\n" + strings.Join(append(slices.Clone(ok), extra...), "\n") + "\n"
		return fstest.MapFS{league.StakesFile: &fstest.MapFile{Data: []byte(body)}}
	}
	if got, err := league.LoadStakes(file()); err != nil || len(got) != league.MinStakes {
		t.Fatalf("a good file: %d stakes, %v", len(got), err)
	}
	for _, tc := range []struct {
		name, line, want string
	}{
		{"too long", strings.Repeat("x", league.MaxStakeLength+1), "81 characters"},
		{"capital", "The good extension cord", "capital letter"},
		{"full stop", "a sandwich.", "full stop"},
		{"double quote", `the word "clutch"`, "double quote"},
		{"repeat", "stake number 3", "repeats line"},
		{"lore name", "a signed photo of kragg", "lore character"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := league.LoadStakes(file(tc.line))
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), league.StakesFile) {
				t.Errorf("err %v, want %q", err, tc.want)
			}
		})
	}
	t.Run("too few", func(t *testing.T) {
		fs := fstest.MapFS{league.StakesFile: &fstest.MapFile{Data: []byte("one\ntwo\n")}}
		if _, err := league.LoadStakes(fs); err == nil || !strings.Contains(err.Error(), "2 stakes, want 40-200") {
			t.Errorf("err %v", err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		if _, err := league.LoadStakes(fstest.MapFS{}); err == nil {
			t.Error("no error for a missing file")
		}
	})
	t.Run("every problem", func(t *testing.T) {
		_, err := league.LoadStakes(file("A.", "B."))
		if err == nil || strings.Count(err.Error(), "capital letter") != 2 || strings.Count(err.Error(), "full stop") != 2 {
			t.Errorf("err %v", err)
		}
	})
}

// layoutOf is leagues × divisions of the given sizes, teams named t01...
func layoutOf(leagues int, sizes ...int) league.Structure {
	var s league.Structure
	n := 0
	for l := range leagues {
		lg := league.League{ID: fmt.Sprintf("L%d", l+1)}
		for d, size := range sizes {
			div := league.Division{ID: fmt.Sprintf("L%d-D%d", l+1, d+1), LeagueID: lg.ID}
			for range size {
				n++
				div.Teams = append(div.Teams, fmt.Sprintf("t%02d", n))
			}
			lg.Divisions = append(lg.Divisions, div)
		}
		s.Leagues = append(s.Leagues, lg)
	}
	return s
}

// checkGrievances checks the AC's invariants: within each division every
// team (of two or more) is a plaintiff once and a defendant once, never
// against itself, the pairs form one cycle through the division, and no
// stake repeats.
func checkGrievances(t *testing.T, layout league.Structure, gs []league.Grievance, stakes []string) {
	t.Helper()
	sues := map[string]string{}
	named := map[string]bool{}
	used := map[int]bool{}
	for _, g := range gs {
		if g.Plaintiff == g.Defendant {
			t.Fatalf("%s sues itself", g.Plaintiff)
		}
		if layout.DivisionOf(g.Plaintiff) != layout.DivisionOf(g.Defendant) {
			t.Fatalf("%s sues %s, outside its division", g.Plaintiff, g.Defendant)
		}
		if _, dup := sues[g.Plaintiff]; dup || named[g.Defendant] {
			t.Fatalf("%s or %s twice", g.Plaintiff, g.Defendant)
		}
		sues[g.Plaintiff], named[g.Defendant] = g.Defendant, true
		if used[g.StakesIndex] || stakes[g.StakesIndex] != g.Stakes {
			t.Fatalf("stake %d (%q) repeats or doesn't match", g.StakesIndex, g.Stakes)
		}
		used[g.StakesIndex] = true
	}
	for _, l := range layout.Leagues {
		for _, d := range l.Divisions {
			if len(d.Teams) < 2 {
				if _, ok := sues[d.Teams[0]]; ok {
					t.Fatalf("a division of one filed a grievance")
				}
				continue
			}
			// Following plaintiff → defendant visits the whole division once.
			seen := map[string]bool{}
			at := d.Teams[0]
			for range d.Teams {
				seen[at] = true
				at = sues[at]
			}
			if at != d.Teams[0] || len(seen) != len(d.Teams) {
				t.Fatalf("division %s: not one cycle", d.ID)
			}
		}
	}
}

func TestFileGrievancesProperties(t *testing.T) {
	stakes := make([]string, 200)
	for i := range stakes {
		stakes[i] = fmt.Sprintf("stake %d", i)
	}
	seeds := 1000
	if testing.Short() {
		seeds = 100
	}
	for size := 1; size <= 8; size++ {
		layout := layoutOf(2, size, size)
		for seed := range uint64(seeds) {
			gs, err := league.FileGrievances(layout, seed, stakes)
			if err != nil {
				t.Fatal(err)
			}
			if want := 4 * size; size > 1 && len(gs) != want || size == 1 && len(gs) != 0 {
				t.Fatalf("size %d seed %d: %d grievances", size, seed, len(gs))
			}
			checkGrievances(t, layout, gs, stakes)
		}
	}
}

// The 20-team league files 20 Grievances; the same seed gives the same
// pairs and stakes, and another seed others.
func TestFileGrievancesLeague(t *testing.T) {
	stakes := loadStakes(t)
	layout := layoutOf(2, 5, 5)
	a, err := league.FileGrievances(layout, 7, stakes)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 20 {
		t.Fatalf("%d grievances, want 20", len(a))
	}
	checkGrievances(t, layout, a, stakes)
	b, _ := league.FileGrievances(layout, 7, stakes)
	if !slices.Equal(a, b) {
		t.Error("the same seed filed different grievances")
	}
	c, _ := league.FileGrievances(layout, 8, stakes)
	if slices.Equal(a, c) {
		t.Error("another seed filed the same grievances")
	}
	// Teams are sorted before the shuffle: the stored order doesn't matter.
	shuffled := layoutOf(2, 5, 5)
	for _, l := range shuffled.Leagues {
		for _, d := range l.Divisions {
			slices.Reverse(d.Teams)
		}
	}
	if d, _ := league.FileGrievances(shuffled, 7, stakes); !slices.Equal(a, d) {
		t.Error("the division's stored order changed the grievances")
	}
	// Two teams sue each other.
	two, _ := league.FileGrievances(layoutOf(1, 2), 7, stakes)
	if len(two) != 2 || two[0].Plaintiff != two[1].Defendant || two[1].Plaintiff != two[0].Defendant {
		t.Errorf("two teams: %+v", two)
	}
	// More grievances than stakes is an error.
	if _, err := league.FileGrievances(layout, 7, stakes[:19]); err == nil {
		t.Error("20 grievances from 19 stakes")
	}
}

// The worked example: a division shuffled to [c, a, e, b, d] files
// c v a, a v e, e v b, b v d, d v c: team k sues team k+1, the last the first.
func TestFileGrievancesWorkedExample(t *testing.T) {
	stakes := loadStakes(t)
	layout := league.Structure{Leagues: []league.League{{ID: "L", Divisions: []league.Division{{ID: "D", Teams: []string{"a", "b", "c", "d", "e"}}}}}}
	gs, err := league.FileGrievances(layout, 11, stakes)
	if err != nil {
		t.Fatal(err)
	}
	// The plaintiffs in filing order are the shuffled order; each sues the next.
	for k, g := range gs {
		if next := gs[(k+1)%len(gs)].Plaintiff; g.Defendant != next {
			t.Errorf("%s sues %s, want %s (the next in the shuffled order)", g.Plaintiff, g.Defendant, next)
		}
	}
}

// CreateSeason files the Grievances in its transaction, and filing them
// moves no game: the schedule for a seed is identical with and without
// Stakes.
func TestCreateSeasonFilesGrievances(t *testing.T) {
	ctx := context.Background()
	stakes := loadStakes(t)
	create := func(withStakes []string) (*store.Store, league.SeasonID) {
		st := storetest.New(t)
		storetest.LeagueShaped(t, st, 6, 2, 1)
		id, err := league.CreateSeason(ctx, st, league.Dev(), league.CreateOptions{
			RosterFrom: storetest.Season, Scheduler: league.ScheduleWith(schedule.Games, nil), Stakes: withStakes,
		})
		if err != nil {
			t.Fatal(err)
		}
		return st, id
	}
	games := func(st *store.Store, id string) string {
		rows, err := st.ReadDB().Query(`SELECT id, game_day, scheduled_at, away_team_id, home_team_id, seed FROM games WHERE season_id = ? ORDER BY id`, id)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var gid, sched, away, home string
			var day, seed int64
			if err := rows.Scan(&gid, &day, &sched, &away, &home, &seed); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintln(&b, gid, day, sched, away, home, seed)
		}
		return b.String()
	}
	with, id := create(stakes)
	without, id2 := create(nil)
	if a, b := games(with, id), games(without, id2); a != b || a == "" {
		t.Error("filing grievances changed the schedule")
	}
	gs, err := with.SeasonGrievances(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 6 {
		t.Fatalf("%d grievances, want 6", len(gs))
	}
	for _, g := range gs {
		if g.Verdict != nil || g.PlaintiffWins+g.DefendantWins != 0 || g.Remaining == 0 || g.Plaintiff.Abbrev == "" || g.Defendant.Colors[0] == "" {
			t.Errorf("%+v", g)
		}
	}
	if none, err := without.SeasonGrievances(ctx, id2); err != nil || len(none) != 0 {
		t.Errorf("without stakes: %d grievances (%v)", len(none), err)
	}
}

// The Audit's verdicts (E21.2): upheld only when the plaintiff won more of
// the pair's final season games; a 6-6 series is dismissed, failed and
// unplayed games count for neither side, and deciding twice changes
// nothing.
func TestDecideGrievances(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	teams := storetest.LeagueShaped(t, st, 4, 1, 1)
	a, b, c, d := teams[0], teams[1], teams[2], teams[3]
	w := st.WriteDB()
	if _, err := w.Exec(`INSERT INTO seasons (id, name, config, status, number) VALUES ('S1', 'Season 1', '{}', 'running', 1)`); err != nil {
		t.Fatal(err)
	}
	for i, g := range [][2]string{{a, b}, {b, a}, {c, d}, {d, c}} {
		if _, err := w.Exec(`INSERT INTO grievances (season_id, plaintiff_id, defendant_id, stakes, stakes_index) VALUES ('S1', ?, ?, 'the good stapler', ?)`, g[0], g[1], i); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	game := func(away, home, status string, as, hs int) {
		n++
		if _, err := w.Exec(`INSERT INTO games (id, season_id, kind, away_team_id, home_team_id, status, seed, engine_version, schema_version, setup_snapshot, away_score, home_score)
VALUES (?, 'S1', 'season', ?, ?, ?, 1, 't', 1, '{}', ?, ?)`, fmt.Sprintf("G%03d", n), away, home, status, as, hs); err != nil {
			t.Fatal(err)
		}
	}
	// a beats b 7-6 (wins home and away); b's failed and scheduled games
	// would make it 7-8 if they counted.
	for i := range 7 {
		if i%2 == 0 {
			game(a, b, "final", 5, 2)
		} else {
			game(b, a, "final", 1, 3)
		}
	}
	for range 6 {
		game(b, a, "final", 4, 0)
	}
	game(b, a, "failed", 9, 0)
	game(a, b, "scheduled", 0, 9)
	// c and d split 6-6.
	for range 6 {
		game(c, d, "final", 3, 1)
		game(c, d, "final", 1, 3)
	}
	// A game against another team doesn't count.
	game(a, c, "final", 9, 0)

	at := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	verdicts := func() map[string]string {
		out := map[string]string{}
		rows, err := st.ReadDB().Query(`SELECT plaintiff_id, verdict, decided_at FROM grievances WHERE season_id = 'S1'`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var p, v, when string
			if err := rows.Scan(&p, &v, &when); err != nil {
				t.Fatal(err)
			}
			out[p] = v + " " + when
		}
		return out
	}
	decide := func(now time.Time) int {
		var got int
		if err := st.WriteTx(ctx, func(q *db.Queries) error {
			var err error
			got, err = league.DecideGrievances(ctx, q, "S1", now)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := decide(at); got != 4 {
		t.Errorf("decided %d, want 4", got)
	}
	when := " 2026-12-19T09:00:00Z"
	want := map[string]string{a: "upheld" + when, b: "dismissed" + when, c: "dismissed" + when, d: "dismissed" + when}
	if got := verdicts(); !maps.Equal(got, want) {
		t.Errorf("verdicts %v, want %v", got, want)
	}
	if got := decide(at.Add(time.Hour)); got != 0 {
		t.Errorf("deciding again decided %d", got)
	}
	if got := verdicts(); !maps.Equal(got, want) {
		t.Errorf("after deciding again %v, want %v", got, want)
	}
}
