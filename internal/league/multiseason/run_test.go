package multiseason_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	ms "baseball-sim/internal/calibration/multiseason"
	"baseball-sim/internal/league/multiseason"
	"baseball-sim/internal/store"
)

var (
	envOnce sync.Once
	envVal  multiseason.Env
	envErr  error
)

// devEnv is the repo's content with the 6-team dev league.
func devEnv(t *testing.T) multiseason.Env {
	t.Helper()
	envOnce.Do(func() {
		envVal, envErr = multiseason.LoadEnv(multiseason.Paths{
			ContentDir: "../../../content", SimConfig: "../../../config/sim.yaml", Ratings: "../../../config/ratings.yaml",
			League: "../../../config/league.dev.yaml", Cycle: "../../../config/cycle.default.yaml",
		})
	})
	if envErr != nil {
		t.Fatal(envErr)
	}
	return envVal
}

// seed 2 on the dev league: glamwave-sequins wins seasons 1, 2 and 4, and
// the Hopper takes it at season 4's Reveal (with the offseason on or off).
var seed2 = uint64(2)

func run(t *testing.T, n, workers int, offseason bool, dbPath string) *ms.Report {
	t.Helper()
	r, err := multiseason.Run(context.Background(), devEnv(t), multiseason.Options{
		Seed: &seed2, Seasons: n, Offseason: offseason, Workers: workers, DBPath: dbPath,
		SeasonConfig: []byte("gamesPerTeam: 10\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func jsonOf(t *testing.T, r *ms.Report) string {
	t.Helper()
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Four seasons of the dev league with the full offseason: every section is
// filled from the database, and the report is the same with 1 and 4
// workers.
func TestRun(t *testing.T) {
	n := 4
	if testing.Short() {
		n = 2
	}
	one := run(t, n, 1, true, "")
	if len(one.PerSeason) != n || one.Teams != 6 || one.Seed != 2 || one.LeagueFile != "league.dev.yaml" || !one.Offseason {
		t.Fatalf("report %+v", one)
	}
	for _, s := range one.PerSeason {
		if s.Games != 30 || s.Champion == "" || s.ChampionW+s.ChampionL != 10 || len(s.Crowns) != 6 ||
			s.Offense["runs_per_team_game"] < 2 || s.Offense["ba"] < 0.15 || s.QualitySD <= 0 || s.QualityGap <= 0 || s.WinPctSD <= 0 ||
			s.BatHitting < 30 || s.BatHitting > 70 || s.BatFielding < 30 || s.BatFielding > 70 || s.Pitching < 30 || s.Pitching > 70 {
			t.Errorf("season %+v", s)
		}
	}
	drawn, candidates := 0, 0
	for _, it := range one.Items {
		drawn += it.Drawn
		candidates += it.Candidate
		if it.NoEffect > it.Drawn || it.Drawn > it.Candidate {
			t.Errorf("item %+v", it)
		}
	}
	// one draw per team per Reveal, the Hoppered team excepted
	if want := 6*n - resets(one); drawn != want || candidates < drawn {
		t.Errorf("drawn %d (want %d), candidates %d", drawn, want, candidates)
	}
	cats := 0
	for _, c := range one.Categories {
		cats += c.N
	}
	// E22.3: raises in every group order, some to the pitchers
	raised, toPitchers := 0, 0
	for _, g := range one.Raises {
		raised += g.Batters + g.Pitchers
		toPitchers += g.Pitchers
	}
	if len(one.Raises) != 5 || one.Raises[0].Group != "Hitting" || one.Raises[4].Group != "General" || raised == 0 || toPitchers == 0 {
		t.Errorf("raises %+v", one.Raises)
	}
	if cats == 0 || len(one.TeamAbilities) == 0 || len(one.CapViolations) != 0 {
		t.Errorf("categories %d, team abilities %+v, caps %v", cats, one.TeamAbilities, one.CapViolations)
	}
	if !testing.Short() {
		if s := one.PerSeason[3]; s.HopperTeam != "glamwave-sequins" || s.Crowns["glamwave-sequins"] != 3 {
			t.Errorf("season 4: %+v", s)
		}
		four := run(t, n, 4, true, "")
		if a, b := jsonOf(t, one), jsonOf(t, four); a != b {
			t.Errorf("--workers 1 and 4 differ:\n%s\n%s", a, b)
		}
	}
}

func resets(r *ms.Report) int {
	n := 0
	for _, s := range r.PerSeason {
		if s.HopperTeam != "" {
			n++
		}
	}
	return n
}

// The baseline runs the closes and the Hopper only: crowns and resets
// match the full run's season by season while the champions are the same,
// and no categories, items, Settlements, gear moves or team abilities
// appear.
func TestRunBaseline(t *testing.T) {
	if testing.Short() {
		t.Skip("4 seasons")
	}
	r := run(t, 4, 0, false, "")
	if r.Offseason || len(r.Items) != 0 || len(r.Categories) != 0 || len(r.Settlements) != 0 || len(r.TeamAbilities) != 0 || len(r.Gear) != 0 ||
		len(r.Raises) != 0 || r.PerSeason[0].Pitching == 0 {
		t.Errorf("baseline firing: items %d, categories %v, settlements %v, team abilities %v, gear %v",
			len(r.Items), r.Categories, r.Settlements, r.TeamAbilities, r.Gear)
	}
	for _, m := range r.GearMoves {
		if !strings.HasSuffix(m.ID, "(hopper)") {
			t.Errorf("baseline gear move %+v", m)
		}
	}
	if s := r.PerSeason[3]; s.HopperTeam != "glamwave-sequins" {
		t.Errorf("baseline season 4: %+v", s)
	}
}

// A ledger row raising an attribute to its generated value + 16 is a cap
// violation naming the player and the season.
func TestCheckCaps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.db")
	run(t, 1, 0, true, path)
	ctx := context.Background()
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	got, err := multiseason.CheckCaps(ctx, st.ReadDB(), "S1", 1)
	if err != nil || len(got) != 0 {
		t.Fatalf("a clean run: %v, %v", got, err)
	}

	var player, team, attrs string
	if err := st.ReadDB().QueryRow(`SELECT re.player_id, re.team_id, v.attrs FROM roster_entries re
JOIN player_attributes v ON v.player_id = re.player_id AND v.version = 1
WHERE re.season_id = 'exhibition' AND json_extract(v.attrs, '$.Contact') <= 80 ORDER BY re.player_id LIMIT 1`).Scan(&player, &team, &attrs); err != nil {
		t.Fatal(err)
	}
	var gen map[string]int
	if err := json.Unmarshal([]byte(attrs), &gen); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(map[string]any{"attrs": map[string]int{"Contact": gen["Contact"]}})
	after, _ := json.Marshal(map[string]any{"attrs": map[string]int{"Contact": gen["Contact"] + 16}})
	if _, err := st.WriteDB().Exec(`INSERT INTO offseason_changes (season_id, seq, reveal_order, team_id, source, item_id, kind, player_id, before, after, revealed_at)
VALUES ('S1', 9999, 1, ?, 'item', NULL, 'attributes', ?, ?, ?, '2026-01-11T12:00:00Z')`, team, player, string(before), string(after)); err != nil {
		t.Fatal(err)
	}
	got, err = multiseason.CheckCaps(ctx, st.ReadDB(), "S1", 1)
	if err != nil || len(got) != 1 || !strings.Contains(got[0], "season 1: player "+player+": Contact raised") {
		t.Fatalf("violations %v, %v", got, err)
	}
	r := &ms.Report{PerSeason: []ms.Season{{Number: 1, Offense: map[string]float64{"runs_per_team_game": 4.5}}}, CapViolations: got}
	gate, err := ms.LoadGate("../../../config/multiseason.yaml")
	if err != nil {
		t.Fatal(err)
	}
	ms.Evaluate(r, gate)
	if r.Pass || r.Verdict != ms.StatusFail {
		t.Errorf("a cap violation must fail the gate: %+v", r.Gate)
	}
}

// A database path that already exists is refused: a run never writes into
// someone's database.
func TestRunRefusesAnExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "taken.db")
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	_, err = multiseason.Run(context.Background(), devEnv(t), multiseason.Options{Seasons: 1, DBPath: path})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("err %v", err)
	}
}

// One 10-game season of the dev league with the full offseason, from an
// empty database: seeding, 30 games, the close, the Audit and the Reveal.
func BenchmarkSeason(b *testing.B) {
	t := &testing.T{}
	env := devEnv(t)
	for range b.N {
		if _, err := multiseason.Run(context.Background(), env, multiseason.Options{
			Seed: &seed2, Seasons: 1, Offseason: true, SeasonConfig: []byte("gamesPerTeam: 10\n"),
		}); err != nil {
			b.Fatal(err)
		}
	}
}
