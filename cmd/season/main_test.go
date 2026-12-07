package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/league"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/storetest"
)

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func defaults(t *testing.T, args ...string) flags {
	t.Helper()
	f, err := parseFlags(args, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestCurrentSlot(t *testing.T) {
	// Thursday 10:07 with 5-minute slots: the slot began at 10:05, so the
	// first game-day is due at once.
	cfg, err := seasonConfig(defaults(t), at("2026-11-19T10:07:30Z"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.StartsAt.Equal(at("2026-11-19T10:05:00Z")) {
		t.Errorf("starts %v", cfg.StartsAt)
	}
	// On a Saturday with weekends off, the first slot is Monday 00:00.
	cfg, err = seasonConfig(defaults(t, "--rest-days", "saturday, sunday", "--slot", "1h"), at("2026-11-21T15:20:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.StartsAt.Equal(at("2026-11-23T00:00:00Z")) {
		t.Errorf("starts %v, want Monday 00:00", cfg.StartsAt)
	}
}

// The season lasts exactly as long as its game-days need, rest days
// included, and validates.
func TestSeasonFitsItsGameDays(t *testing.T) {
	// 20 hourly game-days from Friday 18:00 with weekends off: 6 on Friday,
	// then 14 on Monday.
	cfg, err := seasonConfig(defaults(t, "--slot", "1h", "--rest-days", "saturday,sunday", "--start", "2026-11-20T18:00:00Z"), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	last, ok := cfg.SlotTime(20)
	if !ok || !last.Equal(at("2026-11-23T13:00:00Z")) || cfg.Slots() != 20 || cfg.BufferSlots() != 0 {
		t.Errorf("last game-day %v (%v), %d slots", last, ok, cfg.Slots())
	}
	if cfg.EndsAt() != at("2026-11-23T14:00:00Z") {
		t.Errorf("ends %v", cfg.EndsAt())
	}
	// Bad sizes and days are refused with the config's own messages.
	if _, err := seasonConfig(defaults(t, "--teams", "7"), time.Now()); err == nil || !strings.Contains(err.Error(), "not divisible") {
		t.Errorf("7 teams in 2 leagues: %v", err)
	}
	if _, err := seasonConfig(defaults(t, "--rest-days", "funday"), time.Now()); err == nil {
		t.Error("an unknown weekday was accepted")
	}
	if _, err := seasonConfig(defaults(t, "--start", "2026-11-20T18:02:00Z"), time.Time{}); err == nil || !strings.Contains(err.Error(), "slot boundary") {
		t.Errorf("start off the slot: %v", err)
	}
}

func seededDB(t *testing.T, teams, leagues, divisions int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "season.db")
	ctx := context.Background()
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	storetest.LeagueShaped(t, st, teams, leagues, divisions)
	st.Close()
	t.Setenv("APP_ENV", "test")
	t.Setenv("DATABASE_PATH", path)
	t.Setenv("CONTENT_DIR", "../../content")
	return path
}

func TestRunCreatesAndStartsTheSeason(t *testing.T) {
	path := seededDB(t, 6, 2, 1)
	var out bytes.Buffer
	now := func() time.Time { return at("2026-11-19T10:07:30Z") }
	if err := run(context.Background(), []string{"--seed", "7"}, &out, &bytes.Buffer{}, now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "season 2026-S1 (running): 6 teams, 20 games each, 60 games over 20 game-days") {
		t.Errorf("output:\n%s", out.String())
	}
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	season := "2026-S1"
	games, err := st.R.ListSeasonGames(context.Background(), &season)
	if err != nil || len(games) != 60 || *games[0].ScheduledAt != "2026-11-19T10:05:00Z" {
		t.Fatalf("%d games, first at %v (%v)", len(games), games[0].ScheduledAt, err)
	}
	cfg, err := league.LoadConfig(context.Background(), st, season)
	if err != nil || cfg.PaceMultiplier != 0.25 || cfg.SlotLength.D() != 5*time.Minute || uint64(cfg.Seed) != 7 {
		t.Errorf("stored config %+v (%v)", cfg, err)
	}
}

// A league of another shape says how to seed one that fits.
func TestRunNeedsAMatchingLeague(t *testing.T) {
	seededDB(t, 6, 2, 1)
	err := run(context.Background(), []string{"--teams", "8", "--leagues", "2", "--divisions", "2"}, &bytes.Buffer{}, &bytes.Buffer{}, time.Now)
	if err == nil || !strings.Contains(err.Error(), "seed the league with --teams 8 --leagues 2 --divisions 2") {
		t.Errorf("err %v", err)
	}
}

// --catch-up starts the season at the beginning of the week, so that on a
// Friday afternoon it is already well under way.
func TestCatchUpStartsAtTheBeginningOfTheWeek(t *testing.T) {
	args := []string{"--catch-up", "--slot", "1h", "--rest-days", "saturday,sunday", "--teams", "20", "--leagues", "2", "--divisions", "2", "--games", "114"}
	friday := at("2026-11-20T14:30:00Z")
	cfg, err := seasonConfig(defaults(t, args...), friday)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.StartsAt.Equal(at("2026-11-16T00:00:00Z")) {
		t.Errorf("starts %v, want Monday 00:00 UTC of that week", cfg.StartsAt)
	}
	// 114 hourly game-days from Monday 00:00 end on Friday 17:00, so at
	// 14:30 on Friday the season is nearly over: 110 game-days are due.
	due := 0
	for d := 1; d <= cfg.GameDays(); d++ {
		if at, ok := cfg.SlotTime(d); ok && !at.After(friday) {
			due++
		}
	}
	if due != 111 {
		t.Errorf("%d game-days due by Friday 14:30, want 111 (the current one included)", due)
	}
	// Any day of the week gives that week's Monday; Sunday is still the same week.
	for now, want := range map[string]string{
		"2026-11-16T00:00:00Z": "2026-11-16T00:00:00Z",
		"2026-11-22T23:59:00Z": "2026-11-16T00:00:00Z",
		"2026-11-23T08:00:00Z": "2026-11-23T00:00:00Z",
	} {
		cfg, err := seasonConfig(defaults(t, args...), at(now))
		if err != nil {
			t.Fatal(err)
		}
		if !cfg.StartsAt.Equal(at(want)) {
			t.Errorf("at %s the season starts %v, want %s", now, cfg.StartsAt, want)
		}
	}
	// With Monday off the first playing slot is Tuesday 00:00.
	cfg, err = seasonConfig(defaults(t, "--catch-up", "--slot", "1h", "--rest-days", "monday"), friday)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.StartsAt.Equal(at("2026-11-17T00:00:00Z")) {
		t.Errorf("with Monday off: starts %v", cfg.StartsAt)
	}
	// It chooses the start itself.
	if _, err := parseFlags([]string{"--catch-up", "--start", "2026-11-16T00:00:00Z"}, &bytes.Buffer{}); err == nil {
		t.Error("--catch-up with --start was accepted")
	}
}

// On the persistent league the weekly cycle creates seasons (E16.4).
func TestRunRefusesTheCycleLeague(t *testing.T) {
	path := seededDB(t, 6, 2, 1)
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.WriteDB().Exec("INSERT INTO league_meta (id, seed, options, source) VALUES (1, 1, '{}', 'file')"); err != nil {
		t.Fatal(err)
	}
	st.Close()
	err = run(context.Background(), nil, &bytes.Buffer{}, &bytes.Buffer{}, time.Now)
	if err == nil || !strings.Contains(err.Error(), "this league runs on the weekly cycle (config/league.yaml); seasons are created by the server") {
		t.Errorf("err %v", err)
	}
}
