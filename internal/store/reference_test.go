package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/domain/ratings"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

const season = "exhibition"

// Loaded once for the package: names and weights don't change between tests.
var fixtures = sync.OnceValues(func() (gen.Config, ratings.Weights) {
	names, err := gen.LoadNames("../../content/names")
	if err != nil {
		panic(err)
	}
	w, err := ratings.LoadWeights("../../config/ratings.yaml")
	if err != nil {
		panic(err)
	}
	return gen.DefaultConfig(names), w
})

func league(t testing.TB, teams, leagues, divs int) gen.GeneratedLeague {
	t.Helper()
	cfg, _ := fixtures()
	gl, err := gen.GenerateLeague(gen.LeagueOptions{Seed: 42, Teams: teams, Leagues: leagues, DivisionsPerLeague: divs}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return gl
}

// newStore returns a migrated store with the exhibition season created.
func newStore(t testing.TB) *store.Store {
	t.Helper()
	s := storetest.New(t)
	err := s.W.EnsureSeason(context.Background(), db.EnsureSeasonParams{ID: season, Name: "Exhibition", Status: "draft"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func save(t testing.TB, s *store.Store, gl gen.GeneratedLeague) store.SaveResult {
	t.Helper()
	_, w := fixtures()
	res, err := s.SaveLeague(context.Background(), gl, season, w)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

var referenceTables = []string{
	"leagues", "divisions", "teams", "players", "player_attributes", "player_pitches",
	"player_abilities", "roster_entries", "lineups",
}

func counts(t *testing.T, s *store.Store) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, table := range referenceTables {
		var n int
		// table comes from the fixed list above, never from input.
		if err := s.ReadDB().QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[table] = n
	}
	return out
}

func TestSaveLoadRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	gl := league(t, 6, 2, 1)
	res := save(t, s, gl)
	if res.Teams != 6 || res.Players != 54 || res.NewPlayers != 54 || res.NewVersions != 0 {
		t.Fatalf("SaveResult = %+v", res)
	}

	for i, want := range gl.Teams {
		got, players, err := s.LoadTeam(ctx, want.ID, season)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("team %s differs after round trip:\n got  %s\n want %s", want.ID, js(got), js(want))
		}
		// GenerateLeague lists each team's players in roster order.
		wantPlayers := gl.Players[i*domain.RosterSize : (i+1)*domain.RosterSize]
		for j := range wantPlayers {
			if !reflect.DeepEqual(players[j], wantPlayers[j]) {
				t.Errorf("player %s differs after round trip:\n got  %s\n want %s",
					wantPlayers[j].ID, js(players[j]), js(wantPlayers[j]))
			}
		}
	}

	// Visible ratings are stored alongside attributes.
	_, w := fixtures()
	p := gl.Players[0]
	cur, err := s.R.GetCurrentAttributes(ctx, string(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	var vis ratings.Visible
	if err := json.Unmarshal([]byte(cur.Visible), &vis); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(vis, ratings.Derive(w, p)) {
		t.Errorf("stored visible %+v, want %+v", vis, ratings.Derive(w, p))
	}
}

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestSaveIsIdempotent(t *testing.T) {
	s := newStore(t)
	gl := league(t, 6, 2, 1)
	save(t, s, gl)
	before := counts(t, s)

	res := save(t, s, gl)
	if res.NewPlayers != 0 || res.NewVersions != 0 {
		t.Errorf("second save: %+v, want no new players or versions", res)
	}
	if after := counts(t, s); !reflect.DeepEqual(after, before) {
		t.Errorf("row counts changed:\n before %v\n after  %v", before, after)
	}
	if before["players"] != 54 || before["roster_entries"] != 54 || before["lineups"] != 6 {
		t.Errorf("counts = %v", before)
	}
}

func TestChangedAttributesAddAVersion(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	gl := league(t, 2, 1, 1)
	save(t, s, gl)

	p := &gl.Players[3]
	old := p.Attrs.Get(domain.Contact)
	p.Attrs.Set(domain.Contact, 100-old) // any different value
	res := save(t, s, gl)
	if res.NewVersions != 1 || res.NewPlayers != 0 {
		t.Fatalf("SaveResult = %+v, want exactly one new version", res)
	}

	cur, err := s.R.GetCurrentAttributes(ctx, string(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	var attrs domain.Attributes
	if err := json.Unmarshal([]byte(cur.Attrs), &attrs); err != nil {
		t.Fatal(err)
	}
	if cur.Version != 2 || attrs.Get(domain.Contact) != 100-old {
		t.Errorf("current = v%d Contact %d, want v2 Contact %d", cur.Version, attrs.Get(domain.Contact), 100-old)
	}

	versions, err := s.R.ListAttributeVersions(ctx, string(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	var v1 domain.Attributes
	if len(versions) != 2 || json.Unmarshal([]byte(versions[0].Attrs), &v1) != nil || v1.Get(domain.Contact) != old {
		t.Errorf("old version not kept: %+v", versions)
	}

	loaded, err := s.LoadPlayer(ctx, p.ID)
	if err != nil || loaded.Attrs != p.Attrs {
		t.Errorf("LoadPlayer does not return the current version: %v", err)
	}
}

func TestConstraints(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	save(t, s, league(t, 2, 1, 1))

	player := func(id, bats, throws string) db.UpsertPlayerParams {
		return db.UpsertPlayerParams{ID: id, FirstName: "A", LastName: "B", Bats: bats, Throws: throws, Positions: "[]", Traits: "{}"}
	}
	tests := []struct {
		name string
		run  func() error
	}{
		{"bats X", func() error { return s.W.UpsertPlayer(ctx, player("p_x", "X", "R")) }},
		{"throws S", func() error { return s.W.UpsertPlayer(ctx, player("p_x", "R", "S")) }},
		{"positions not JSON", func() error {
			p := player("p_x", "R", "R")
			p.Positions = "{oops"
			return s.W.UpsertPlayer(ctx, p)
		}},
		{"pitch grade 0", func() error {
			return s.W.InsertPlayerPitch(ctx, db.InsertPlayerPitchParams{PlayerID: "p_1", Slot: 9, Kind: "Knuckle", Grade: 0, Usage: 1})
		}},
		{"pitch grade 101", func() error {
			return s.W.InsertPlayerPitch(ctx, db.InsertPlayerPitchParams{PlayerID: "p_1", Slot: 9, Kind: "Knuckle", Grade: 101, Usage: 1})
		}},
		{"roster entry for unknown player", func() error {
			return s.W.InsertRosterEntry(ctx, db.InsertRosterEntryParams{TeamID: "t_1", PlayerID: "p_nobody", SeasonID: season, Slot: 0})
		}},
		{"lineup with 8 slots", func() error {
			return s.W.UpsertLineup(ctx, db.UpsertLineupParams{TeamID: "t_1", SeasonID: season, Slots: "[1,2,3,4,5,6,7,8]"})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.run(); err == nil {
				t.Error("accepted; want a constraint error")
			}
		})
	}
}

func TestSaveLeagueIsAtomic(t *testing.T) {
	s := newStore(t)
	gl := league(t, 6, 2, 1)
	// The last player fails the bats CHECK after everything before it was
	// written inside the transaction.
	gl.Players[len(gl.Players)-1].Bats = domain.HandUnknown

	_, w := fixtures()
	if _, err := s.SaveLeague(context.Background(), gl, season, w); err == nil {
		t.Fatal("want error")
	}
	for table, n := range counts(t, s) {
		if n != 0 {
			t.Errorf("%s has %d rows after a failed save", table, n)
		}
	}
}

func TestLoadTeamNotFound(t *testing.T) {
	_, _, err := newStore(t).LoadTeam(context.Background(), "t_404", season)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSave30TeamsQuickly(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	s := newStore(t)
	gl := league(t, 30, 2, 3)
	start := time.Now()
	res := save(t, s, gl)
	elapsed := time.Since(start)
	t.Logf("saved %d teams, %d players in %s", res.Teams, res.Players, elapsed)
	if res.Players != 270 {
		t.Errorf("players = %d", res.Players)
	}
	if elapsed > 2*time.Second {
		t.Errorf("took %s, want < 2s", elapsed)
	}
}
