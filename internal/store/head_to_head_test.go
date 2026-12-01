package store_test

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"baseball-sim/internal/store"
)

// TestHeadToHeadMatchesABruteForceCount plays a random season of scored
// games in every status, plus another season's games and exhibitions, and
// checks HeadToHead against a count over the final season games.
func TestHeadToHeadMatchesABruteForceCount(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	gl := league(t, 6, 1, 2)
	save(t, s, gl)
	var teams []string
	for _, tm := range gl.Teams {
		teams = append(teams, string(tm.ID))
	}
	if _, err := s.WriteDB().ExecContext(ctx, `INSERT INTO seasons (id, name, status, config) VALUES ('OTHER', 'Other', 'running', '{}')`); err != nil {
		t.Fatal(err)
	}
	type game struct {
		away, home   string
		ar, hr       int
		season, kind string
		status       string
	}
	r := rand.New(rand.NewPCG(17, 2)) //nolint:gosec // test data
	statuses := []string{"final", "final", "final", "failed", "aborted", "scheduled", "in_progress"}
	var games []game
	for i := range 400 {
		a, h := r.IntN(len(teams)), r.IntN(len(teams)-1)
		if h >= a {
			h++
		}
		g := game{away: teams[a], home: teams[h], ar: r.IntN(10), season: season, kind: "season", status: statuses[r.IntN(len(statuses))]}
		g.hr = (g.ar + 1 + r.IntN(9)) % 10 // never the same score: no ties
		switch i % 10 {
		case 7: // the schema allows an exhibition to name a season
			g.kind = "exhibition"
		case 8:
			g.season = "OTHER"
		case 9:
			g.season, g.kind = "", "exhibition"
		}
		games = append(games, g)
		var seasonID any
		if g.season != "" {
			seasonID = g.season
		}
		if _, err := s.WriteDB().ExecContext(ctx, `INSERT INTO games (id, season_id, kind, away_team_id, home_team_id, status, seed,
  engine_version, schema_version, setup_snapshot, away_score, home_score) VALUES (?, ?, ?, ?, ?, ?, 1, 't', 1, '{}', ?, ?)`,
			fmt.Sprintf("H%03d", i), seasonID, g.kind, g.away, g.home, g.status, g.ar, g.hr); err != nil {
			t.Fatal(err)
		}
	}

	want := map[[2]string]store.PairRecord{}
	for _, g := range games {
		if g.season != season || g.kind != "season" || g.status != "final" {
			continue
		}
		win := g.ar > g.hr
		for _, side := range [][2]string{{g.away, g.home}, {g.home, g.away}} {
			rec := want[side]
			rec.TeamID, rec.OpponentID = side[0], side[1]
			if win == (side[0] == g.away) {
				rec.W++
			} else {
				rec.L++
			}
			want[side] = rec
		}
	}
	got, err := s.HeadToHead(ctx, season)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || len(got) == 0 {
		t.Fatalf("%d records, want %d", len(got), len(want))
	}
	byPair := map[[2]string]store.PairRecord{}
	for i, rec := range got {
		if w := want[[2]string{rec.TeamID, rec.OpponentID}]; rec != w {
			t.Errorf("%s vs %s: %+v, want %+v", rec.TeamID, rec.OpponentID, rec, w)
		}
		if prev := got[max(i-1, 0)]; i > 0 && cmp.Or(strings.Compare(prev.TeamID, rec.TeamID), strings.Compare(prev.OpponentID, rec.OpponentID)) >= 0 {
			t.Errorf("%+v after %+v: not sorted", rec, got[i-1])
		}
		byPair[[2]string{rec.TeamID, rec.OpponentID}] = rec
	}
	// Both directions agree.
	for p, rec := range byPair {
		back := byPair[[2]string{p[1], p[0]}]
		if back.W != rec.L || back.L != rec.W {
			t.Errorf("%v: %+v but %+v", p, rec, back)
		}
	}

	// A season without final games has none.
	if got, err := s.HeadToHead(ctx, "NOPE"); err != nil || len(got) != 0 {
		t.Errorf("unknown season: %v %v", got, err)
	}
}
