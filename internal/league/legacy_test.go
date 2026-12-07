package league_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/league"
	"baseball-sim/internal/store"
)

// legacyLeague is a file league with season 1 closed (home champion with
// two crowns), its Reveal's Hopper rows for away (a reset, one return from
// the pool and one new player) and season 2 created. It returns the store,
// season 2, away and home, and the returned player.
func legacyLeague(t *testing.T) (*store.Store, league.CreatedSeason, string, string, domain.PlayerID) {
	t.Helper()
	st, seed, _ := fileLeague(t)
	ctx := context.Background()
	if _, err := league.CreateNextSeason(ctx, st, spec(seed, 1, monday)); err != nil {
		t.Fatal(err)
	}
	var away, home string
	if err := st.ReadDB().QueryRow("SELECT away_team_id, home_team_id FROM games WHERE id = 'S1-G0001'").Scan(&away, &home); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := st.WriteDB().Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO season_results (season_id, team_id, final_rank, w, l, champion, runner_up, last_place, crowns) VALUES ('S1', ?, 1, 10, 5, 1, 0, 0, 2)`, home)
	exec(`UPDATE teams SET crowns = 2 WHERE id = ?`, home)
	var players []string
	rows, err := st.ReadDB().Query(`SELECT player_id FROM roster_entries WHERE season_id = ? AND team_id = ? ORDER BY player_id LIMIT 2`, league.CurrentRosterSeason, away)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		players = append(players, id)
	}
	rows.Close()
	at := "2026-12-13T12:00:00Z"
	exec(`INSERT INTO offseason_changes (season_id, seq, reveal_order, team_id, source, kind, revealed_at) VALUES ('S1', 1, 21, ?, 'hopper', 'hopper_reset', ?)`, away, at)
	exec(`INSERT INTO offseason_changes (season_id, seq, reveal_order, team_id, source, kind, player_id, after, revealed_at) VALUES ('S1', 2, 21, ?, 'hopper', 'hopper_in', ?, '{"extra":{"source":"pool"}}', ?)`, away, players[0], at)
	exec(`INSERT INTO offseason_changes (season_id, seq, reveal_order, team_id, source, kind, player_id, after, revealed_at) VALUES ('S1', 3, 21, ?, 'hopper', 'hopper_in', ?, '{"extra":{"source":"generated"}}', ?)`, away, players[1], at)
	if err := league.SetStatus(ctx, st, "S1", league.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	s2, err := league.CreateNextSeason(ctx, st, spec(seed, 2, monday.AddDate(0, 0, 7)))
	if err != nil {
		t.Fatal(err)
	}
	return st, s2, away, home, domain.PlayerID(players[0])
}

func TestTeamLegacy(t *testing.T) {
	st, s2, away, home, returned := legacyLeague(t)
	ctx := context.Background()
	other := ""
	if err := st.ReadDB().QueryRow(`SELECT id FROM teams WHERE id NOT IN (?, ?) ORDER BY id LIMIT 1`, away, home).Scan(&other); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, team, season string
		day                int
		want               *domain.TeamLegacy
	}{
		{"the Hoppered team on day 1: new faces and its return", away, s2.ID, 1, &domain.TeamLegacy{NewFaces: true, Returned: []domain.PlayerID{returned}}},
		{"on day 3, still new faces", away, s2.ID, store.NewFacesDays, &domain.TeamLegacy{NewFaces: true, Returned: []domain.PlayerID{returned}}},
		{"from day 4, only the return", away, s2.ID, store.NewFacesDays + 1, &domain.TeamLegacy{Returned: []domain.PlayerID{returned}}},
		{"the defending champion with two crowns", home, s2.ID, 1, &domain.TeamLegacy{Crowns: 2, Defending: true}},
		{"a team with no history", other, s2.ID, 1, nil},
		{"season 1 has no previous season: crowns only", home, "S1", 1, &domain.TeamLegacy{Crowns: 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := st.TeamLegacy(ctx, tc.team, tc.season, tc.day)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("legacy %+v, want %+v", got, tc.want)
			}
		})
	}
	if _, err := st.TeamLegacy(ctx, home, "nope", 1); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown season: %v", err)
	}
}

// A season game's setup carries both legacies; without a LegacyReader, or
// with the legacy blanked, the snapshot is byte-identical (the engine
// never reads it).
func TestSetupFreezesLegacy(t *testing.T) {
	st, s2, away, home, returned := legacyLeague(t)
	ctx := context.Background()
	g := league.StartableGame{ID: "S2-G0001", GameDay: 1, Away: away, Home: home, Seed: 99}
	with, err := league.BuilderSetups{Builder: builder(t, st), Legacy: st}.PrepareSetup(ctx, s2.ID, s2.Config, g)
	if err != nil {
		t.Fatal(err)
	}
	without, err := league.BuilderSetups{Builder: builder(t, st)}.PrepareSetup(ctx, s2.ID, s2.Config, g)
	if err != nil {
		t.Fatal(err)
	}
	if l := with.Snapshot.Away.Team.Legacy; l == nil || !l.NewFaces || !l.Returns(returned) {
		t.Errorf("away legacy %+v", l)
	}
	if l := with.Snapshot.Home.Team.Legacy; l == nil || l.Crowns != 2 || !l.Defending {
		t.Errorf("home legacy %+v", l)
	}
	if l := with.Setup.Away.Team.Legacy; l == nil || !l.NewFaces {
		t.Errorf("the engine setup's away legacy %+v", l)
	}
	withJSON, _, err := with.Rows()
	if err != nil {
		t.Fatal(err)
	}
	withoutJSON, _, err := without.Rows()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(withJSON, `"legacy":{"newFaces":true,"returned":["`+string(returned)+`"]}`) || strings.Contains(withoutJSON, "legacy") {
		t.Errorf("legacy in the stored snapshot: with %v, without %v", strings.Contains(withJSON, "legacy"), strings.Contains(withoutJSON, "legacy"))
	}
	with.Snapshot.Away.Team.Legacy, with.Snapshot.Home.Team.Legacy = nil, nil
	if blanked, _, _ := with.Rows(); blanked != withoutJSON {
		t.Error("the legacy changed more of the snapshot than its own field")
	}
}
