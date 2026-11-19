package league_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/league"
	"baseball-sim/internal/league/schedule"
	"baseball-sim/internal/store/storetest"
)

// defaultRows schedules the default season (20 teams, Monday to Friday) and
// assigns its slots.
func defaultRows(t *testing.T, cfg league.SeasonConfig) []league.GameRow {
	t.Helper()
	ids := make([]string, cfg.Teams)
	for i := range ids {
		ids[i] = fmt.Sprintf("T%02d", i+1)
	}
	layout, err := league.Assign(ids, cfg)
	if err != nil {
		t.Fatal(err)
	}
	sch, _, err := schedule.Generate(cfg, layout)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := league.AssignSlots("2026-S1", cfg, sch.Games)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestAssignSlotsDefaultSeason(t *testing.T) {
	cfg := league.Default()
	rows := defaultRows(t, cfg)
	if len(rows) != 1140 {
		t.Fatalf("%d games, want 1140", len(rows))
	}
	seen := map[string]bool{}
	perDay := map[int]time.Time{}
	for i, r := range rows {
		if want := fmt.Sprintf("2026-S1-G%04d", i+1); r.ID != want || seen[r.ID] {
			t.Fatalf("game %d has id %s, want %s (unique)", i, r.ID, want)
		}
		seen[r.ID] = true
		if i > 0 && (r.GameDay < rows[i-1].GameDay || r.GameDay == rows[i-1].GameDay && r.HomeTeamID <= rows[i-1].HomeTeamID) {
			t.Fatalf("%s is out of (game-day, home) order", r.ID)
		}
		// Every game of a game-day starts at the same moment, on the hour,
		// never on a Saturday or Sunday.
		if at, ok := perDay[r.GameDay]; ok && !at.Equal(r.ScheduledAt) {
			t.Fatalf("game-day %d starts at %v and %v", r.GameDay, at, r.ScheduledAt)
		}
		perDay[r.GameDay] = r.ScheduledAt
		if wd := r.ScheduledAt.Weekday(); wd == time.Saturday || wd == time.Sunday || r.ScheduledAt.Minute() != 0 || r.ScheduledAt.Second() != 0 || r.ScheduledAt.Location() != time.UTC {
			t.Fatalf("%s starts at %v", r.ID, r.ScheduledAt)
		}
		if r.Seed != league.GameSeed(uint64(cfg.Seed), r.ID) {
			t.Fatalf("%s: seed %d is not GameSeed", r.ID, r.Seed)
		}
	}
	first, last := rows[0], rows[len(rows)-1]
	if first.GameDay != 1 || !first.ScheduledAt.Equal(cfg.StartsAt) || first.ScheduledAt.Weekday() != time.Monday {
		t.Errorf("game-day 1 starts at %v, want %v (a Monday)", first.ScheduledAt, cfg.StartsAt)
	}
	if want := cfg.StartsAt.Add(113 * time.Hour); last.GameDay != 114 || !last.ScheduledAt.Equal(want) || last.ScheduledAt.Weekday() != time.Friday {
		t.Errorf("game-day 114 starts at %v, want %v (Friday 17:00)", last.ScheduledAt, want)
	}
	// 10 games on each of the 114 hours.
	if len(perDay) != 114 {
		t.Errorf("%d game-days", len(perDay))
	}
}

func TestGameSeed(t *testing.T) {
	// Pinned: changing the hash changes every season game.
	if got := league.GameSeed(42, "2026-S1-G0001"); got != 11489429207777033502 {
		t.Errorf("GameSeed(42, 2026-S1-G0001) = %d", got)
	}
	if got := league.GameSeed(1<<64-1, "2026-S1-G1140"); got != 5086544591079699886 {
		t.Errorf("GameSeed(max, 2026-S1-G1140) = %d", got)
	}
	if league.GameSeed(1, "2026-S1-G0001") == league.GameSeed(2, "2026-S1-G0001") || league.GameSeed(1, "2026-S1-G0001") == league.GameSeed(1, "2026-S1-G0002") {
		t.Error("seeds collide")
	}
}

func TestAssignSlotsIsDeterministic(t *testing.T) {
	cfg := league.Default()
	a, b := defaultRows(t, cfg), defaultRows(t, cfg)
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatal("same inputs, different rows")
	}
	// Another season seed: other seeds, same IDs, game-days and times. (The
	// schedule is kept the same to compare like with like.)
	games := make([]league.ScheduledGame, len(a))
	for i, r := range a {
		games[i] = league.ScheduledGame{GameDay: r.GameDay, Away: r.AwayTeamID, Home: r.HomeTeamID}
	}
	other := cfg
	other.Seed++
	c, err := league.AssignSlots("2026-S1", other, games)
	if err != nil {
		t.Fatal(err)
	}
	for i := range a {
		if c[i].ID != a[i].ID || c[i].GameDay != a[i].GameDay || !c[i].ScheduledAt.Equal(a[i].ScheduledAt) || c[i].Seed == a[i].Seed {
			t.Fatalf("game %d: %+v vs %+v", i, c[i], a[i])
		}
	}
}

// A season that crosses a weekend skips exactly the rest-day hours: here only
// Sunday rests, so Saturday 23:00 is followed by Monday 00:00.
func TestAssignSlotsSkipsRestDays(t *testing.T) {
	cfg, err := league.Default().Merge([]byte(`{teams: 4, leagues: 1, divisionsPerLeague: 1, gamesPerTeam: 150, restDays: [sunday], seasonDuration: 192h}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	games := []league.ScheduledGame{{GameDay: 145, Away: "A", Home: "B"}, {GameDay: 144, Away: "C", Home: "D"}, {GameDay: 1, Away: "A", Home: "B"}}
	rows, err := league.AssignSlots("2026-S9", cfg, games)
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].GameDay != 1 || rows[1].GameDay != 144 || rows[2].GameDay != 145 || rows[2].ID != "2026-S9-G0003" {
		t.Fatalf("not numbered in game-day order: %+v", rows)
	}
	sat, mon := rows[1].ScheduledAt, rows[2].ScheduledAt
	if sat.Weekday() != time.Saturday || sat.Hour() != 23 || mon.Weekday() != time.Monday || mon.Hour() != 0 || mon.Sub(sat) != 25*time.Hour {
		t.Errorf("game-day 144 at %v, 145 at %v", sat, mon)
	}
	// A game-day the season does not have is refused.
	for _, d := range []int{0, 151} {
		if _, err := league.AssignSlots("2026-S9", cfg, []league.ScheduledGame{{GameDay: d, Away: "A", Home: "B"}}); err == nil {
			t.Errorf("game-day %d accepted", d)
		}
	}
}

// ---------------------------------------------------------------- the database

func TestCreateSeasonSchedulesGames(t *testing.T) {
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 6, 2, 1)
	ctx := context.Background()
	cfg := league.Dev()
	id, err := league.CreateSeason(ctx, st, cfg, league.CreateOptions{RosterFrom: storetest.Season, Scheduler: league.ScheduleWith(schedule.Games, nil)})
	if err != nil {
		t.Fatal(err)
	}
	season, err := st.R.GetSeason(ctx, id)
	if err != nil || season.Status != league.StatusScheduled {
		t.Fatalf("season %+v (%v)", season, err)
	}
	games, err := st.R.ListSeasonGames(ctx, &id)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 60 {
		t.Fatalf("%d games, want 60", len(games))
	}
	negative := 0
	for i, g := range games {
		day := int(*g.GameDay)
		want := cfg.StartsAt.Add(time.Duration(day-1) * cfg.SlotLength.D()).Format("2006-01-02T15:04:05Z")
		if g.Status != "scheduled" || *g.ScheduledAt != want || !strings.HasPrefix(g.ID, id+"-G") {
			t.Fatalf("game %d: %+v, want start %s", i, g, want)
		}
		// The seed round-trips through the signed column, including seeds
		// of 2^63 and more (stored negative).
		if uint64(g.Seed) != league.GameSeed(uint64(cfg.Seed), g.ID) {
			t.Fatalf("%s: stored seed %d", g.ID, g.Seed)
		}
		if g.Seed < 0 {
			negative++
		}
	}
	if negative == 0 {
		t.Error("no seed >= 2^63 among 60 games: the round trip of the sign bit is untested")
	}
	// Games are listed by start time through the (season_id, scheduled_at)
	// index, in the stored string order.
	var plan string
	if err := st.ReadDB().QueryRow(`EXPLAIN QUERY PLAN SELECT id FROM games WHERE season_id = ? ORDER BY scheduled_at`, id).Scan(new(int), new(int), new(int), &plan); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan, "games_season_scheduled") {
		t.Errorf("query plan %q does not use the index", plan)
	}
}

// A schedule that cannot be stored leaves no season and no games.
func TestScheduleFailureRollsBack(t *testing.T) {
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 6, 2, 1)
	ctx := context.Background()
	bad := func(league.SeasonConfig, league.Structure) ([]league.ScheduledGame, string, error) {
		return []league.ScheduledGame{{GameDay: 1, Away: "no-such-team", Home: "nor-this"}}, "", nil
	}
	if _, err := league.CreateSeason(ctx, st, league.Dev(), league.CreateOptions{RosterFrom: storetest.Season, Scheduler: league.ScheduleWith(bad, nil)}); err == nil {
		t.Fatal("a game between unknown teams was stored")
	}
	for _, q := range []string{`SELECT count(*) FROM seasons WHERE id <> 'exhibition'`, `SELECT count(*) FROM games`} {
		var n int
		if err := st.ReadDB().QueryRow(q).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d rows left (%v)", q, n, err)
		}
	}
}

// The default season stored: 1,140 games, Monday 00:00 to Friday 17:00.
func TestCreateDefaultSeason(t *testing.T) {
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 20, 2, 2)
	ctx := context.Background()
	start := time.Now()
	id, err := league.CreateSeason(ctx, st, league.Default(), league.CreateOptions{RosterFrom: storetest.Season, Scheduler: league.ScheduleWith(schedule.Games, nil)})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("created and scheduled in %v", time.Since(start))
	games, err := st.R.ListSeasonGames(ctx, &id)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 1140 || *games[0].ScheduledAt != "2026-01-05T00:00:00Z" || *games[len(games)-1].ScheduledAt != "2026-01-09T17:00:00Z" {
		t.Fatalf("%d games, first at %s, last at %s", len(games), *games[0].ScheduledAt, *games[len(games)-1].ScheduledAt)
	}
}
