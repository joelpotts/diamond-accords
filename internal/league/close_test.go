package league_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/standings"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

func repoSky(t *testing.T) []league.SkyColor {
	t.Helper()
	sky, err := league.LoadSkyColors(os.DirFS(filepath.Join(storetest.Root(t), "content")))
	if err != nil {
		t.Fatal(err)
	}
	return sky
}

// The story's worked example (season seed 42): a three-way tie at the top
// settled by head-to-head, a two-way tie at the bottom by the coin.
func TestFinalOrderWorkedExample(t *testing.T) {
	teams := []standings.Team{
		{ID: "helios-blackout", W: 72, L: 42}, {ID: "omnidyne-ironclads", W: 72, L: 42}, {ID: "gulp-city-snackhawks", W: 72, L: 42},
		{ID: "sanitron-scrubbers", W: 41, L: 73}, {ID: "petronix-robo-hounds", W: 41, L: 73},
	}
	for k := range 15 { // every other team has a record of its own: 70-44, 68-46, ... 42-72
		teams = append(teams, standings.Team{ID: fmt.Sprintf("team-%02d", k), W: 70 - 2*k, L: 44 + 2*k})
	}
	h2h := standings.HeadToHead{}
	series := func(a, b string, aw, bw int) {
		h2h[[2]string{a, b}] = standings.WL{W: aw, L: bw}
		h2h[[2]string{b, a}] = standings.WL{W: bw, L: aw}
	}
	series("helios-blackout", "omnidyne-ironclads", 7, 5)
	series("helios-blackout", "gulp-city-snackhawks", 6, 6)
	series("omnidyne-ironclads", "gulp-city-snackhawks", 8, 4)
	series("sanitron-scrubbers", "petronix-robo-hounds", 6, 6)

	got, err := league.FinalOrder(teams, h2h, 42)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 20 {
		t.Fatalf("%d places", len(got))
	}
	want := map[int]league.FinalPlace{
		1:  {TeamID: "helios-blackout", Rank: 1, W: 72, L: 42, Champion: true, Tiebreak: "head_to_head"},
		2:  {TeamID: "omnidyne-ironclads", Rank: 2, W: 72, L: 42, RunnerUp: true, Tiebreak: "head_to_head"},
		3:  {TeamID: "gulp-city-snackhawks", Rank: 3, W: 72, L: 42, Tiebreak: "head_to_head"},
		4:  {TeamID: "team-00", Rank: 4, W: 70, L: 44},
		19: {TeamID: "sanitron-scrubbers", Rank: 19, W: 41, L: 73, Tiebreak: "coin_flip"},
		20: {TeamID: "petronix-robo-hounds", Rank: 20, W: 41, L: 73, LastPlace: true, Tiebreak: "coin_flip"},
	}
	for _, p := range got {
		if w, ok := want[p.Rank]; ok && p != w {
			t.Errorf("rank %d: got %+v, want %+v", p.Rank, p, w)
		}
		if p.Rank > 3 && p.Rank < 19 && (p.Tiebreak != "" || p.Champion || p.RunnerUp || p.LastPlace) {
			t.Errorf("rank %d: %+v", p.Rank, p)
		}
	}

	// The sky: Helios's colours, index 0 (#FFC400), nearest Hazard Tape Yellow.
	sky := league.PickSky(42, "helios-blackout", []string{"#FFC400", "#1A1A1A"}, repoSky(t))
	if sky != (league.SkyColor{Name: "Hazard Tape Yellow", Hex: "#F7D117"}) {
		t.Errorf("sky %+v", sky)
	}
}

func TestFinalOrderTooFewTeams(t *testing.T) {
	if _, err := league.FinalOrder([]standings.Team{{ID: "a"}, {ID: "b"}}, nil, 1); !errors.Is(err, league.ErrTooFewTeams) {
		t.Fatalf("err %v", err)
	}
}

// Over many random leagues: the same result in any input order and on
// repeated runs, ranks 1..n, exactly one champion, runner-up and last place.
func TestFinalOrderProperties(t *testing.T) {
	n := 500
	if testing.Short() {
		n = 100
	}
	for seed := range uint64(n) {
		r := rand.New(rand.NewPCG(seed, 7))
		size := 3 + r.IntN(18)
		teams := make([]standings.Team, size)
		for i := range teams {
			w := r.IntN(6) // few distinct records: lots of ties
			teams[i] = standings.Team{ID: fmt.Sprintf("t%02d", i), W: w, L: 5 - w}
		}
		h2h := standings.HeadToHead{}
		for i := range teams {
			for j := i + 1; j < len(teams); j++ {
				if r.IntN(3) == 0 {
					continue // never met
				}
				aw, bw := r.IntN(4), r.IntN(4)
				h2h[[2]string{teams[i].ID, teams[j].ID}] = standings.WL{W: aw, L: bw}
				h2h[[2]string{teams[j].ID, teams[i].ID}] = standings.WL{W: bw, L: aw}
			}
		}
		got, err := league.FinalOrder(teams, h2h, seed)
		if err != nil {
			t.Fatal(err)
		}
		shuffled := slices.Clone(teams)
		r.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		again, _ := league.FinalOrder(shuffled, h2h, seed)
		if !slices.Equal(got, again) {
			t.Fatalf("seed %d: depends on input order", seed)
		}
		var c, ru, lp int
		for i, p := range got {
			if p.Rank != i+1 {
				t.Fatalf("seed %d: rank %d at %d", seed, p.Rank, i)
			}
			if i > 0 && p.W*(got[i-1].W+got[i-1].L) > got[i-1].W*(p.W+p.L) {
				t.Fatalf("seed %d: %+v above %+v", seed, got[i-1], p)
			}
			c, ru, lp = c+b(p.Champion), ru+b(p.RunnerUp), lp+b(p.LastPlace)
		}
		if c != 1 || ru != 1 || lp != 1 || !got[0].Champion || !got[1].RunnerUp || !got[size-1].LastPlace {
			t.Fatalf("seed %d: flags %d %d %d", seed, c, ru, lp)
		}
	}
}

func b(x bool) int {
	if x {
		return 1
	}
	return 0
}

func TestRepoSkyColors(t *testing.T) {
	sky := repoSky(t)
	if len(sky) != 31 || sky[0].Name != "Warning-Light Red" || sky[30].Hex != "#F4F4F0" {
		t.Errorf("%d colours: %+v ... %+v", len(sky), sky[0], sky[len(sky)-1])
	}
}

func TestLoadSkyColorsValidation(t *testing.T) {
	var valid strings.Builder
	valid.WriteString("colors:\n")
	for i := range 12 {
		fmt.Fprintf(&valid, "  - { name: \"Colour %02d\", hex: \"#0000%02X\" }\n", i, i)
	}
	load := func(y string) error {
		_, err := league.LoadSkyColors(fstest.MapFS{"sky/colors.yaml": &fstest.MapFile{Data: []byte(y)}})
		return err
	}
	if err := load(valid.String()); err != nil {
		t.Fatalf("valid: %v", err)
	}
	for name, c := range map[string]struct{ old, new, want string }{
		"unknown key":    {`hex: "#000000" }`, `hex: "#000000", mood: calm }`, "field mood not found"},
		"short name":     {`"Colour 00"`, `"Hi"`, "color 1 (Hi): name has 2 characters"},
		"duplicate name": {`"Colour 01"`, `"COLOUR 00"`, "color 2 (COLOUR 00): name repeats color 1"},
		"bad hex":        {`"#000000"`, `"#00000g"`, "color 1 (Colour 00): hex \"#00000g\""},
		"duplicate hex":  {`"#000001"`, `"#000000"`, "color 2 (Colour 01): hex #000000 repeats color 1"},
		"too few":        {"  - { name: \"Colour 11\", hex: \"#00000B\" }\n", "", "11 colors, want at least 12"},
	} {
		y := strings.Replace(valid.String(), c.old, c.new, 1)
		if y == valid.String() {
			t.Fatalf("%s: the replacement didn't apply", name)
		}
		if err := load(y); err == nil || !strings.Contains(err.Error(), "sky/colors.yaml") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v (want %q)", name, err, c.want)
		}
	}
}

func TestPickSky(t *testing.T) {
	sky := []league.SkyColor{{"Ink", "#000000"}, {"Paper", "#FFFFFF"}, {"Also Ink", "#000000"}}
	if got := league.PickSky(1, "x", nil, sky); got.Name != "Ink" {
		t.Errorf("no colours: %+v", got)
	}
	if got := league.PickSky(1, "x", []string{"not a colour", "#101010"}, sky); got.Name != "Ink" {
		t.Errorf("first on a tie, bad colours skipped: %+v", got)
	}
	// Always one of the champion's own colours' nearest, never the palette's.
	for seed := range uint64(40) {
		got := league.PickSky(seed, "x", []string{"#FAFAFA"}, sky)
		if got.Name != "Paper" {
			t.Fatalf("seed %d: %+v", seed, got)
		}
	}
}

// closeEnv is a 6-team season in the database, ready to close.
type closeEnv struct {
	st               *store.Store
	a, b, c, d, e, f string // a, b, c tie on top; e, f at the bottom
	seasonID         string
	sky              []league.SkyColor
	closedAt         time.Time
	ctx              context.Context
}

func newCloseEnv(t *testing.T) *closeEnv {
	t.Helper()
	st := storetest.New(t)
	ids := storetest.LeagueShaped(t, st, 6, 2, 1)
	slices.Sort(ids)
	e := &closeEnv{st: st, seasonID: storetest.Season, sky: repoSky(t), ctx: context.Background(),
		closedAt: time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC)}
	e.a, e.b, e.c, e.d, e.e, e.f = ids[0], ids[1], ids[2], ids[3], ids[4], ids[5]
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := st.WriteDB().Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE seasons SET config = '{"seed":"42"}' WHERE id = ?`, e.seasonID)
	exec(`UPDATE teams SET crowns = 1, colors = '["#FFC400","#1A1A1A"]' WHERE id = ?`, e.a)
	// Records: a, b, c 10-5; d 8-7; e, f 4-11. Run differentials point the
	// other way (b and f far better than a and e): they must not matter.
	for _, r := range []struct {
		team         string
		w, l, rs, ra int64
	}{{e.a, 10, 5, 40, 60}, {e.b, 10, 5, 90, 20}, {e.c, 10, 5, 50, 50}, {e.d, 8, 7, 50, 50}, {e.e, 4, 11, 10, 99}, {e.f, 4, 11, 99, 10}} {
		if err := st.W.UpsertStanding(e.ctx, db.UpsertStandingParams{SeasonID: e.seasonID, TeamID: r.team, W: r.w, L: r.l, Rs: r.rs, Ra: r.ra, Last10: "[]"}); err != nil {
			t.Fatal(err)
		}
	}
	// Head-to-head: a 2-1 b, a 1-1 c, b 2-0 c (a and b 3-2, c 1-3; then a
	// over b), e 1-1 f. A failed and an aborted game (e "beat" f) don't count.
	n := 0
	game := func(away, home string, as, hs int64, status string) {
		n++
		id := fmt.Sprintf("G%02d", n)
		if err := st.W.CreateGame(e.ctx, db.CreateGameParams{ID: id, SeasonID: &e.seasonID, Kind: "season", AwayTeamID: away, HomeTeamID: home,
			Seed: int64(n), EngineVersion: "test", SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}"}); err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE games SET status = ?, away_score = ?, home_score = ? WHERE id = ?`, status, as, hs, id)
	}
	game(e.a, e.b, 3, 1, "final")
	game(e.b, e.a, 4, 2, "final")
	game(e.a, e.b, 5, 0, "final")
	game(e.a, e.c, 1, 0, "final")
	game(e.c, e.a, 2, 1, "final")
	game(e.b, e.c, 6, 1, "final")
	game(e.c, e.b, 0, 3, "final")
	game(e.e, e.f, 2, 1, "final")
	game(e.f, e.e, 2, 1, "final")
	game(e.e, e.f, 9, 0, "failed")
	game(e.e, e.f, 9, 0, "aborted")
	return e
}

func (e *closeEnv) deps() league.CloseDeps {
	return league.CloseDeps{Store: e.st, Sky: e.sky, Now: func() time.Time { return e.closedAt }}
}

func (e *closeEnv) crowns(t *testing.T, team string) int {
	t.Helper()
	var n int
	if err := e.st.ReadDB().QueryRow(`SELECT crowns FROM teams WHERE id = ?`, team).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *closeEnv) resultCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.st.ReadDB().QueryRow(`SELECT count(*) FROM season_results WHERE season_id = ?`, e.seasonID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCloseSeason(t *testing.T) {
	e := newCloseEnv(t)
	if err := league.CloseSeason(e.ctx, e.deps(), e.seasonID); err != nil {
		t.Fatal(err)
	}
	got, err := e.st.SeasonResults(e.ctx, e.seasonID)
	if err != nil {
		t.Fatal(err)
	}
	bottom := standings.CoinFlip(42)([]string{e.e, e.f})
	want := []store.SeasonResult{
		{TeamID: e.a, Rank: 1, W: 10, L: 5, Crowns: 2, Champion: true, Tiebreak: "head_to_head"},
		{TeamID: e.b, Rank: 2, W: 10, L: 5, RunnerUp: true, Tiebreak: "head_to_head"},
		{TeamID: e.c, Rank: 3, W: 10, L: 5, Tiebreak: "head_to_head"},
		{TeamID: e.d, Rank: 4, W: 8, L: 7},
		{TeamID: bottom[0], Rank: 5, W: 4, L: 11, Tiebreak: "coin_flip"},
		{TeamID: bottom[1], Rank: 6, W: 4, L: 11, LastPlace: true, Tiebreak: "coin_flip"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("results:\n got %+v\nwant %+v", got, want)
	}
	info, err := e.st.SeasonClose(e.ctx, e.seasonID)
	if err != nil {
		t.Fatal(err)
	}
	sky := league.PickSky(42, e.a, []string{"#FFC400", "#1A1A1A"}, e.sky)
	if info.ClosedAt != "2026-12-18T18:00:00Z" || info.SkyName != sky.Name || info.SkyHex != sky.Hex ||
		(sky.Name != "Hazard Tape Yellow" && sky.Name != "Total Blackout") {
		t.Errorf("close %+v, sky %+v", info, sky)
	}
	honours, err := e.st.TeamHonours(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if honours[e.a] != (store.Honours{Crowns: 2, Titles: 1}) || honours[e.b] != (store.Honours{}) {
		t.Errorf("honours %+v", honours)
	}

	// Closing again writes nothing: the crown went up exactly once.
	if err := league.CloseSeason(e.ctx, e.deps(), e.seasonID); err != nil {
		t.Fatal(err)
	}
	if e.crowns(t, e.a) != 2 || e.resultCount(t) != 6 {
		t.Errorf("after a second close: %d crowns, %d results", e.crowns(t, e.a), e.resultCount(t))
	}

	// The lock: a failed game of the closed season can't be replayed.
	if err := e.st.ResetFailedGame(e.ctx, "G10", "v"); !errors.Is(err, store.ErrSeasonClosed) {
		t.Errorf("replay after the close: %v", err)
	}

	// The next season sees these places; the first season has none.
	if _, err := e.st.WriteDB().Exec(`INSERT INTO seasons (id, name, config, status, previous_season_id) VALUES ('S2', 'S2', '{}', 'draft', ?)`, e.seasonID); err != nil {
		t.Fatal(err)
	}
	places, ok, err := e.st.PreviousSeasonPlaces(e.ctx, "S2")
	if err != nil || !ok || places != (store.Places{Champion: e.a, RunnerUp: e.b, LastPlace: bottom[1]}) {
		t.Errorf("previous places %+v %v %v", places, ok, err)
	}
	if _, ok, err := e.st.PreviousSeasonPlaces(e.ctx, e.seasonID); ok || err != nil {
		t.Errorf("first season: %v %v", ok, err)
	}
	if _, err := e.st.SeasonResults(e.ctx, "S2"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an open season's results: %v", err)
	}
}

func TestCloseSeasonNotOver(t *testing.T) {
	e := newCloseEnv(t)
	if err := e.st.W.CreateGame(e.ctx, db.CreateGameParams{ID: "LATE", SeasonID: &e.seasonID, Kind: "season", AwayTeamID: e.a, HomeTeamID: e.b,
		Seed: 99, EngineVersion: "test", SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}"}); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"scheduled", "in_progress"} {
		if _, err := e.st.WriteDB().Exec(`UPDATE games SET status = ? WHERE id = 'LATE'`, status); err != nil {
			t.Fatal(err)
		}
		if err := league.CloseSeason(e.ctx, e.deps(), e.seasonID); !errors.Is(err, league.ErrSeasonNotOver) {
			t.Fatalf("%s: %v", status, err)
		}
		if e.resultCount(t) != 0 || e.crowns(t, e.a) != 1 {
			t.Fatalf("%s: wrote something", status)
		}
	}
	// Aborted, it doesn't count, and the season closes.
	if _, err := e.st.WriteDB().Exec(`UPDATE games SET status = 'aborted' WHERE id = 'LATE'`); err != nil {
		t.Fatal(err)
	}
	if err := league.CloseSeason(e.ctx, e.deps(), e.seasonID); err != nil {
		t.Fatal(err)
	}
}

// A failure after the results are written leaves nothing behind.
func TestCloseSeasonIsAtomic(t *testing.T) {
	e := newCloseEnv(t)
	boom := errors.New("boom")
	league.SetCloseFault(func() error { return boom })
	t.Cleanup(func() { league.SetCloseFault(nil) })
	if err := league.CloseSeason(e.ctx, e.deps(), e.seasonID); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
	info, err := e.st.SeasonClose(e.ctx, e.seasonID)
	if err != nil {
		t.Fatal(err)
	}
	if e.resultCount(t) != 0 || e.crowns(t, e.a) != 1 || info != (store.SeasonCloseInfo{}) {
		t.Fatalf("left behind: %d results, %d crowns, %+v", e.resultCount(t), e.crowns(t, e.a), info)
	}
	league.SetCloseFault(nil)
	if err := league.CloseSeason(e.ctx, e.deps(), e.seasonID); err != nil {
		t.Fatal(err)
	}
}

// The close as the cycle's step (E18.2 in E16.4): it waits while games
// are left, then closes in the cycle's transaction with closed_at at the
// step's due time, and the next season's places point back at it.
func TestCycleRunsTheClose(t *testing.T) {
	e := newCycleEnv(t)
	c := e.cycle(league.CycleSteps{Close: league.CloseDeps{Sky: repoSky(t)}.Step()})
	ctx := context.Background()
	e.tick(t, c)
	ts := e.times(t, "S1")
	e.at(t, ts.AuditAt.Add(-time.Minute))
	e.tick(t, c) // games left: ErrSeasonNotOver, no results
	if got := e.state(t); got != "running S1" {
		t.Fatalf("state %s", got)
	}
	if _, err := e.st.SeasonResults(ctx, "S1"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("results before the games end: %v", err)
	}
	e.finish(t, "S1")
	e.tick(t, c)
	if got := e.state(t); got != "closed S1" {
		t.Fatalf("state %s", got)
	}
	results, err := e.st.SeasonResults(ctx, "S1")
	if err != nil || len(results) != 6 || !results[0].Champion || !results[5].LastPlace {
		t.Fatalf("results %+v %v", results, err)
	}
	info, _ := e.st.SeasonClose(ctx, "S1")
	if info.ClosedAt != ts.CloseAt.Format(time.RFC3339) || info.SkyName == "" {
		t.Errorf("close %+v, want closed at %s", info, ts.CloseAt.Format(time.RFC3339))
	}
	for _, at := range []time.Time{ts.AuditAt, ts.RevealAt, ts.NextSeasonAt} {
		e.at(t, at)
		e.tick(t, c)
	}
	places, ok, err := e.st.PreviousSeasonPlaces(ctx, "S2")
	if err != nil || !ok || places.Champion != results[0].TeamID {
		t.Errorf("S2's previous places %+v %v %v", places, ok, err)
	}
}
