package schedule

import (
	"fmt"
	"testing"
	"time"

	"baseball-sim/internal/league"
)

// testConfig is the default season, without rest days, resized to teams × leagues × divisions
// and games per team, with a season long enough for its game-days.
func testConfig(t testing.TB, teams, leagues, divisions, games int) league.SeasonConfig {
	t.Helper()
	c := league.Default()
	c.Teams, c.Leagues, c.DivisionsPerLeague, c.GamesPerTeam = teams, leagues, divisions, games
	c.RestDays = nil // the generator only knows game-days; rest days are slot assignment's business
	c.SeasonDuration = league.Duration(time.Duration(c.GameDays()+6) * c.SlotLength.D())
	if err := c.Validate(); err != nil {
		t.Fatalf("test config %d×%d: %v", teams, games, err)
	}
	return c
}

// testStructure lays out teams T01, T02, ... as the config says.
func testStructure(t testing.TB, cfg league.SeasonConfig) league.Structure {
	t.Helper()
	ids := make([]string, cfg.Teams)
	for i := range ids {
		ids[i] = fmt.Sprintf("T%02d", i+1)
	}
	s, err := league.Assign(ids, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// generate runs Generate and fails the test on an error or a violation.
func generate(t testing.TB, cfg league.SeasonConfig) (Schedule, Report, league.Structure) {
	t.Helper()
	s := testStructure(t, cfg)
	sch, rep, err := Generate(cfg, s)
	if err != nil {
		t.Fatalf("seed %d: %v", cfg.Seed, err)
	}
	if v := Validate(sch, cfg, s); len(v) > 0 {
		t.Fatalf("seed %d: %d violations, first: %s", cfg.Seed, len(v), v[0])
	}
	return sch, rep, s
}
