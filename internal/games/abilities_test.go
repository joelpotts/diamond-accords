package games_test

import (
	"context"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/abilities/kit"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/mods"
	"baseball-sim/internal/games"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/runner"
)

// steady is a test code ability: at each inning start its pitcher owner
// gets +5 Control for the half and says so, rolling its own RNG first.
type steady struct{ owner domain.PlayerID }

func (steady) Phases() []hooks.Phase { return []hooks.Phase{hooks.PhaseInningStart} }
func (s steady) Handle(hc *hooks.Context) error {
	if hc.State.Pitcher[hc.State.Fielding()].ID != s.owner || !kit.Proc(hc, 0.6) {
		return nil
	}
	hc.AddModifier(kit.SelfModifier("steady", "ability:steady", s.owner, "Control", mods.OpAdd, 5, mods.ThisInning))
	kit.Announce(hc, kit.Announcement{AbilityID: "steady", Name: "Steady", Version: "1", Owner: s.owner, Trigger: "InningStart"})
	return nil
}

func init() {
	abilities.Register("steady", func(owner domain.PlayerID, _ int, _ map[string]any, _ kit.Scaled) (abilities.CodeHook, error) {
		return steady{owner: owner}, nil
	}, abilities.Meta{Name: "Steady", Description: "A test ability.", Faction: "unaffiliated", Origin: "A test.",
		Version: "1", Owner: abilities.OwnerPitcher})
}

// A player's code ability, stored in player_abilities, is planned from the
// roster, stored with the game, and rebuilt from games.hooks on recovery:
// the recovered log is the uninterrupted one.
func TestRosterCodeAbilityRecovers(t *testing.T) {
	e := newEnv(t, 5)
	reg, err := abilities.NewRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	e.svc.Builder.Planner = games.RosterAbilities{Registry: reg}
	ctx := context.Background()
	w := e.st.WriteDB()
	if _, err := w.Exec(`INSERT INTO abilities (id, name, description, kind, definition, version) VALUES ('steady', 'Steady', 'x', 'code', '{}', 1)`); err != nil {
		t.Fatal(err)
	}
	team, _, err := e.st.LoadTeam(ctx, domain.TeamID(e.teams[1]), games.RosterSeason)
	if err != nil {
		t.Fatal(err)
	}
	pitcher := string(team.Pitcher())
	if _, err := w.Exec(`INSERT INTO player_abilities (player_id, ability_id, slot, params) VALUES (?, 'steady', 0, '{}')`, pitcher); err != nil {
		t.Fatal(err)
	}

	ref := e.crashed(t, "EX-A", 77, 300)
	if countCustom(ref) == 0 {
		t.Fatal("the ability never fired in the reference run")
	}
	m, err := hooks.ParseManifest(status(t, e.st, "EX-A").Hooks)
	if err != nil || len(m.Hooks) != 1 || m.Hooks[0].ID != "ability:steady:"+pitcher || m.Hooks[0].Factory != "abilities.code.steady" {
		t.Fatalf("stored hooks %+v %v", m.Hooks, err)
	}
	rep, err := e.recoverer().Recover(ctx, "EX-A", runner.ModeFast, 0)
	if err != nil || rep.Outcome != games.OutcomeResumed {
		t.Fatalf("%+v %v", rep, err)
	}
	if res := e.wait(t); res.Status != runner.StatusFinal {
		t.Fatalf("result %+v", res)
	}
	sameLog(t, stored(t, e.st, "EX-A"), ref)
}

// The sample queries in docs/abilities.md: they count a season's ability
// triggers and use the partial index (E9.4).
const (
	triggersPerAbility = `
SELECT g.season_id, json_extract(e.payload, '$.abilityId') AS ability, count(*) AS triggers
FROM game_events e JOIN games g ON g.id = e.game_id
WHERE e.type = 'custom' AND json_extract(e.payload, '$.subtype') = 'ability_triggered'
GROUP BY 1, 2 ORDER BY 3 DESC`
	activeOutcomes = `
SELECT e.type, count(*)
FROM game_events e, json_each(e.tags) t
WHERE t.value = 'ability_active:steady' AND e.type IN ('hit', 'home_run', 'out', 'strikeout', 'walk')
GROUP BY 1 ORDER BY 1`
)

func TestAbilityQueries(t *testing.T) {
	e := newEnv(t, 5)
	reg, _ := abilities.NewRegistry(nil)
	e.svc.Builder.Planner = games.RosterAbilities{Registry: reg}
	ctx := context.Background()
	w := e.st.WriteDB()
	team, _, err := e.st.LoadTeam(ctx, domain.TeamID(e.teams[1]), games.RosterSeason)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO abilities (id, name, description, kind, definition, version) VALUES ('steady', 'Steady', 'x', 'code', '{}', 1)`,
		`INSERT INTO player_abilities (player_id, ability_id, slot, params) VALUES ('` + string(team.Pitcher()) + `', 'steady', 0, '{}')`,
	} {
		if _, err := w.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	ref := e.crashed(t, "EX-Q", 77, -1) // the whole game stored
	want := countCustom(ref)
	var season *string
	var ability string
	var n int
	if err := e.st.ReadDB().QueryRow(triggersPerAbility).Scan(&season, &ability, &n); err != nil {
		t.Fatal(err)
	}
	if ability != "steady" || n != want {
		t.Errorf("query: %s %d, want steady %d", ability, n, want)
	}
	rows, err := e.st.ReadDB().Query(`EXPLAIN QUERY PLAN` + triggersPerAbility)
	if err != nil {
		t.Fatal(err)
	}
	plan := ""
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan += detail + "\n"
	}
	if !strings.Contains(plan, "game_events_ability_triggered") {
		t.Errorf("the query doesn't use the partial index:\n%s", plan)
	}
	// Outcomes of plate appearances the ability shaped: some exist.
	if r, err := e.st.ReadDB().Query(activeOutcomes); err != nil {
		t.Fatal(err)
	} else {
		total := 0
		for r.Next() {
			var typ string
			var c int
			_ = r.Scan(&typ, &c)
			total += c
		}
		if total == 0 {
			t.Error("no outcomes tagged ability_active:steady")
		}
	}
}
