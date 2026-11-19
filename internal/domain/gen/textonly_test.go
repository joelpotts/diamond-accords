package gen

import (
	"encoding/json"
	"fmt"
	"testing"
)

// TestNamesNeverMoveAnything (E1.7): for a given seed, everything but the
// text is what it was before the lore-aligned names. Each league is
// generated, every name field is blanked (team prefix, mascot,
// abbreviation, colours, park name, league and division names, player
// names), and the result must match the committed copy byte for byte:
// ratings, positions, hands, traits, repertoires, abilities, batting
// orders and park physics. Regenerate (-update) only on purpose.
func TestNamesNeverMoveAnything(t *testing.T) {
	cfg := testConfig(t)
	cfg.Abilities.Pool = AbilityPool{
		Position: []string{"a1", "a2", "a3", "a4"},
		Pitcher:  []string{"p1", "p2", "a1"},
	}
	for _, c := range []struct {
		seed                      uint64
		teams, leagues, divisions int
		mode                      Mode
		neutral                   bool
	}{
		{7, 20, 2, 2, ModeNormal, false},
		{42, 30, 2, 3, ModeSpread, false},
		{3, 6, 2, 1, ModeAllAverage, true},
	} {
		name := fmt.Sprintf("league_seed%d_%d_textless.golden.json", c.seed, c.teams)
		t.Run(name, func(t *testing.T) {
			gl, err := GenerateLeague(LeagueOptions{
				Seed: c.seed, Teams: c.teams, Leagues: c.leagues, DivisionsPerLeague: c.divisions,
				Mode: c.mode, NeutralParks: c.neutral,
			}, cfg)
			if err != nil {
				t.Fatal(err)
			}
			for i := range gl.Leagues {
				gl.Leagues[i].Name = ""
			}
			for i := range gl.Divisions {
				gl.Divisions[i].Name = ""
			}
			for i := range gl.Teams {
				tm := &gl.Teams[i]
				tm.City, tm.Name, tm.Abbrev, tm.Colors, tm.Park.Name = "", "", "", [2]string{}, ""
			}
			for i := range gl.Players {
				p := &gl.Players[i]
				p.FirstName, p.LastName, p.Nickname = "", "", ""
			}
			got, err := json.MarshalIndent(gl, "", " ")
			if err != nil {
				t.Fatal(err)
			}
			checkGolden(t, name, got)
		})
	}
}
