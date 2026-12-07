package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	ms "baseball-sim/internal/calibration/multiseason"
)

// seasonsArgs runs `seasons` on the dev league with 10-game seasons.
func seasonsArgs(t *testing.T, extra ...string) []string {
	t.Helper()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "season.yaml")
	if err := os.WriteFile(cfg, []byte("gamesPerTeam: 10\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return append([]string{"seasons", "--league", "../../config/league.dev.yaml", "--cycle", "../../config/cycle.default.yaml",
		"--season-config", cfg, "--gate", "../../config/multiseason.yaml", "--targets", "../../config/calibration.yaml",
		"--seed", "2"}, extra...)
}

// Two dev seasons: the text report's sections, the JSON, --from
// rendering it as Markdown without running, and the user's database is
// never created.
func TestSeasons(t *testing.T) {
	dbPath := testEnv(t)
	t.Setenv("RATINGS_CONFIG_PATH", "../../config/ratings.yaml")
	jsonPath := filepath.Join(t.TempDir(), "r.json")
	out, stderr, code := simcli(t, seasonsArgs(t, "--n", "2", "--workers", "2", "--json", jsonPath)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"seasons: engine ", "league league.dev.yaml", "seed 2, 2 seasons, 6 teams, offseason on, workers 2",
		"\nSeasons\n", "\nOffense drift\n", "\nCrowns and the Hopper\n", "\nSpread\n", "\nFiring\n", "\nRaises\n", "as played, pitchers' pitching: season 1 ", "\nCaps\n", "\nGate: ",
		"ref ", "4.40-4.70", "season 2/2 done"} {
		if !strings.Contains(out+stderr, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Errorf("DATABASE_PATH was touched: %v", err)
	}
	b, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var r ms.Report
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if len(r.PerSeason) != 2 || r.Verdict == "" || len(r.References) != len(ms.OffenseMetrics) || strings.Contains(string(b), `"workers"`) {
		t.Errorf("JSON %+v", r)
	}

	md, stderr, code := simcli(t, "seasons", "--format", "markdown", "--from", jsonPath)
	if code != 0 || !strings.HasPrefix(md, "## Multi-season balance: ") || !strings.Contains(md, "| rule | subject | detail |") {
		t.Errorf("--from: exit %d %s\n%s", code, stderr, md)
	}
}

// --fail-on-gate exits 1 on a FAIL; without it the run exits 0. A gate
// that can't pass (bounds no season can meet) makes the failure.
func TestSeasonsFailOnGate(t *testing.T) {
	testEnv(t)
	t.Setenv("RATINGS_CONFIG_PATH", "../../config/ratings.yaml")
	b, err := os.ReadFile("../../config/multiseason.yaml")
	if err != nil {
		t.Fatal(err)
	}
	gate := filepath.Join(t.TempDir(), "gate.yaml")
	strict := strings.Replace(string(b), "{ min: 3.5, max: 6.5 }", "{ min: 0.1, max: 0.2 }", 1)
	if err := os.WriteFile(gate, []byte(strict), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append(seasonsArgs(t, "--n", "1"), "--gate", gate)
	out, _, code := simcli(t, append(args, "--fail-on-gate")...)
	if code != 1 || !strings.Contains(out, "Gate: FAIL") || !regexp.MustCompile(`FAIL\s+bounds runs_per_team_game`).MatchString(out) {
		t.Errorf("exit %d:\n%s", code, out)
	}
	if _, _, code := simcli(t, args...); code != 0 {
		t.Errorf("without --fail-on-gate: exit %d", code)
	}
}

// Usage errors exit 2 before anything runs.
func TestSeasonsUsage(t *testing.T) {
	testEnv(t)
	for _, args := range [][]string{
		{"seasons", "--offseason", "maybe"},
		{"seasons", "--n", "0"},
		{"seasons", "--format", "html"},
		{"seasons", "--from", "x.json"},
		{"seasons", "extra"},
	} {
		if _, stderr, code := simcli(t, args...); code != exitUsage {
			t.Errorf("%v: exit %d %s", args, code, stderr)
		}
	}
}
