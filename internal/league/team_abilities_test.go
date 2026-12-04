package league_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"baseball-sim/internal/league"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/teamabilities"
)

// Awarding is idempotent, and the next-season step puts the grants in the
// new season's config (E21.3): exactly one Grudge for the runner-up
// against the champion (E21.4) and one Underdog ability for last place
// (E21.5), which move to the next runner-up and last place a season
// later.
func TestAwardTeamAbilities(t *testing.T) {
	st, seed, _ := fileLeague(t)
	ctx := context.Background()
	if _, err := league.CreateNextSeason(ctx, st, spec(seed, 1, monday)); err != nil {
		t.Fatal(err)
	}
	var teams []string
	rows, err := st.ReadDB().Query(`SELECT id FROM teams ORDER BY id LIMIT 3`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		teams = append(teams, id)
	}
	rows.Close()
	champ, runner, last := teams[0], teams[1], teams[2]
	results := func(season, champ, runner, last string) {
		t.Helper()
		for i, r := range []struct {
			team                string
			champ, runner, last int
		}{{champ, 1, 0, 0}, {runner, 0, 1, 0}, {last, 0, 0, 1}} {
			if _, err := st.WriteDB().Exec(`INSERT INTO season_results (season_id, team_id, final_rank, w, l, champion, runner_up, last_place, crowns) VALUES (?, ?, ?, 10, 5, ?, ?, ?, 0)`,
				season, r.team, i+1, r.champ, r.runner, r.last); err != nil {
				t.Fatal(err)
			}
		}
	}
	results("S1", champ, runner, last)

	awardFor := func(closed int) []teamabilities.Grant {
		var gs []teamabilities.Grant
		err := st.WriteTx(ctx, func(q *db.Queries) error {
			var err error
			gs, err = league.AwardTeamAbilities(ctx, q, closed)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return gs
	}
	first := awardFor(1)
	checkGrants(t, first, runner, champ, last)
	awardFor(1)
	if n := count(t, st, `SELECT count(*) FROM team_ability_grants WHERE season_number = 2`); n != 2 {
		t.Errorf("%d grant rows after awarding twice", n)
	}

	if err := league.SetStatus(ctx, st, "S1", league.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	s2, err := league.CreateNextSeason(ctx, st, spec(seed, 2, monday.AddDate(0, 0, 7)))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s2.Config.TeamAbilities, first) {
		t.Errorf("S2 config %+v, want %+v", s2.Config.TeamAbilities, first)
	}
	row, err := st.R.GetSeason(ctx, "S2")
	if err != nil {
		t.Fatal(err)
	}
	var cfg league.SeasonConfig
	if err := json.Unmarshal([]byte(row.Config), &cfg); err != nil || len(cfg.TeamAbilities) != 2 {
		t.Errorf("stored S2 config: %v %+v", err, cfg.TeamAbilities)
	}

	// Season 2: the old champion finishes second behind the old last.
	results("S2", last, champ, runner)
	if err := league.SetStatus(ctx, st, "S2", league.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	s3, err := league.CreateNextSeason(ctx, st, spec(seed, 3, monday.AddDate(0, 0, 14)))
	if err != nil {
		t.Fatal(err)
	}
	checkGrants(t, s3.Config.TeamAbilities, champ, last, runner)
}

// checkGrants wants exactly the Grudge for runnerUp against champ and one
// Underdog ability for last.
func checkGrants(t *testing.T, gs []teamabilities.Grant, runnerUp, champ, last string) {
	t.Helper()
	var grudge, underdog []teamabilities.Grant
	for _, g := range gs {
		switch {
		case g.AbilityID == teamabilities.GrudgeID:
			grudge = append(grudge, g)
		case slices.Contains(teamabilities.UnderdogIDs, g.AbilityID):
			underdog = append(underdog, g)
		default:
			t.Errorf("unexpected grant %+v", g)
		}
	}
	if len(grudge) != 1 || string(grudge[0].TeamID) != runnerUp || grudge[0].Params["against"] != champ {
		t.Errorf("Grudge grants %+v, want one for %s against %s", grudge, runnerUp, champ)
	}
	if len(underdog) != 1 || string(underdog[0].TeamID) != last || underdog[0].Source != "last_place" {
		t.Errorf("Underdog grants %+v, want one for %s", underdog, last)
	}
}

func TestSeasonConfigRejectsBadGrants(t *testing.T) {
	cfg := league.Default()
	cfg.TeamAbilities = []teamabilities.Grant{{AbilityID: "nope", TeamID: "t", Source: "x"}}
	if err := cfg.Validate(); err == nil {
		t.Error("an unknown team ability was accepted")
	}
}
