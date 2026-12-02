package store_test

import (
	"context"
	"reflect"
	"testing"

	"baseball-sim/internal/store"
)

// careerFixture stores four numbered seasons and a player's summary rows in
// them, by hand: S1 batting for team A; S2 batting for A and B (a move) and
// pitching for B; S10 pitching only for A, started before S2 (start time
// orders, not the id); S3 batting, sealed. The player has nothing in the
// exhibition season.
func careerFixture(t *testing.T) (*store.Store, string, string, string) {
	t.Helper()
	s := newStore(t)
	gl := league(t, 4, 1, 2)
	save(t, s, gl)
	a, b := string(gl.Teams[0].ID), string(gl.Teams[1].ID)
	p := string(gl.Teams[0].Roster[0])
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.WriteDB().ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, se := range []struct {
		id, starts string
		number     int
		sealed     int
	}{{"S1", "2026-01-05T00:00:00Z", 1, 0}, {"S2", "2026-01-19T00:00:00Z", 2, 0},
		{"S10", "2026-01-12T00:00:00Z", 10, 0}, {"S3", "2026-01-26T00:00:00Z", 3, 1}} {
		exec(`INSERT INTO seasons (id, name, status, starts_at, number, stats_sealed) VALUES (?, ?, 'completed', ?, ?, ?)`,
			se.id, "Season "+se.id[1:], se.starts, se.number, se.sealed)
	}
	bat := `INSERT INTO season_batting (season_id, player_id, team_id, g, pa, ab, h, hr, bb) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	exec(bat, "S1", p, a, 10, 40, 36, 9, 2, 4)
	exec(bat, "S2", p, a, 5, 20, 18, 7, 1, 2)
	exec(bat, "S2", p, b, 3, 12, 11, 2, 0, 1)
	exec(bat, "S3", p, a, 4, 16, 16, 16, 9, 0) // sealed: must never show
	pit := `INSERT INTO season_pitching (season_id, player_id, team_id, g, outs, er, h, bb, so, w, l) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	exec(pit, "S2", p, b, 3, 27, 4, 8, 3, 9, 2, 1)
	exec(pit, "S10", p, a, 2, 18, 1, 5, 1, 7, 1, 0)
	exec(pit, "S3", p, a, 4, 36, 0, 0, 0, 20, 4, 0) // sealed
	return s, p, a, b
}

func TestPlayerCareer(t *testing.T) {
	s, p, a, b := careerFixture(t)
	rows, err := s.PlayerCareer(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		season, team string
		batG, pitG   int
	}
	var got []row
	for _, r := range rows {
		x := row{season: r.SeasonID, team: r.Team.ID}
		if r.Batting != nil {
			x.batG = r.Batting.G
		}
		if r.Pitching != nil {
			x.pitG = r.Pitching.G
		}
		if r.Team.Abbrev == "" || r.Team.Colors[0] == "" || r.SeasonName == "" {
			t.Errorf("row %+v lacks its names", r)
		}
		got = append(got, x)
	}
	// Oldest first by start time; S2's two teams by id; batting and
	// pitching of S2/B merged; S10 pitching only; sealed S3 absent.
	s2 := func(team string) row {
		if team == a {
			return row{"S2", a, 5, 0}
		}
		return row{"S2", b, 3, 3}
	}
	want := []row{{"S1", a, 10, 0}, {"S10", a, 0, 2}, s2(min(a, b)), s2(max(a, b))}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("career\n got %+v\nwant %+v", got, want)
	}
	if rows[0].Batting.H != 9 || rows[0].Batting.AB != 36 || rows[0].Batting.HR != 2 {
		t.Errorf("S1 line %+v", rows[0].Batting)
	}
}

func TestPlayerCareerEmpty(t *testing.T) {
	s, _, _, _ := careerFixture(t)
	rows, err := s.PlayerCareer(context.Background(), "nobody")
	if err != nil || len(rows) != 0 {
		t.Fatalf("%v %v", rows, err)
	}
}
