package storetest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/models"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
)

// Season is the season the helpers save rosters under: the seed
// command's default, which exhibitions read rosters from.
const Season = "exhibition"

// Root is the repository root (the directory holding go.mod), so helpers
// find content/ and config/ from any package's tests.
func Root(t testing.TB) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("storetest: no go.mod above the test directory")
		}
		dir = parent
	}
}

type fixtures struct {
	cfg       gen.Config
	weights   ratings.Weights
	constants engine.Constants
}

func load(t testing.TB) fixtures {
	t.Helper()
	root := Root(t)
	names, err := gen.LoadNames(filepath.Join(root, "content", "names"))
	if err != nil {
		t.Fatal(err)
	}
	w, err := ratings.LoadWeights(filepath.Join(root, "config", "ratings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := simcfg.Load(filepath.Join(root, "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return fixtures{cfg: gen.DefaultConfig(names), weights: w, constants: c}
}

// League seeds a generated league of n teams (one league, one division)
// under Season and returns the team IDs.
func League(t testing.TB, s *store.Store, n int) []string {
	t.Helper()
	return LeagueShaped(t, s, n, 1, 1)
}

// LeagueShaped is League with the given number of leagues and divisions per
// league (teams must divide evenly among the divisions).
func LeagueShaped(t testing.TB, s *store.Store, n, leagues, divisions int) []string {
	t.Helper()
	f := load(t)
	gl, err := gen.GenerateLeague(gen.LeagueOptions{Seed: 42, Teams: n, Leagues: leagues, DivisionsPerLeague: divisions}, f.cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.W.EnsureSeason(ctx, db.EnsureSeasonParams{ID: Season, Name: "Exhibition", Status: "draft"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLeague(ctx, gl, Season, f.weights); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(gl.Teams))
	for i, team := range gl.Teams {
		ids[i] = string(team.ID)
	}
	return ids
}

// Setup is a real engine setup for a game between two saved teams.
func Setup(t testing.TB, s *store.Store, gameID, away, home string, seed uint64) engine.Setup {
	t.Helper()
	c := load(t).constants
	snap := func(id string) engine.TeamSnapshot {
		team, players, err := s.LoadTeam(context.Background(), domain.TeamID(id), Season)
		if err != nil {
			t.Fatal(err)
		}
		ts, err := engine.NewTeamSnapshot(team, players)
		if err != nil {
			t.Fatal(err)
		}
		return ts
	}
	setup := engine.Setup{
		GameID: gameID, Seed: seed, Away: snap(away), Home: snap(home), Rules: engine.DefaultRules(),
		Version: engine.Version(c), Constants: c,
	}
	models.Apply(&setup)
	return setup
}

// FinishedGame creates an exhibition game between two saved teams, plays
// it, stores its events and finishes it (FinishGame). It returns the log.
func FinishedGame(t testing.TB, s *store.Store, gameID, away, home string, seed uint64) []events.Envelope {
	t.Helper()
	ctx := context.Background()
	if err := s.W.CreateGame(ctx, db.CreateGameParams{
		ID: gameID, Kind: "exhibition", AwayTeamID: away, HomeTeamID: home, Seed: int64(seed),
		EngineVersion: "test", SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkInProgress(ctx, gameID, time.Now()); err != nil {
		t.Fatal(err)
	}
	evts := enginetest.RunGame(t, Setup(t, s, gameID, away, home, seed))
	w := store.NewEventWriter(s, gameID, store.WriterOptions{FlushEvery: 1 << 20})
	for _, ev := range evts {
		if err := w.Append(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: gameID, Writer: w}); err != nil {
		t.Fatal(err)
	}
	return evts
}

// SeasonGame plays and finishes a season game of season (a real engine
// game between two saved teams, its lines, standings and totals written
// by FinishGame).
func SeasonGame(t testing.TB, s *store.Store, gameID, season, away, home string, seed uint64, day int64) []events.Envelope {
	t.Helper()
	ctx := context.Background()
	if err := s.W.CreateGame(ctx, db.CreateGameParams{
		ID: gameID, SeasonID: &season, Kind: "season", GameDay: &day, AwayTeamID: away, HomeTeamID: home, Seed: int64(seed),
		EngineVersion: "test", SchemaVersion: events.SchemaVersion, Hooks: "[]", SetupSnapshot: "{}",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkInProgress(ctx, gameID, time.Now()); err != nil {
		t.Fatal(err)
	}
	evts := enginetest.RunGame(t, Setup(t, s, gameID, away, home, seed))
	w := store.NewEventWriter(s, gameID, store.WriterOptions{FlushEvery: 1 << 20})
	for _, ev := range evts {
		if err := w.Append(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.FinishGame(ctx, store.FinishGameInput{GameID: gameID, Writer: w}); err != nil {
		t.Fatal(err)
	}
	return evts
}
