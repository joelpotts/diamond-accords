package league

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

func TestDefaultConfig(t *testing.T) {
	c := Default()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.GameDays() != 114 || c.TotalGames() != 1140 || c.BufferSlots() != 6 || c.Slots() != 120 {
		t.Errorf("game-days %d, games %d, buffer %d, slots %d", c.GameDays(), c.TotalGames(), c.BufferSlots(), c.Slots())
	}
	if !c.EndsAt().Equal(c.StartsAt.Add(168 * time.Hour)) {
		t.Errorf("ends at %v", c.EndsAt())
	}
	if c.Teams != 20 || c.Leagues != 2 || c.DivisionsPerLeague != 2 || c.GamesPerTeam != 114 || c.PaceMultiplier != 1 || c.SeriesLength != [2]int{2, 4} ||
		c.MaxConcurrentGames != 10 || !slices.Equal(c.RestDays, []Weekday{Weekday(time.Saturday), Weekday(time.Sunday)}) || c.Rules.Innings != 9 || c.Rules.ExtraInningRunner || !c.Events.Weather.Enabled {
		t.Errorf("config %+v", c)
	}
	if c.StartsAt.Weekday() != time.Monday {
		t.Errorf("the default season starts on a %s", c.StartsAt.Weekday())
	}
	if w := c.Warnings(); len(w) != 0 {
		t.Errorf("warnings %v", w)
	}
	if rs := c.Rules.Engine(); rs.Innings != 9 || !rs.InfieldFly || rs.ExtraInningRunner {
		t.Errorf("rules %+v", rs)
	}
}

func TestDevConfig(t *testing.T) {
	c := Dev()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Teams != 6 || c.GamesPerTeam != 20 || c.SlotLength.D() != 2*time.Minute || c.GameDays() != 20 || c.TotalGames() != 60 || c.BufferSlots() != 4 {
		t.Errorf("dev %+v: days %d games %d buffer %d", c, c.GameDays(), c.TotalGames(), c.BufferSlots())
	}
	if w := c.Warnings(); len(w) != 0 {
		t.Errorf("warnings %v", w)
	}
}

// Every rule has a config that breaks it, with an error that says how.
func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name, override, want string
	}{
		{"divisions", `{teams: 31}`, "teams (31) not divisible by leagues×divisions (4)"},
		{"odd games", `{teams: 5, leagues: 1, divisionsPerLeague: 1, gamesPerTeam: 7}`, "teams×gamesPerTeam (5×7 = 35) must be even"},
		{"too long", `{seasonDuration: 100h}`, "114 game-days, but only 100 playing slots"},
		{"rest days eat the slots", `{restDays: [friday, saturday, sunday]}`, "114 game-days, but only 96 playing slots"},
		{"rest day twice", `{restDays: [sunday, sunday]}`, "restDays: sunday twice"},
		{"no day to play", `{restDays: [sunday, monday, tuesday, wednesday, thursday, friday, saturday]}`, "all seven days are rest days"},
		{"starts on a rest day", `{startsAt: "2026-01-10T00:00:00Z"}`, "is on a Saturday, a rest day"},
		{"starts off the hour", `{startsAt: "2026-01-05T00:30:00Z"}`, "not on a slot boundary"},
		{"pace", `{paceMultiplier: -1}`, "paceMultiplier (-1): want 0 or more"},
		{"qualification", `{qualifyPAPerGame: -1}`, "qualifyPAPerGame (-1): want 0 or more"},
		{"series min", `{seriesLength: [0, 3]}`, "seriesLength [0 3]: want 1 <= min <= max"},
		{"series order", `{seriesLength: [4, 2]}`, "seriesLength [4 2]: want 1 <= min <= max"},
		{"weights negative", `{opponentWeights: {division: -1, league: 1, interleague: 1}}`, "weights must not be negative"},
		{"weights zero", `{opponentWeights: {division: 0, league: 0, interleague: 0}}`, "not all zero"},
		{"slot", `{slotLength: 0s}`, "slotLength (0s): want more than 0"},
		{"name", `{name: ""}`, "name: must not be empty"},
		{"games", `{gamesPerTeam: 0}`, "gamesPerTeam (0): want at least 1"},
		{"events", `{events: {flavor: {rate_per_game: 9}}}`, "events.flavor.rate_per_game"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := Default().Merge([]byte(tc.override))
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %v, want one saying %q", err, tc.want)
			}
		})
	}
}

// An odd number of teams needs off days: one team sits out each game-day.
func TestOddTeamsNeedMoreGameDays(t *testing.T) {
	c, _ := Default().Merge([]byte(`{teams: 15, leagues: 1, divisionsPerLeague: 3, gamesPerTeam: 10}`))
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	// 15 teams × 10 games / 2 = 75 games, 7 per day: 11 days.
	if c.TotalGames() != 75 || c.GameDays() != 11 {
		t.Errorf("games %d, days %d", c.TotalGames(), c.GameDays())
	}
}

func TestWarnings(t *testing.T) {
	c, _ := Default().Merge([]byte(`{slotLength: 20m, seasonDuration: 168h, paceMultiplier: 1.5}`))
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if w := c.Warnings(); len(w) != 1 || !strings.Contains(w[0], "longer than slotLength") {
		t.Errorf("warnings %v", w)
	}
	// Fast mode never warns.
	c.PaceMultiplier = 0
	if w := c.Warnings(); len(w) != 0 {
		t.Errorf("warnings at pace 0: %v", w)
	}
}

func TestMergeAndStrictness(t *testing.T) {
	c, err := Default().Merge([]byte("teams: 12\nseed: 18446744073709551615\nevents: {wind: {ft_per_mph: 4}}\nstartsAt: 2027-03-01T00:00:00+02:00\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Teams != 12 || c.Seed != 1<<64-1 || c.Events.Wind.FtPerMph != 4 || !c.Events.Flavor.Enabled || c.GamesPerTeam != 114 {
		t.Errorf("merged %+v", c)
	}
	if c.StartsAt.Location() != time.UTC || c.StartsAt.Hour() != 22 {
		t.Errorf("startsAt %v is not UTC", c.StartsAt)
	}
	for _, bad := range []string{`{teamz: 3}`, `{staggerMax: 5m}`, `{restDays: [someday]}`, `{restDays: saturday}`, `{opponentWeights: {div: 1}}`, `{events: {wnid: {}}}`, `{slotLength: soon}`, `[1]`, `{seed: -1}`} {
		if _, err := Default().Merge([]byte(bad)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	// The default is untouched.
	if Default().Teams != 20 {
		t.Error("Default changed")
	}
}

func TestResolvedConfigRoundTrips(t *testing.T) {
	for _, c := range []SeasonConfig{Default(), Dev()} {
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		var back SeasonConfig
		if err := json.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		b2, _ := json.Marshal(back)
		if string(b) != string(b2) || !back.StartsAt.Equal(c.StartsAt) || back.SlotLength != c.SlotLength || back.Seed != c.Seed ||
			back.Rules != c.Rules || back.OpponentWeights != c.OpponentWeights || back.Events.Flavor.MaxActive != c.Events.Flavor.MaxActive {
			t.Errorf("round trip changed %s", c.Name)
		}
	}
	// The public keys E12.6 shows are there, under their own names.
	var m map[string]any
	b, _ := json.Marshal(Default())
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"teams", "gamesPerTeam", "slotLength", "ruleset"} {
		if _, ok := m[k]; !ok {
			t.Errorf("no %q key", k)
		}
	}
}

func ids(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("t_%d", i+1)
	}
	return out
}

func TestAssign(t *testing.T) {
	cfg := Default()
	s, err := Assign(ids(20), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Leagues) != 2 || len(s.Leagues[0].Divisions) != 2 {
		t.Fatalf("structure %+v", s)
	}
	seen := map[string]int{}
	for _, l := range s.Leagues {
		for _, d := range l.Divisions {
			if len(d.Teams) != 5 {
				t.Errorf("division %s has %d teams", d.ID, len(d.Teams))
			}
			for _, tm := range d.Teams {
				seen[tm]++
			}
		}
	}
	if len(seen) != 20 {
		t.Errorf("%d teams placed", len(seen))
	}
	for tm, n := range seen {
		if n != 1 {
			t.Errorf("%s is in %d divisions", tm, n)
		}
	}
	// Deterministic, and independent of the order the IDs come in.
	shuffled := slices.Clone(ids(20))
	slices.Reverse(shuffled)
	s2, _ := Assign(shuffled, cfg)
	if fmt.Sprint(s) != fmt.Sprint(s2) {
		t.Error("the layout depends on the order of the IDs")
	}
	if err := s.Check(cfg); err != nil {
		t.Error(err)
	}
	// Too few teams: a clear error. Extra ones are left out.
	if _, err := Assign(ids(19), cfg); err == nil || !strings.Contains(err.Error(), "needs 20 teams, there are 19") {
		t.Errorf("too few: %v", err)
	}
	if s3, err := Assign(ids(26), cfg); err != nil || len(s3.Teams()) != 20 {
		t.Errorf("extra: %v", err)
	}
	dev, err := Assign(ids(6), Dev())
	if err != nil || len(dev.Leagues) != 2 || len(dev.Leagues[1].Divisions[0].Teams) != 3 {
		t.Errorf("dev %+v %v", dev, err)
	}
}

func TestCheckShape(t *testing.T) {
	s, _ := Assign(ids(6), Dev())
	cfg, _ := Dev().Merge([]byte(`{leagues: 1, divisionsPerLeague: 2}`))
	if err := s.Check(cfg); err == nil || !strings.Contains(err.Error(), "2 leagues stored, the config says 1") {
		t.Errorf("%v", err)
	}
	cfg, _ = Dev().Merge([]byte(`{leagues: 2, divisionsPerLeague: 1, teams: 8}`))
	if err := s.Check(cfg); err == nil || !strings.Contains(err.Error(), "has 3 teams, the config says 4") {
		t.Errorf("%v", err)
	}
}

// ---------------------------------------------------------------- the database

func rowCount(t *testing.T, st *store.Store, query string, args ...any) int {
	t.Helper()
	var n int
	if err := st.ReadDB().QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateSeason(t *testing.T) {
	st := storetest.New(t)
	teams := storetest.LeagueShaped(t, st, 6, 2, 1)
	ctx := context.Background()
	cfg := Dev()
	id, err := CreateSeason(ctx, st, cfg, CreateOptions{RosterFrom: storetest.Season})
	if err != nil {
		t.Fatal(err)
	}
	if id != "2026-S1" {
		t.Errorf("season id %q", id)
	}
	row, err := st.R.GetSeason(ctx, id)
	if err != nil || row.Status != StatusDraft || row.Name != "Dev Season" || *row.StartsAt != "2026-01-05T00:00:00Z" || *row.EndsAt != "2026-01-05T00:48:00Z" {
		t.Fatalf("season row %+v (%v)", row, err)
	}
	// 9 roster entries and one lineup for every team.
	if n := rowCount(t, st, `SELECT count(*) FROM roster_entries WHERE season_id = ?`, id); n != 54 {
		t.Errorf("%d roster entries, want 54", n)
	}
	for _, tm := range teams {
		if n := rowCount(t, st, `SELECT count(*) FROM roster_entries WHERE season_id = ? AND team_id = ?`, id, tm); n != 9 {
			t.Errorf("%s: %d players", tm, n)
		}
		if n := rowCount(t, st, `SELECT count(*) FROM lineups WHERE season_id = ? AND team_id = ?`, id, tm); n != 1 {
			t.Errorf("%s: %d lineups", tm, n)
		}
	}
	// Same order and positions as the source.
	var same int
	if err := st.ReadDB().QueryRow(`SELECT count(*) FROM roster_entries a JOIN roster_entries b ON a.team_id = b.team_id AND a.player_id = b.player_id AND a.slot = b.slot
WHERE a.season_id = ? AND b.season_id = ?`, id, storetest.Season).Scan(&same); err != nil || same != 54 {
		t.Errorf("%d rosters match the source (%v)", same, err)
	}
	// The stored config is the resolved one, and round-trips.
	back, err := LoadConfig(ctx, st, id)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(cfg)
	b, _ := json.Marshal(back)
	if string(a) != string(b) || back.GameDays() != 20 {
		t.Errorf("stored config differs:\n%s\n%s", a, b)
	}
	// A second season of the year is S2.
	id2, err := CreateSeason(ctx, st, cfg, CreateOptions{RosterFrom: storetest.Season})
	if err != nil || id2 != "2026-S2" {
		t.Errorf("second season %q (%v)", id2, err)
	}
	// And its status can move.
	if err := SetStatus(ctx, st, id, StatusScheduled); err != nil {
		t.Fatal(err)
	}
	if row, _ := st.R.GetSeason(ctx, id); row.Status != StatusScheduled {
		t.Errorf("status %q", row.Status)
	}
	if err := SetStatus(ctx, st, "nope", StatusRunning); err == nil {
		t.Error("status of an unknown season")
	}
}

// A failure after the season row is inserted leaves no rows at all.
type failing struct{ calls int }

func (f *failing) Schedule(context.Context, *db.Queries, SeasonID, SeasonConfig, Structure) error {
	f.calls++
	return fmt.Errorf("forced failure")
}

func TestCreateSeasonIsOneTransaction(t *testing.T) {
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 6, 2, 1)
	ctx := context.Background()
	f := &failing{}
	if _, err := CreateSeason(ctx, st, Dev(), CreateOptions{RosterFrom: storetest.Season, Scheduler: f}); err == nil || f.calls != 1 {
		t.Fatalf("error %v, %d scheduler calls", err, f.calls)
	}
	for _, q := range []string{`SELECT count(*) FROM seasons WHERE id <> 'exhibition'`, `SELECT count(*) FROM roster_entries WHERE season_id <> 'exhibition'`,
		`SELECT count(*) FROM lineups WHERE season_id <> 'exhibition'`} {
		if n := rowCount(t, st, q); n != 0 {
			t.Errorf("%s: %d rows left behind", q, n)
		}
	}
	// A team with no roster to copy fails the same way, after the season row.
	if _, err := st.WriteDB().Exec(`DELETE FROM lineups WHERE season_id = 'exhibition' AND team_id = (SELECT min(id) FROM teams)`); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateSeason(ctx, st, Dev(), CreateOptions{RosterFrom: storetest.Season}); err == nil || !strings.Contains(err.Error(), "no lineup") {
		t.Errorf("missing lineup: %v", err)
	}
	if n := rowCount(t, st, `SELECT count(*) FROM seasons WHERE id <> 'exhibition'`); n != 0 {
		t.Errorf("%d seasons left behind", n)
	}
}

func TestCreateSeasonRefusals(t *testing.T) {
	st := storetest.New(t)
	ctx := context.Background()
	storetest.LeagueShaped(t, st, 6, 2, 1)
	bad := Dev()
	bad.Teams = 7
	if _, err := CreateSeason(ctx, st, bad, CreateOptions{RosterFrom: storetest.Season}); err == nil || !strings.Contains(err.Error(), "not divisible") {
		t.Errorf("invalid config: %v", err)
	}
	// The stored league has to be the shape the config says.
	wrong, _ := Dev().Merge([]byte(`{teams: 6, leagues: 1, divisionsPerLeague: 2}`))
	if _, err := CreateSeason(ctx, st, wrong, CreateOptions{RosterFrom: storetest.Season}); err == nil || !strings.Contains(err.Error(), "2 leagues stored") {
		t.Errorf("wrong shape: %v", err)
	}
	// Unseeded source season.
	if _, err := CreateSeason(ctx, st, Dev(), CreateOptions{RosterFrom: "nothing"}); err == nil || !strings.Contains(err.Error(), "want 9") {
		t.Errorf("no source rosters: %v", err)
	}
}

// The embedded files and the loaders agree.
func TestEmbeddedFilesAreValid(t *testing.T) {
	for name, c := range map[string]SeasonConfig{"default": Default(), "dev": Dev()} {
		if err := c.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Saturday and Sunday are rest days: game-days are one per hour, round the
// clock, Monday to Friday, and the season ends on Friday.
func TestSlotTimes(t *testing.T) {
	c := Default()
	first, ok := c.SlotTime(1)
	if !ok || !first.Equal(c.StartsAt) || first.Weekday() != time.Monday || first.Hour() != 0 {
		t.Errorf("game-day 1 starts %v", first)
	}
	last, ok := c.SlotTime(114)
	if !ok || last.Weekday() != time.Friday || !last.Equal(c.StartsAt.Add(113*time.Hour)) {
		t.Errorf("game-day 114 starts %v", last)
	}
	if _, ok := c.SlotTime(0); ok {
		t.Error("game-day 0")
	}
	if _, ok := c.SlotTime(115); ok {
		t.Error("game-day 115: the season has 114")
	}
	slots := c.SlotStarts()
	if len(slots) != 120 || !slots[119].Equal(c.StartsAt.Add(119*time.Hour)) || !slots[119].Add(time.Hour).Equal(c.EndsAt().Add(-48*time.Hour)) {
		t.Errorf("%d slots, last %v", len(slots), slots[len(slots)-1])
	}
	for i, st := range slots {
		if st.Minute() != 0 || st.Second() != 0 || c.IsRestDay(st) || i > 0 && !st.Equal(slots[i-1].Add(time.Hour)) {
			t.Fatalf("slot %d at %v", i, st)
		}
	}
	// The six spare slots are the last six hours of Friday.
	if c.BufferSlots() != 6 {
		t.Errorf("buffer %d", c.BufferSlots())
	}
}

// A season that crosses a weekend skips exactly the rest-day hours.
func TestSlotTimesSkipTheWeekend(t *testing.T) {
	c, err := Default().Merge([]byte(`{gamesPerTeam: 150, restDays: [sunday], seasonDuration: 192h}`)) // Sunday is skipped
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	sat, _ := c.SlotTime(144) // Saturday 23:00
	next, _ := c.SlotTime(145)
	if sat.Weekday() != time.Saturday || sat.Hour() != 23 || next.Weekday() != time.Monday || next.Hour() != 0 {
		t.Errorf("Saturday 23:00 is followed by %v (game-day 144 was %v)", next, sat)
	}
	if got := next.Sub(sat); got != 25*time.Hour {
		t.Errorf("the skip is %v, want 25h (a whole Sunday)", got)
	}
	// With no rest days every slot is a game-day, as in dev.
	d := Dev()
	if got, _ := d.SlotTime(3); !got.Equal(d.StartsAt.Add(4 * time.Minute)) {
		t.Errorf("dev game-day 3 at %v", got)
	}
}

func TestWeekdayJSON(t *testing.T) {
	b, _ := json.Marshal([]Weekday{Weekday(time.Saturday), Weekday(time.Sunday)})
	var back []Weekday
	if string(b) != `["saturday","sunday"]` || json.Unmarshal([]byte(`["Saturday","SUNDAY"]`), &back) != nil || len(back) != 2 || back[0] != Weekday(time.Saturday) {
		t.Errorf("%s %v", b, back)
	}
}
