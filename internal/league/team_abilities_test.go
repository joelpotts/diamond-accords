package league_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/league"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/teamabilities"
)

type noopTeamHook struct{}

func (noopTeamHook) Phases() []hooks.Phase       { return []hooks.Phase{hooks.PhaseInningStart} }
func (noopTeamHook) Handle(*hooks.Context) error { return nil }

func init() {
	teamabilities.Register("test_vendetta", func(domain.TeamID, int, map[string]any) (teamabilities.TeamHook, error) {
		return noopTeamHook{}, nil
	}, teamabilities.Meta{Name: "Vendetta", Description: "Against the {opponent}.", Family: "Grudge",
		Faction: "Accord League", Origin: "Test data.", Version: "1", Announce: teamabilities.AnnouncePregame})
	teamabilities.RegisterAwarder("test_vendetta", func(in teamabilities.AwardInput) []teamabilities.Grant {
		if in.RunnerUp == "" {
			return nil
		}
		return []teamabilities.Grant{{AbilityID: "test_vendetta", TeamID: in.RunnerUp, Source: "runner_up",
			Params: map[string]any{"against": string(in.Champion)}}}
	})
}

// Awarding is idempotent, and the next-season step puts the grants in the
// new season's config (E21.3).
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
	for i, r := range []struct {
		team                string
		champ, runner, last int
	}{{champ, 1, 0, 0}, {runner, 0, 1, 0}, {last, 0, 0, 1}} {
		if _, err := st.WriteDB().Exec(`INSERT INTO season_results (season_id, team_id, final_rank, w, l, champion, runner_up, last_place, crowns) VALUES ('S1', ?, ?, 10, 5, ?, ?, ?, 0)`,
			r.team, i+1, r.champ, r.runner, r.last); err != nil {
			t.Fatal(err)
		}
	}

	award := func() []teamabilities.Grant {
		var gs []teamabilities.Grant
		err := st.WriteTx(ctx, func(q *db.Queries) error {
			var err error
			gs, err = league.AwardTeamAbilities(ctx, q, 1)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return gs
	}
	first := award()
	if len(first) != 1 || string(first[0].TeamID) != runner || first[0].Params["against"] != champ {
		t.Fatalf("grants %+v", first)
	}
	award()
	if n := count(t, st, `SELECT count(*) FROM team_ability_grants WHERE season_number = 2`); n != 1 {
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
	if err := json.Unmarshal([]byte(row.Config), &cfg); err != nil || len(cfg.TeamAbilities) != 1 {
		t.Errorf("stored S2 config: %v %+v", err, cfg.TeamAbilities)
	}
}

func TestSeasonConfigRejectsBadGrants(t *testing.T) {
	cfg := league.Default()
	cfg.TeamAbilities = []teamabilities.Grant{{AbilityID: "nope", TeamID: "t", Source: "x"}}
	if err := cfg.Validate(); err == nil {
		t.Error("an unknown team ability was accepted")
	}
}
