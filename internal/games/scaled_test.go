package games_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/domain"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/games"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store/storetest"
)

// leadership is the Captain's Leadership in the test: an odd value, so a
// search of the stored hooks can't mistake it for anything else.
const leadership = 83

// A scaled data ability (E24.4) in a stored game: the owner's Leadership
// reaches the ability through the setup snapshot, never games.hooks; the
// payload hides the scaled amount; and recovery replays the same log.
func TestScaledAbilityInAStoredGame(t *testing.T) {
	e := newEnv(t, 5)
	root := storetest.Root(t)
	c, err := simcfg.Load(filepath.Join(root, "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := abilities.LoadDir(filepath.Join(root, "content", "abilities"), abilities.Options{Params: abilities.ParamKeys(c.Params)})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := abilities.NewRegistry(cat)
	if err != nil {
		t.Fatal(err)
	}
	e.svc.Builder.Planner = games.RosterAbilities{Registry: reg}
	ctx := context.Background()
	team, _, err := e.st.LoadTeam(ctx, domain.TeamID(e.teams[1]), games.RosterSeason)
	if err != nil {
		t.Fatal(err)
	}
	owner := string(team.Lineup[0].PlayerID)
	w := e.st.WriteDB()
	def, _ := cat.Definition("captain")
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO abilities (id, name, description, kind, definition, version) VALUES ('captain', 'Captain', 'x', 'data', ?, 1)`, []any{string(def)}},
		{`INSERT INTO player_abilities (player_id, ability_id, slot, params) VALUES (?, 'captain', 0, '{}')`, []any{owner}},
		{`UPDATE player_attributes SET attrs = json_set(attrs, '$.Leadership', ?) WHERE player_id = ?`, []any{leadership, owner}},
	} {
		if _, err := w.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}

	ref := e.crashed(t, "EX-S", 2, 300) // seed 2: the owner reaches base with a teammate up
	var fired []events.AbilityTriggered
	for _, ev := range ref {
		if cp, ok := ev.Payload.(events.Custom); ok && cp.Subtype == "ability_triggered" {
			at, err := events.ParseAbilityTriggered(cp)
			if err != nil {
				t.Fatal(err)
			}
			fired = append(fired, at)
			raw, _ := json.Marshal(cp.Fields)
			if strings.Contains(string(raw), `"amount"`) {
				t.Errorf("the payload shows a scaled amount: %s", raw)
			}
		}
	}
	if len(fired) == 0 || fired[0].AbilityID != "captain" || !fired[0].Effects[0].Scaled {
		t.Fatalf("captain never announced, or not scaled: %+v", fired)
	}

	// games.hooks: no value equal to the owner's Leadership, under any key.
	hooksJSON := status(t, e.st, "EX-S").Hooks
	m, err := hooks.ParseManifest(hooksJSON)
	if err != nil || len(m.Hooks) != 1 {
		t.Fatalf("stored hooks %+v %v", m.Hooks, err)
	}
	var doc any
	if err := json.Unmarshal([]byte(hooksJSON), &doc); err != nil {
		t.Fatal(err)
	}
	if path, ok := findNumber(doc, leadership, "$"); ok {
		t.Errorf("games.hooks holds the owner's Leadership (%d) at %s: %s", leadership, path, hooksJSON)
	}

	rep, err := e.recoverer().Recover(ctx, "EX-S", runner.ModeFast, 0)
	if err != nil || rep.Outcome != games.OutcomeResumed {
		t.Fatalf("%+v %v", rep, err)
	}
	if res := e.wait(t); res.Status != runner.StatusFinal {
		t.Fatalf("result %+v", res)
	}
	sameLog(t, stored(t, e.st, "EX-S"), ref)
}

// findNumber reports where in a JSON value the number n appears.
func findNumber(v any, n float64, path string) (string, bool) {
	switch x := v.(type) {
	case float64:
		return path, x == n
	case string:
		return path, strings.Contains(x, strconv.Itoa(int(n)))
	case []any:
		for i, e := range x {
			if p, ok := findNumber(e, n, path+"["+strconv.Itoa(i)+"]"); ok {
				return p, true
			}
		}
	case map[string]any:
		for k, e := range x {
			if p, ok := findNumber(e, n, path+"."+k); ok {
				return p, true
			}
		}
	}
	return "", false
}
