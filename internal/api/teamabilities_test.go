package api

import (
	"strings"
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/store/storetest"
	"baseball-sim/internal/teamabilities"
)

type noopTeamHook struct{}

func (noopTeamHook) Phases() []hooks.Phase       { return []hooks.Phase{hooks.PhaseInningStart} }
func (noopTeamHook) Handle(*hooks.Context) error { return nil }

func init() {
	teamabilities.Register("test_badge", func(domain.TeamID, int, map[string]any) (teamabilities.TeamHook, error) {
		return noopTeamHook{}, nil
	}, teamabilities.Meta{Name: "The Test Grudge", Description: "Plays harder against the {opponent}.", Family: "Grudge",
		Faction: "SECRET FACTION", Origin: "SECRET ORIGIN", Version: "1", Announce: teamabilities.AnnouncePregame})
}

// Standings rows and the team page list the season's team abilities
// (E21.3): family, name and the description with {opponent} filled; never
// params, faction or origin.
func TestTeamAbilityBadges(t *testing.T) {
	e := newLeagueEnv(t)
	if _, err := e.st.WriteDB().Exec(`UPDATE seasons SET config = json_set(config, '$.teamAbilities', json(?)) WHERE id = ?`,
		`[{"abilityId": "test_badge", "teamId": "`+e.teams[1]+`", "params": {"against": "`+e.teams[0]+`"}, "source": "runner_up"}]`, storetest.Season); err != nil {
		t.Fatal(err)
	}
	opp := raw(t, e, "/api/v1/teams/"+e.teams[0])
	oppName := opp["city"].(string) + " " + opp["name"].(string)
	if got := opp["teamAbilities"].([]any); len(got) != 0 {
		t.Errorf("the opponent shows badges: %v", got)
	}

	tm := raw(t, e, "/api/v1/teams/"+e.teams[1])
	badges := tm["teamAbilities"].([]any)
	if len(badges) != 1 {
		t.Fatalf("badges %v", badges)
	}
	b := badges[0].(map[string]any)
	if got := keys(b); got != "description,family,id,name" || b["family"] != "Grudge" || b["name"] != "The Test Grudge" ||
		b["description"] != "Plays harder against the "+oppName+"." {
		t.Errorf("badge %v", b)
	}

	st := raw(t, e, "/api/v1/seasons/"+storetest.Season+"/standings")
	found := 0
	for _, l := range st["leagues"].([]any) {
		for _, d := range l.(map[string]any)["divisions"].([]any) {
			for _, row := range d.(map[string]any)["teams"].([]any) {
				r := row.(map[string]any)
				delete(r, "rs")
				delete(r, "ra")
				delete(r, "diff")
				if got := keys(r); got != "crowns,gb,l,last10,pct,streak,team,teamAbilities,w" {
					t.Errorf("standings row keys %s", got)
				}
				if r["team"].(map[string]any)["id"] == e.teams[1] {
					found += len(r["teamAbilities"].([]any))
				}
			}
		}
	}
	if found != 1 {
		t.Errorf("%d badges on the standings row", found)
	}
	for _, path := range []string{"/api/v1/teams/" + e.teams[1], "/api/v1/seasons/" + storetest.Season + "/standings", "/api/v1/seasons/" + storetest.Season} {
		body := e.get(path).Body.String()
		for _, bad := range []string{"SECRET", "\"params\"", "teamAbilities\":[{\"abilityId"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s contains %q", path, bad)
			}
		}
	}
}
