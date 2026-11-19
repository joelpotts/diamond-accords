package schedule

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseball-sim/internal/league"
)

var update = flag.Bool("update", false, "rewrite testdata/dev.seed1.golden")

func TestDefaultSeason(t *testing.T) {
	cfg := league.Default()
	sch, rep, s := generate(t, cfg)
	if len(sch.Games) != 1140 || sch.GameDays != 114 {
		t.Fatalf("%d games over %d game-days, want 1140 over 114", len(sch.Games), sch.GameDays)
	}
	perDay := map[int]int{}
	played, home := map[string]int{}, map[string]int{}
	for _, g := range sch.Games {
		perDay[g.GameDay]++
		played[g.Home]++
		played[g.Away]++
		home[g.Home]++
	}
	for d := 1; d <= 114; d++ {
		if perDay[d] != 10 {
			t.Fatalf("game-day %d has %d games, want 10", d, perDay[d])
		}
	}
	for _, id := range s.Teams() {
		if played[id] != 114 || home[id] != 57 {
			t.Errorf("%s plays %d games, %d at home; want 114 and 57", id, played[id], home[id])
		}
	}
	// the soft constraints: the report lists the values
	if rep.LongestRoadTrip > 10 || rep.LongestHomeStand > 10 || rep.BackToBackSeries != 0 {
		t.Errorf("road trip %d, home stand %d, back to back %d", rep.LongestRoadTrip, rep.LongestHomeStand, rep.BackToBackSeries)
	}
	// 12 or more against a division rival, 6 or more against the rest of the
	// league, 3 or more across leagues: ordered, as the weights are
	if rep.Division.Min < rep.League.Max || rep.League.Min < rep.Interleague.Max {
		t.Errorf("pair games not ordered: division %v, league %v, interleague %v", rep.Division, rep.League, rep.Interleague)
	}
	t.Logf("\n%s", rep)
}

func TestSeasonsAcrossConfigs(t *testing.T) {
	tests := []struct {
		name                        string
		teams, leagues, divs, games int
		seeds                       int
	}{
		{"default 20×114", 20, 2, 2, 114, 20},
		{"the old default 30×162", 30, 2, 3, 162, 10},
		{"dev 6×20", 6, 2, 1, 20, 60},
		{"12×60", 12, 2, 2, 60, 40},
		{"4×10 one division", 4, 1, 1, 10, 40},
		{"10×30", 10, 2, 1, 30, 40},
		{"odd 5×16", 5, 1, 1, 16, 40},
		{"odd 7×12", 7, 1, 1, 12, 40},
		{"odd 9×16", 9, 1, 1, 16, 40},
		{"odd 5×20 (an off stretch of three)", 5, 1, 1, 20, 40},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig(t, tt.teams, tt.leagues, tt.divs, tt.games)
			for seed := 1; seed <= tt.seeds; seed++ {
				cfg.Seed = league.Seed(seed)
				sch, rep, _ := generate(t, cfg)
				lo, hi := rep.Home.Min, rep.Home.Max
				if 2*lo < tt.games-2 || 2*hi > tt.games+2 {
					t.Fatalf("seed %d: home games %d to %d of %d", seed, lo, hi, tt.games)
				}
				if rep.LongestRoadTrip > 10 || rep.LongestHomeStand > 10 || rep.BackToBackSeries != 0 {
					t.Fatalf("seed %d: road trip %d, home stand %d, back to back %d", seed, rep.LongestRoadTrip, rep.LongestHomeStand, rep.BackToBackSeries)
				}
				if len(sch.Games) != cfg.TotalGames() {
					t.Fatalf("seed %d: %d games, want %d", seed, len(sch.Games), cfg.TotalGames())
				}
			}
		})
	}
}

// meanGames is the average number of games per pair of the kind (division,
// league or interleague), over all pairs.
func meanGames(sch Schedule, s league.Structure) (div, lg, inter float64) {
	type pair struct{ a, b string }
	games := map[pair]int{}
	for _, g := range sch.Games {
		a, b := g.Home, g.Away
		if a > b {
			a, b = b, a
		}
		games[pair{a, b}]++
	}
	leagueOf := map[string]string{}
	divOf := map[string]string{}
	for _, l := range s.Leagues {
		for _, d := range l.Divisions {
			for _, t := range d.Teams {
				leagueOf[t], divOf[t] = l.ID, d.ID
			}
		}
	}
	var sum, count [3]int
	teams := s.Teams()
	for i, a := range teams {
		for _, b := range teams[i+1:] {
			k := 2
			switch {
			case divOf[a] == divOf[b]:
				k = 0
			case leagueOf[a] == leagueOf[b]:
				k = 1
			}
			p := pair{min(a, b), max(a, b)}
			sum[k] += games[p]
			count[k]++
		}
	}
	mean := func(k int) float64 {
		if count[k] == 0 {
			return -1
		}
		return float64(sum[k]) / float64(count[k])
	}
	return mean(0), mean(1), mean(2)
}

func TestDivisionRivalsMeetMost(t *testing.T) {
	for _, cfg := range []league.SeasonConfig{league.Default(), league.Dev(), testConfig(t, 12, 2, 2, 60)} {
		sch, _, s := generate(t, cfg)
		div, lg, inter := meanGames(sch, s)
		t.Logf("%d teams: division %.1f, league %.1f, interleague %.1f games per pair", cfg.Teams, div, lg, inter)
		if lg >= 0 && div < lg || inter >= 0 && lg >= 0 && lg < inter || lg < 0 && div < inter {
			t.Errorf("%d teams: division %.1f, league %.1f, interleague %.1f", cfg.Teams, div, lg, inter)
		}
	}
}

func TestOddLeague(t *testing.T) {
	cfg := testConfig(t, 5, 1, 1, 16)
	sch, rep, _ := generate(t, cfg)
	if sch.GameDays != 20 || len(sch.Games) != 40 {
		t.Fatalf("%d games over %d game-days, want 40 over 20", len(sch.Games), sch.GameDays)
	}
	// Two games a day among five teams: exactly one team is off each day
	// (Validate checks the count), and none for more than two days running.
	if rep.LongestOffRun < 1 || rep.LongestOffRun > 2 {
		t.Errorf("longest off run %d days, want 1 or 2", rep.LongestOffRun)
	}
	for _, ts := range rep.Teams {
		if ts.Games != 16 {
			t.Errorf("%s plays %d games, want 16", ts.Team, ts.Games)
		}
	}

	// 5 × 20 needs 25 game-days, which no run of two-game blocks adds up to,
	// so one off stretch per team is three days: still valid, and reported.
	_, rep, _ = generate(t, testConfig(t, 5, 1, 1, 20))
	if rep.LongestOffRun != 3 {
		t.Errorf("5×20: longest off run %d, want 3", rep.LongestOffRun)
	}
}

func TestDeterminism(t *testing.T) {
	// The dev season uses two series lengths, so it also catches code that
	// walks them in map order.
	for _, cfg := range []league.SeasonConfig{league.Default(), league.Dev()} {
		first, _, _ := generate(t, cfg)
		for range 5 {
			again, _, _ := generate(t, cfg)
			if again.Hash() != first.Hash() {
				t.Fatalf("%d teams, same seed, hashes %s and %s", cfg.Teams, first.Hash(), again.Hash())
			}
		}
		cfg.Seed++
		other, _, _ := generate(t, cfg)
		if other.Hash() == first.Hash() {
			t.Errorf("%d teams: seeds %d and %d give the same schedule", cfg.Teams, cfg.Seed-1, cfg.Seed)
		}
	}
}

// The dev season at seed 1 is the golden schedule. Changing the generator
// changes it (and every schedule): review the diff, then
//
//	go test ./internal/league/schedule -run Golden -update
func TestGolden(t *testing.T) {
	sch, _, _ := generate(t, league.Dev())
	var b strings.Builder
	fmt.Fprintf(&b, "hash %s\n", sch.Hash())
	for _, g := range sch.Games {
		fmt.Fprintf(&b, "day %2d  %s @ %s  series %2d game %d\n", g.GameDay, g.Away, g.Home, g.SeriesID, g.GameInSeries)
	}
	path := filepath.Join("testdata", "dev.seed1.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if string(want) != b.String() {
		t.Errorf("the dev schedule changed; run with -update after reviewing the diff.\nhash now %s, golden %s", sch.Hash(), strings.SplitN(string(want), "\n", 2)[0])
	}
}

func TestStreakLimitsAreSoft(t *testing.T) {
	cfg := league.Default()
	s := testStructure(t, cfg)
	// A road trip of a single series cannot be kept: the best attempt is
	// returned, still valid, and the report says what it came to.
	sch, rep, err := GenerateWith(cfg, s, Options{MaxRoadTrip: 3, MaxAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	if v := Validate(sch, cfg, s); len(v) > 0 {
		t.Fatal(v[0])
	}
	if rep.LongestRoadTrip <= 3 {
		t.Errorf("longest road trip %d: the limit of 3 cannot hold with 3-game series", rep.LongestRoadTrip)
	}
}

func TestGenerateRefuses(t *testing.T) {
	cfg := league.Default()
	s := testStructure(t, cfg)

	bad := cfg
	bad.Teams = 31
	if _, _, err := Generate(bad, s); err == nil || !strings.Contains(err.Error(), "invalid config") {
		t.Errorf("invalid config: %v", err)
	}

	small := testConfig(t, 6, 2, 1, 20)
	if _, _, err := Generate(small, s); err == nil || !strings.Contains(err.Error(), "leagues") && !strings.Contains(err.Error(), "divisions") {
		t.Errorf("structure of another shape: %v", err)
	}

	// 5 × 18: every team plays 18 games, but 18 is not a multiple of 4, so
	// one team cannot sit out every game-day.
	odd := testConfig(t, 5, 1, 1, 18)
	if _, _, err := Generate(odd, testStructure(t, odd)); err == nil || !strings.Contains(err.Error(), "multiple of 4") {
		t.Errorf("odd league: %v", err)
	}

	// 16 teams × 39 games: an odd number of games made of 2-, 3- and 4-game
	// series can't split evenly into home and away for everyone, and every
	// attempt fails; it says so after bounded attempts rather than looping.
	hard := testConfig(t, 16, 1, 1, 39)
	if _, _, err := Generate(hard, testStructure(t, hard)); err == nil || !strings.Contains(err.Error(), "25 attempts") || !strings.Contains(err.Error(), "an even number of games per team") {
		t.Errorf("16 × 39: %v", err)
	}
}

// Leagues that need the fallbacks: few blocks of a length (6 teams in
// divisions of 3, 10 games: two blocks of 3, which the weights would put in
// a triangle), an odd number of 3-game series (12 × 9), and a team whose
// one division rival takes more than half its blocks (4 teams, divisions of
// 2), where back-to-back series can't be avoided and are reported.
func TestSmallAndAwkwardLeagues(t *testing.T) {
	for _, tt := range []struct{ teams, leagues, divs, games int }{{6, 2, 1, 10}, {6, 1, 2, 8}, {12, 2, 2, 9}, {4, 2, 1, 12}, {2, 1, 1, 10}} {
		cfg := testConfig(t, tt.teams, tt.leagues, tt.divs, tt.games)
		for seed := 1; seed <= 5; seed++ {
			cfg.Seed = league.Seed(seed)
			generate(t, cfg) // fails the test on an error or a hard violation
		}
	}
	_, rep, _ := generate(t, testConfig(t, 2, 1, 1, 10))
	if rep.BackToBackSeries == 0 {
		t.Error("two teams play nobody else, yet no back-to-back series were reported")
	}
}

func BenchmarkGenerateDefault(b *testing.B) {
	cfg := league.Default()
	s := testStructure(b, cfg)
	b.ResetTimer()
	for i := range b.N {
		cfg.Seed = league.Seed(i + 1)
		if _, _, err := Generate(cfg, s); err != nil {
			b.Fatal(err)
		}
	}
}

// Every league of 2 to 16 teams, in every shape that divides evenly, with
// 4 to 40 games per team, schedules, except where it can't: an odd league
// whose game-days can't be split into series of the allowed lengths (5 × 4
// is 5 game-days: one each), or an odd number of games per team in an even
// league, which can't always split into home and away for everyone.
func TestManyLeagueShapes(t *testing.T) {
	if testing.Short() {
		t.Skip("schedules about 1,100 leagues")
	}
	tried, failed := 0, 0
	for teams := 2; teams <= 16; teams++ {
		for leagues := 1; leagues <= 2; leagues++ {
			for divs := 1; divs <= 3; divs++ {
				if teams%(leagues*divs) != 0 {
					continue
				}
				for games := 4; games <= 40; games++ {
					if teams*games%2 != 0 || teams%2 == 1 && games%(teams-1) != 0 {
						continue // invalid: E11.1 or Generate refuses these up front
					}
					cfg := testConfig(t, teams, leagues, divs, games)
					tried++
					_, _, err := Generate(cfg, testStructure(t, cfg))
					switch {
					case err == nil:
					case teams%2 == 1 && strings.Contains(err.Error(), "cannot be split into series"):
					case teams%2 == 0 && games%2 == 1 && strings.Contains(err.Error(), "an even number of games per team"):
						failed++
					default:
						t.Errorf("%d teams (%d×%d), %d games: %v", teams, leagues, divs, games, err)
					}
				}
			}
		}
	}
	t.Logf("%d leagues, %d with an odd number of games couldn't balance home and away", tried, failed)
	if failed*20 > tried {
		t.Errorf("%d of %d leagues failed", failed, tried)
	}
}
