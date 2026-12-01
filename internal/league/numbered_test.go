package league_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// E16.3: numbered seasons of the persistent league.

// monday is a Monday 00:00 UTC: the default season's first slot.
var monday = time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

func fileLeague(t *testing.T) (*store.Store, uint64, ratings.Weights) {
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
	f, err := gen.LoadLeagueFile(filepath.Join(root, "config", "league.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	st := storetest.New(t)
	if _, err := league.Boot(context.Background(), league.BootDeps{Store: st, File: f, FileHash: "h", Gen: gen.DefaultConfig(names), Weights: w}); err != nil {
		t.Fatal(err)
	}
	return st, f.Seed, w
}

func spec(seed uint64, n int, starts time.Time) league.NextSeasonSpec {
	return league.NextSeasonSpec{LeagueSeed: seed, Number: n, StartsAt: starts, Base: league.Default(),
		Scheduler: league.ScheduleWith(schedule.Games, nil)}
}

func count(t *testing.T, st *store.Store, query string, args ...any) int {
	t.Helper()
	var n int
	if err := st.ReadDB().QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// tableCounts are the rows a season creation writes.
func tableCounts(t *testing.T, st *store.Store) string {
	t.Helper()
	var out []string
	for _, table := range []string{"seasons", "roster_entries", "lineups", "games"} {
		out = append(out, fmt.Sprintf("%s=%d", table, count(t, st, "SELECT count(*) FROM "+table)))
	}
	return strings.Join(out, " ")
}

func TestSeasonSeedWorkedExample(t *testing.T) {
	for n, want := range map[int]uint64{1: 9753653949138151012, 2: 1675839773551203092, 3: 18108314484926185135} {
		if got := league.SeasonSeed(20261130, n); got != want {
			t.Errorf("season %d seed %d, want %d", n, got, want)
		}
	}
	if league.NumberedSeasonID(12) != "S12" {
		t.Error(league.NumberedSeasonID(12))
	}
}

func TestCreateNextSeason(t *testing.T) {
	st, seed, _ := fileLeague(t)
	ctx := context.Background()

	s1, err := league.CreateNextSeason(ctx, st, spec(seed, 1, monday))
	if err != nil {
		t.Fatal(err)
	}
	if s1.ID != "S1" || s1.Number != 1 || s1.Previous != "" || s1.Seed != league.SeasonSeed(seed, 1) || s1.Config.Name != "Season 1" {
		t.Fatalf("S1 %+v", s1)
	}
	row, err := st.R.GetSeason(ctx, "S1")
	if err != nil || row.Status != league.StatusScheduled || *row.Number != 1 || row.PreviousSeasonID != nil || row.Name != "Season 1" {
		t.Fatalf("S1 row %+v, %v", row, err)
	}
	if n := count(t, st, "SELECT count(*) FROM games WHERE season_id = 'S1'"); n != 1140 {
		t.Errorf("%d games", n)
	}
	if n := count(t, st, "SELECT count(*) FROM roster_entries WHERE season_id = 'S1' AND attributes_version IS NOT NULL AND snapshot IS NOT NULL"); n != 180 {
		t.Errorf("%d snapshotted roster entries", n)
	}
	var first, last string
	if err := st.ReadDB().QueryRow("SELECT min(scheduled_at), max(scheduled_at) FROM games WHERE season_id = 'S1'").Scan(&first, &last); err != nil {
		t.Fatal(err)
	}
	if first != "2026-12-07T00:00:00Z" || last != "2026-12-11T17:00:00Z" {
		t.Errorf("game-days %s to %s", first, last)
	}

	// Season 2 waits for season 1 to complete; season 3 is never next.
	before := tableCounts(t, st)
	for n, want := range map[int]string{2: "season 1 is scheduled, not completed", 3: "season 3 requested, the next is 2"} {
		if _, err := league.CreateNextSeason(ctx, st, spec(seed, n, monday.AddDate(0, 0, 7))); !errors.Is(err, league.ErrSeasonNumber) || !strings.Contains(err.Error(), want) {
			t.Errorf("season %d: %v", n, err)
		}
	}
	if after := tableCounts(t, st); after != before {
		t.Errorf("a refused season wrote: %s, was %s", after, before)
	}

	if err := league.SetStatus(ctx, st, "S1", league.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	s2, err := league.CreateNextSeason(ctx, st, spec(seed, 2, monday.AddDate(0, 0, 7)))
	if err != nil {
		t.Fatal(err)
	}
	row, _ = st.R.GetSeason(ctx, "S2")
	if s2.ID != "S2" || s2.Previous != "S1" || row.PreviousSeasonID == nil || *row.PreviousSeasonID != "S1" {
		t.Errorf("S2 %+v, row %+v", s2, row)
	}
	if _, err := league.CreateNextSeason(ctx, st, spec(seed, 2, monday.AddDate(0, 0, 14))); !errors.Is(err, league.ErrSeasonNumber) || !strings.Contains(err.Error(), "the next is 3") {
		t.Errorf("S2 twice: %v", err)
	}
}

// schedulerFunc fails after the season and its rosters are written.
type failingScheduler struct{}

func (failingScheduler) Schedule(context.Context, *db.Queries, league.SeasonID, league.SeasonConfig, league.Structure) error {
	return errors.New("no schedule fits")
}

func TestCreateNextSeasonLeavesNothingOnFailure(t *testing.T) {
	st, seed, _ := fileLeague(t)
	ctx := context.Background()
	before := tableCounts(t, st)

	bad := spec(seed, 1, monday)
	bad.Base.GamesPerTeam = 0
	if _, err := league.CreateNextSeason(ctx, st, bad); !errors.Is(err, league.ErrInvalidConfig) {
		t.Errorf("invalid config: %v", err)
	}
	unschedulable := spec(seed, 1, monday)
	unschedulable.Scheduler = failingScheduler{}
	if _, err := league.CreateNextSeason(ctx, st, unschedulable); err == nil || !strings.Contains(err.Error(), "no schedule fits") {
		t.Errorf("unschedulable: %v", err)
	}
	if after := tableCounts(t, st); after != before {
		t.Errorf("a failed season wrote: %s, was %s", after, before)
	}
}

func TestNumberedSeasonsNeedTheFileLeague(t *testing.T) {
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 20, 2, 2)
	if _, err := league.CreateNextSeason(context.Background(), st, spec(1, 1, monday)); err == nil || !strings.Contains(err.Error(), "need the persistent league") {
		t.Errorf("random league: %v", err)
	}
}

// Two databases from the same file give the same seasons, byte for byte.
func TestNumberedSeasonsAreDeterministic(t *testing.T) {
	dump := func() string {
		st, seed, _ := fileLeague(t)
		ctx := context.Background()
		if _, err := league.CreateNextSeason(ctx, st, spec(seed, 1, monday)); err != nil {
			t.Fatal(err)
		}
		if err := league.SetStatus(ctx, st, "S1", league.StatusCompleted); err != nil {
			t.Fatal(err)
		}
		if _, err := league.CreateNextSeason(ctx, st, spec(seed, 2, monday.AddDate(0, 0, 7))); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, q := range []string{
			"SELECT id || '|' || config FROM seasons ORDER BY id",
			"SELECT id || '|' || seed || '|' || scheduled_at || '|' || away_team_id || '|' || home_team_id FROM games ORDER BY id",
			"SELECT season_id || '|' || team_id || '|' || slot || '|' || player_id || '|' || COALESCE(attributes_version, '') || '|' || COALESCE(snapshot, '') FROM roster_entries ORDER BY season_id, team_id, slot",
		} {
			rows, err := st.ReadDB().Query(q)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var s string
				if err := rows.Scan(&s); err != nil {
					t.Fatal(err)
				}
				b.WriteString(s + "\n")
			}
			rows.Close()
		}
		return b.String()
	}
	a, b := dump(), dump()
	if a != b {
		t.Fatal("two databases from the same file differ")
	}
	if !strings.Contains(a, "S2-G1140|") || !strings.Contains(a, `"seed":"1675839773551203092"`) {
		t.Errorf("dump lacks season 2's games or seed")
	}
}

// Season N+1 copies the current lineups; season N's rows never change.
func TestNextSeasonCopiesCurrentLineups(t *testing.T) {
	st, seed, _ := fileLeague(t)
	ctx := context.Background()
	if _, err := league.CreateNextSeason(ctx, st, spec(seed, 1, monday)); err != nil {
		t.Fatal(err)
	}
	lineup := func(season string) string {
		var s string
		if err := st.ReadDB().QueryRow("SELECT slots FROM lineups WHERE team_id = 'omnidyne-ironclads' AND season_id = ?", season).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s1Before := lineup("S1")
	// Swap the first two batting slots in the current state.
	if _, err := st.WriteDB().Exec(`UPDATE lineups SET slots = json_set(slots, '$[0]', json_extract(slots, '$[1]'), '$[1]', json_extract(slots, '$[0]'))
WHERE team_id = 'omnidyne-ironclads' AND season_id = ?`, league.CurrentRosterSeason); err != nil {
		t.Fatal(err)
	}
	current := lineup(league.CurrentRosterSeason)
	if current == s1Before {
		t.Fatal("the swap changed nothing")
	}
	if err := league.SetStatus(ctx, st, "S1", league.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	if _, err := league.CreateNextSeason(ctx, st, spec(seed, 2, monday.AddDate(0, 0, 7))); err != nil {
		t.Fatal(err)
	}
	if lineup("S2") != current || lineup("S1") != s1Before {
		t.Errorf("S2 %s, S1 %s; current %s", lineup("S2"), lineup("S1"), current)
	}
}

// A season's games play the players as they were when it was created:
// live changes afterwards don't move its setup snapshots.
func TestSnapshotPinsSeasonSetups(t *testing.T) {
	st, seed, w := fileLeague(t)
	ctx := context.Background()
	s1, err := league.CreateNextSeason(ctx, st, spec(seed, 1, monday))
	if err != nil {
		t.Fatal(err)
	}
	var g league.StartableGame
	var gameSeed int64
	if err := st.ReadDB().QueryRow("SELECT id, away_team_id, home_team_id, seed FROM games WHERE id = 'S1-G0001'").Scan(&g.ID, &g.Away, &g.Home, &gameSeed); err != nil {
		t.Fatal(err)
	}
	g.Seed = uint64(gameSeed)
	setups := league.BuilderSetups{Builder: builder(t, st)}
	snapshot := func() string {
		p, err := setups.PrepareSetup(ctx, s1.ID, s1.Config, g)
		if err != nil {
			t.Fatal(err)
		}
		s, _, err := p.Rows()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := snapshot()

	// Change every player of both teams live: a new attributes version,
	// different handedness, pitches and abilities.
	if err := st.UpsertAbilities(ctx, []store.Ability{{ID: "night_owl", Name: "Night Owl", Kind: "code", Definition: "{}", Version: 1}}); err != nil {
		t.Fatal(err)
	}
	var changed []domain.Player
	for _, team := range []string{g.Away, g.Home} {
		_, ps, err := st.LoadTeam(ctx, domain.TeamID(team), league.CurrentRosterSeason)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ps {
			p.Attrs[0] = max(p.Attrs[0]-20, 1)
			p.Bats = domain.HandL
			p.Abilities = []domain.AbilityRef{{ID: "night_owl", Params: map[string]any{}}}
			for i := range p.Pitches {
				p.Pitches[i].Grade = 1
			}
			changed = append(changed, p)
		}
	}
	res, err := st.SaveLeague(ctx, gen.GeneratedLeague{Players: changed}, league.CurrentRosterSeason, w)
	if err != nil || res.NewVersions != len(changed) {
		t.Fatalf("live change: %+v, %v", res, err)
	}
	if after := snapshot(); after != before {
		t.Error("a live change moved a season game's setup")
	}
	// The current state did change.
	_, ps, err := st.LoadTeam(ctx, domain.TeamID(g.Away), league.CurrentRosterSeason)
	if err != nil || ps[0].Bats != domain.HandL {
		t.Errorf("current state unchanged: %v", err)
	}
}
