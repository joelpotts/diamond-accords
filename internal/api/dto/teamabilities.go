package dto

import (
	"encoding/json"
	"strings"

	"baseball-sim/internal/teamabilities"
)

// TeamAbilityDTO is a team ability's badge (E21.3): its family, name and
// description, with {opponent} filled with the opponent's full name.
// Never its params, faction or origin.
type TeamAbilityDTO struct {
	ID          string `json:"id"`
	Family      string `json:"family"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// TeamAbilityBadges are a team's badges from a season's grants, in grant
// order; teamNames gives full names ("City Name") by team ID for
// {opponent} (the grant's "against" param). Grants of abilities this
// binary doesn't know are left out.
func TeamAbilityBadges(grants []teamabilities.Grant, team string, teamNames map[string]string) []TeamAbilityDTO {
	out := []TeamAbilityDTO{}
	for _, g := range grants {
		if string(g.TeamID) != team {
			continue
		}
		if d, ok := TeamAbilityBadge(g, teamNames); ok {
			out = append(out, d)
		}
	}
	return out
}

// TeamAbilityBadge is one grant's badge; ok is false for an unknown ability.
func TeamAbilityBadge(g teamabilities.Grant, teamNames map[string]string) (TeamAbilityDTO, bool) {
	m, ok := teamabilities.Lookup(g.AbilityID)
	if !ok {
		return TeamAbilityDTO{}, false
	}
	desc := m.Description
	if strings.Contains(desc, "{opponent}") {
		against, _ := g.Params["against"].(string)
		name := teamNames[against]
		if name == "" {
			name = "their rival"
		}
		desc = strings.ReplaceAll(desc, "{opponent}", name)
	}
	return TeamAbilityDTO{ID: g.AbilityID, Family: m.Family, Name: m.Name, Description: desc}, true
}

// SeasonTeamAbilities reads a season config's team ability grants (the
// config's teamAbilities; nil when it has none).
func SeasonTeamAbilities(config json.RawMessage) []teamabilities.Grant {
	var cfg struct {
		TeamAbilities []teamabilities.Grant `json:"teamAbilities"`
	}
	_ = json.Unmarshal(config, &cfg)
	return cfg.TeamAbilities
}
