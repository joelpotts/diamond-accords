package store_test

import (
	"context"
	"testing"

	"baseball-sim/internal/store"
	"baseball-sim/internal/store/storetest"
)

// historyLeague seeds four teams and four seasons straight into the
// tables (E23.2):
//   - S1: audited and revealed, with a sky and a Hopper reset of the champion
//     (one return);
//   - S2: audited, not revealed (its sky is still secret);
//   - S3: closed, not audited;
//   - S4: running, with standings.
func historyLeague(t *testing.T) (*store.Store, []string, []string) {
	t.Helper()
	st := storetest.New(t)
	teams := storetest.LeagueShaped(t, st, 4, 1, 1)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := st.WriteDB().Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var players []string
	rows, err := st.ReadDB().Query(`SELECT player_id FROM roster_entries WHERE team_id = ? ORDER BY slot LIMIT 2`, teams[0])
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
	_ = rows.Close()

	for i, s := range []struct{ id, status string }{{"S1", "completed"}, {"S2", "completed"}, {"S3", "completed"}, {"S4", "running"}} {
		exec(`INSERT INTO seasons (id, name, status, number) VALUES (?, ?, ?, ?)`, s.id, "Season "+s.id, s.status, i+1)
	}
	exec(`UPDATE seasons SET sky_name = 'Warning-Light Red', sky_hex = '#C8102E' WHERE id IN ('S1', 'S2')`)

	// results: id, rank, w, l, rs, ra, crowns, champion, runner-up, last
	type res struct {
		team                int
		rank, w, l, rs, ra  int
		crowns              int
		champ, runner, last int
	}
	results := map[string][]res{
		"S1": {{0, 1, 70, 44, 600, 450, 3, 1, 0, 0}, {1, 2, 60, 54, 520, 500, 0, 0, 1, 0}, {2, 3, 55, 59, 480, 480, 0, 0, 0, 0}, {3, 4, 43, 71, 400, 560, 0, 0, 0, 1}},
		"S2": {{1, 1, 70, 44, 712, 470, 1, 1, 0, 0}, {2, 2, 69, 45, 500, 401, 0, 0, 1, 0}, {0, 3, 60, 54, 500, 500, 0, 0, 0, 0}, {3, 4, 31, 83, 380, 700, 0, 0, 0, 1}},
		"S3": {{3, 1, 99, 15, 900, 300, 1, 1, 0, 0}, {0, 2, 60, 54, 500, 500, 0, 0, 1, 0}, {1, 3, 50, 64, 500, 500, 1, 0, 0, 0}, {2, 4, 20, 94, 300, 900, 0, 0, 0, 1}},
	}
	for season, rs := range results {
		for _, r := range rs {
			exec(`INSERT INTO season_results (season_id, team_id, final_rank, w, l, champion, runner_up, last_place, crowns) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				season, teams[r.team], r.rank, r.w, r.l, r.champ, r.runner, r.last, r.crowns)
			exec(`INSERT INTO standings (season_id, team_id, w, l, rs, ra) VALUES (?, ?, ?, ?, ?, ?)`, season, teams[r.team], r.w, r.l, r.rs, r.ra)
		}
	}
	// the running season: a huge record that must never show
	exec(`INSERT INTO standings (season_id, team_id, w, l, rs, ra) VALUES ('S4', ?, 100, 0, 9999, 1)`, teams[2])

	for _, s := range []string{"S1", "S2"} {
		exec(`INSERT INTO offseason_audits (season_id, audited_at, categories_version, items_version) VALUES (?, '2026-12-05T00:00:00Z', 'c', 'i')`, s)
	}
	exec(`INSERT INTO offseason_reveals (season_id, revealed_at, items_version) VALUES ('S1', '2026-12-06T12:00:00Z', 'i')`)
	at := "2026-12-06T12:00:00Z"
	exec(`INSERT INTO offseason_changes (season_id, seq, reveal_order, team_id, source, kind, before, after, revealed_at)
		VALUES ('S1', 1, 5, ?, 'hopper', 'hopper_reset', '{"extra":{"crowns":3}}', '{"extra":{"crowns":0}}', ?)`, teams[0], at)
	exec(`INSERT INTO offseason_changes (season_id, seq, reveal_order, team_id, source, kind, player_id, after, revealed_at)
		VALUES ('S1', 2, 5, ?, 'hopper', 'hopper_in', ?, '{"extra":{"order":1,"position":"C","source":"pool","lastTeamId":"`+teams[3]+`","lastSeasonNumber":1}}', ?)`, teams[0], players[0], at)
	exec(`INSERT INTO offseason_changes (season_id, seq, reveal_order, team_id, source, kind, player_id, after, revealed_at)
		VALUES ('S1', 3, 5, ?, 'hopper', 'hopper_in', ?, '{"extra":{"order":2,"position":"1B","source":"generated"}}', ?)`, teams[0], players[1], at)
	exec(`INSERT INTO hopper_pool (player_id, left_team_id, position, entered_season, entered_at) VALUES (?, ?, 'SS', 1, ?)`, players[1], teams[0], at)
	return st, teams, players
}

func TestHistory(t *testing.T) {
	st, teams, _ := historyLeague(t)
	v, err := st.History(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	// audited seasons only, newest first; the sky only once revealed
	if len(v.Seasons) != 2 || v.Seasons[0].ID != "S2" || v.Seasons[1].ID != "S1" {
		t.Fatalf("seasons %+v", v.Seasons)
	}
	if v.Seasons[0].Sky != nil {
		t.Errorf("S2's sky before its Reveal: %+v", v.Seasons[0].Sky)
	}
	if s := v.Seasons[1]; s.Number != 1 || s.Sky == nil || *s.Sky != (store.Sky{Name: "Warning-Light Red", Hex: "#C8102E"}) {
		t.Errorf("S1 %+v", s)
	}

	// S3 (closed, not audited) and S4 (running) never appear
	if len(v.Results) != 8 {
		t.Fatalf("%d results", len(v.Results))
	}
	for _, r := range v.Results {
		if r.SeasonID != "S1" && r.SeasonID != "S2" {
			t.Errorf("an unaudited season's result: %+v", r)
		}
		if r.RS == 9999 || r.W == 99 || r.W == 100 {
			t.Errorf("a sealed number: %+v", r)
		}
	}
	if r := v.Results[0]; r.SeasonID != "S1" || r.Rank != 1 || r.RS != 600 || r.RA != 450 || !r.Champion || r.Crowns != 3 {
		t.Errorf("first result %+v", r)
	}

	if len(v.Resets) != 1 || v.Resets[0].Team.ID != teams[0] || v.Resets[0].SeasonNumber != 1 || len(v.Resets[0].Arrived) != 2 {
		t.Errorf("resets %+v", v.Resets)
	}
	if v.PoolCount != 1 || len(v.Teams) != 4 {
		t.Errorf("pool %d teams %d", v.PoolCount, len(v.Teams))
	}
}

func TestHistoryEmpty(t *testing.T) {
	st := storetest.New(t)
	storetest.LeagueShaped(t, st, 4, 1, 1)
	v, err := st.History(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Seasons) != 0 || len(v.Results) != 0 || len(v.Resets) != 0 || v.PoolCount != 0 || len(v.Teams) != 4 {
		t.Errorf("empty league %+v", v)
	}
}
