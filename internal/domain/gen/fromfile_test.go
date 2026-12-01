package gen

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"testing"

	"baseball-sim/internal/domain"
)

// E16.2: the persistent league generated from config/league.yaml.

func generateCommitted(t *testing.T, f LeagueFile) GeneratedLeague {
	t.Helper()
	gl, err := GenerateFromFile(f, testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	return gl
}

var fileIDPattern = regexp.MustCompile(`^p_[0-9a-f]{12}$`)

func TestGenerateFromFile(t *testing.T) {
	f := loadCommittedLeague(t, "league.yaml")
	gl := generateCommitted(t, f)
	again := generateCommitted(t, f)
	a, _ := json.Marshal(gl)
	b, _ := json.Marshal(again)
	if string(a) != string(b) {
		t.Fatal("two runs differ")
	}
	if len(gl.Teams) != 20 || len(gl.Players) != 180 || len(gl.Leagues) != 2 || len(gl.Divisions) != 4 {
		t.Fatalf("%d teams, %d players, %d leagues, %d divisions", len(gl.Teams), len(gl.Players), len(gl.Leagues), len(gl.Divisions))
	}
	if gl.Divisions[3].ID != "L2-D2" || gl.Divisions[3].Name != "Downtown" || gl.Leagues[1].Name != "Canyon League" {
		t.Errorf("structure %+v %+v", gl.Leagues, gl.Divisions)
	}
	ids := map[domain.PlayerID]bool{}
	for _, p := range gl.Players {
		if !fileIDPattern.MatchString(string(p.ID)) || ids[p.ID] {
			t.Errorf("player ID %s malformed or repeated", p.ID)
		}
		ids[p.ID] = true
		if err := p.Validate(); err != nil {
			t.Error(err)
		}
	}
	sponsors := map[string]Sponsor{}
	for _, s := range testConfig(t).Names.Teams.Sponsors {
		sponsors[s.Key] = s
	}
	for i, e := range f.Teams() {
		tm := gl.Teams[i]
		if string(tm.ID) != e.ID || tm.City != e.Prefix || tm.Name != e.Mascot || tm.Abbrev != e.Abbrev ||
			tm.Colors != [2]string{e.Colors[0], e.Colors[1]} || tm.Park.Name != e.Park || gl.Sponsors[i] != e.Sponsor {
			t.Errorf("team %d: %+v, file %+v", i+1, tm, e)
		}
		if err := tm.Validate(); err != nil {
			t.Errorf("%s: %v", tm.ID, err)
		}
		park := sponsors[e.Sponsor].Parks[slices.IndexFunc(sponsors[e.Sponsor].Parks, func(p ParkEntry) bool { return p.Name == e.Park })]
		if !slices.Contains(park.Fits, ProfileOf(tm.Park)) {
			t.Errorf("%s: %s is %s, fits %v", tm.ID, e.Park, ProfileOf(tm.Park), park.Fits)
		}
		for k, pos := range lineupPositions {
			if tm.Roster[k] != PlayerIDFor(f.Seed, e.ID, k) || gl.Players[i*9+k].ID != tm.Roster[k] {
				t.Errorf("%s slot %d (%s): roster out of slot order", tm.ID, k, pos)
			}
		}
	}
}

// The worked example in the story, computed independently.
func TestFilePlayerWorkedExample(t *testing.T) {
	if got := PlayerSeedFor(20261130, "aurelian-zephyrs", 0); got != 1205731254591026176 {
		t.Errorf("player seed %d", got)
	}
	if got := PlayerIDFor(20261130, "aurelian-zephyrs", 0); got != "p_754baf4d5d59" {
		t.Errorf("player ID %s", got)
	}
}

// teamPrint is everything random about a team: players, park and lineup.
func teamPrint(t *testing.T, gl GeneratedLeague, id string) string {
	t.Helper()
	i := slices.IndexFunc(gl.Teams, func(tm domain.Team) bool { return string(tm.ID) == id })
	if i < 0 {
		t.Fatalf("no team %s", id)
	}
	tm := gl.Teams[i]
	tm.LeagueID, tm.DivisionID = "", ""
	b, _ := json.Marshal(struct {
		T  domain.Team
		Ps []domain.Player
	}{tm, gl.Players[i*9 : i*9+9]})
	return string(b)
}

func TestFileTeamsDontDependOnOrder(t *testing.T) {
	f := loadCommittedLeague(t, "league.yaml")
	base := generateCommitted(t, f)

	// Reverse the teams inside every division.
	rev := loadCommittedLeague(t, "league.yaml")
	for li := range rev.Leagues {
		for di := range rev.Leagues[li].Divisions {
			slices.Reverse(rev.Leagues[li].Divisions[di].Teams)
		}
	}
	// Swap the two divisions of the first league, names and teams.
	swap := loadCommittedLeague(t, "league.yaml")
	ds := swap.Leagues[0].Divisions
	ds[0], ds[1] = ds[1], ds[0]

	for _, v := range []struct {
		name string
		f    LeagueFile
	}{{"reversed", rev}, {"swapped divisions", swap}} {
		gl := generateCommitted(t, v.f)
		for _, e := range f.Teams() {
			if teamPrint(t, gl, e.ID) != teamPrint(t, base, e.ID) {
				t.Errorf("%s: team %s changed", v.name, e.ID)
			}
		}
	}

	// A new ID changes only that team.
	renamed := loadCommittedLeague(t, "league.yaml")
	renamed.team(1).ID = "aurelian-zephyrs-2"
	gl := generateCommitted(t, renamed)
	for _, e := range f.Teams()[1:] {
		if teamPrint(t, gl, e.ID) != teamPrint(t, base, e.ID) {
			t.Errorf("renaming team 1 changed %s", e.ID)
		}
	}
	if teamPrint(t, gl, "aurelian-zephyrs-2") == teamPrint(t, base, "aurelian-zephyrs") {
		t.Error("a new ID kept the old team's players")
	}
}

func TestGenerateFromFileValidates(t *testing.T) {
	f := loadCommittedLeague(t, "league.yaml")
	f.team(2).Mascot = "Nobody"
	if _, err := GenerateFromFile(f, testConfig(t)); err == nil {
		t.Error("an invalid file generated a league")
	}
}

// ParkFor only draws profiles in fits, at their renormalised shares.
func TestParkForFits(t *testing.T) {
	share := map[string]float64{}
	for _, wp := range windProfiles {
		share[wp.name] = wp.share
	}
	sets := map[string][]string{}
	for _, s := range testConfig(t).Names.Teams.Sponsors {
		for _, p := range s.Parks {
			sets[fmt.Sprint(p.Fits)] = p.Fits
		}
	}
	const n = 10000
	for key, fits := range sets {
		var total float64
		for _, f := range fits {
			total += share[f]
		}
		count := map[string]int{}
		r := stream(1, "parkfor", key)
		for range n {
			p, prof := ParkFor(r, fits)
			if ProfileOf(p) != prof || !slices.Contains(fits, prof) {
				t.Fatalf("%v: drew %s (stored as %s)", fits, prof, ProfileOf(p))
			}
			count[prof]++
		}
		for _, f := range fits {
			if got, want := float64(count[f])/n, share[f]/total; math.Abs(got-want) > 0.02 {
				t.Errorf("%v: %s %.3f, want %.3f", fits, f, got, want)
			}
		}
	}
}
