package dto

import (
	"testing"

	"baseball-sim/internal/domain"
	"baseball-sim/internal/hooks"
	"baseball-sim/internal/store"
	"baseball-sim/internal/teamabilities"
)

type noopTeamHook struct{}

func (noopTeamHook) Phases() []hooks.Phase       { return []hooks.Phase{hooks.PhaseInningStart} }
func (noopTeamHook) Handle(*hooks.Context) error { return nil }

func init() {
	for _, id := range []string{"test_reveal_grudge", "test_reveal_injunction"} {
		teamabilities.Register(id, func(domain.TeamID, int, map[string]any) (teamabilities.TeamHook, error) { return noopTeamHook{}, nil },
			teamabilities.Meta{Name: id, Description: "Against the {opponent}.", Family: "Grudge", Faction: "x", Origin: "x", Version: "1",
				Announce: teamabilities.AnnouncePregame})
	}
}

// A team's Reveal entry shows its ability for next season (E21.3): not a
// Settlement's grant, which shows with the Settlement.
func TestRevealTeamAbility(t *testing.T) {
	teams := map[string]store.TeamRef{"A": {ID: "A", City: "Gulp City", Name: "Snackhawks"}, "B": {ID: "B", City: "Helios", Name: "Blackout"}}
	v := &store.RevealView{Teams: []store.RevealTeamView{
		{Team: teams["B"], TeamAbilities: []teamabilities.Grant{
			{AbilityID: "test_reveal_injunction", TeamID: "B", Source: "settlement"},
			{AbilityID: "test_reveal_grudge", TeamID: "B", Source: "runner_up", Params: map[string]any{"against": "A"}},
		}},
		{Team: teams["A"]},
	}, TeamsByID: teams}
	out := NewRevealDTO(v, nil)
	ta := out.Teams[0].TeamAbility
	if ta == nil || ta.ID != "test_reveal_grudge" || ta.Description != "Against the Gulp City Snackhawks." {
		t.Errorf("team ability %+v", ta)
	}
	if out.Teams[1].TeamAbility != nil {
		t.Errorf("a team without grants shows %+v", out.Teams[1].TeamAbility)
	}
}
