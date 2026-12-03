package weekend

import (
	"context"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/offseason"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

// Each role, lineup and pitch item (E19.4), applied to every team and
// saved: the next season's teams (the roster season) load and validate,
// and a closed season's lineups don't move.
func TestRoleItemsSaveValidTeams(t *testing.T) {
	ctx := context.Background()
	for _, id := range []string{"mound_audition", "batting_order_rewrite", "position_swap", "switch_hitting_course", "new_pitch_patent", "pitch_polish"} {
		t.Run(id, func(t *testing.T) {
			e := newEnv(t)
			if _, err := e.st.WriteDB().Exec(`INSERT INTO seasons (id, name, config, status) VALUES ('S1', 'Season 1', '{}', 'completed')`); err != nil {
				t.Fatal(err)
			}
			if _, err := e.st.WriteDB().Exec(`INSERT INTO lineups (team_id, season_id, slots) SELECT team_id, 'S1', slots FROM lineups WHERE season_id = ?`, storetest.Season); err != nil {
				t.Fatal(err)
			}
			closed := e.rows(t, `SELECT team_id || slots FROM lineups WHERE season_id = 'S1' ORDER BY team_id`)
			it, _ := e.a.Items.Get(id)
			applied := 0
			err := e.st.WriteTx(ctx, func(q *db.Queries) error {
				l, err := store.LoadOffseasonLeague(ctx, q, storetest.Season)
				if err != nil {
					return err
				}
				stats, err := store.LoadOffseasonStats(ctx, q, storetest.Season)
				if err != nil {
					return err
				}
				for i, tm := range l.Teams {
					tm.FinalRank = i + 1
				}
				c := &offseason.Context{Season: storetest.Season, Seed: 99, League: l, Stats: stats, Abilities: e.a.Abilities,
					Weights: e.a.Weights, Caps: offseason.DefaultCaps}
				for _, tm := range l.Teams {
					if !it.Eligible(c, tm.ID) {
						continue
					}
					tg, err := it.ChooseTargets(c, tm.ID, offseason.ItemStream(c.Seed, tm.ID, id))
					if err != nil {
						return err
					}
					changes, err := it.Apply(c, tm.ID, tg)
					if err != nil {
						return err
					}
					applied += len(changes)
				}
				_, err = store.SaveOffseasonLeague(ctx, q, l, storetest.Season, e.a.Weights)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			if applied == 0 {
				t.Skipf("%s applied to no team of this fixture", id)
			}
			for _, team := range e.teams {
				tm, players, err := e.st.LoadTeam(ctx, domain.TeamID(team), storetest.Season)
				if err != nil {
					t.Fatal(err)
				}
				if err := tm.Validate(); err != nil {
					t.Errorf("%s: %v", team, err)
				}
				for _, p := range players {
					if err := p.Validate(); err != nil {
						t.Errorf("%s: %v", team, err)
					}
				}
				if p := tm.Pitcher(); len(players) == 0 || p == "" {
					t.Errorf("%s: no pitcher", team)
				}
			}
			if got := e.rows(t, `SELECT team_id || slots FROM lineups WHERE season_id = 'S1' ORDER BY team_id`); !slices.Equal(got, closed) || len(got) != len(e.teams) {
				t.Error("the closed season's lineups changed")
			}
		})
	}
}
