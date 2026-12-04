package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// simcli team-abilities (E21.4): the same output for any --workers, a
// JSON copy with the header and the five metrics, and the Grudge helps
// its team; bad flags fail with a reason.
func TestTeamAbilitiesCommand(t *testing.T) {
	testEnv(t)
	jsonPath := filepath.Join(t.TempDir(), "report.json")
	args := []string{"team-abilities", "--ability", "grudge", "--games", "200", "--seed", "3"}
	one, stderr, code := simcli(t, append(args, "--workers", "1", "--json", jsonPath)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	three, _, _ := simcli(t, append(args, "--workers", "3")...)
	if one != three {
		t.Errorf("--workers changed the output:\n%s\n%s", one, three)
	}
	for _, want := range []string{"A/B, grudge, 200 games", "seed 3", "runs/game", "win%", "batters AVG", "batters SLG", "pitcher RA/9"} {
		if !strings.Contains(one, want) {
			t.Errorf("output lacks %q:\n%s", want, one)
		}
	}
	b, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var r teamABReport
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Ability != "grudge" || r.Games != 200 || r.Seed != 3 || r.EngineVersion == "" || len(r.Metrics) != 5 {
		t.Fatalf("report %+v", r)
	}
	if runs := r.Metrics[0]; runs.Name != "runs/game" || runs.Delta.CILow <= 0 {
		t.Errorf("the Grudge didn't add runs: %+v", runs)
	}

	for name, a := range map[string][]string{
		"no ability":      {"--games", "10"},
		"unknown ability": {"--ability", "nope"},
		"bad games":       {"--ability", "grudge", "--games", "1"},
	} {
		t.Run(name, func(t *testing.T) {
			_, stderr, code := simcli(t, append([]string{"team-abilities"}, a...)...)
			if code == 0 || stderr == "" {
				t.Errorf("exit %d, stderr %q: want a failure with a reason", code, stderr)
			}
		})
	}
}
