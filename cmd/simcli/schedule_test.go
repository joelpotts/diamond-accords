package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScheduleCommand(t *testing.T) {
	testEnv(t)
	a, stderr, code := simcli(t, "schedule", "--seed", "7")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	b, _, _ := simcli(t, "schedule", "--seed", "7")
	if a != b {
		t.Fatal("same flags, different output")
	}
	for _, want := range []string{"20 teams, 114 games each, 1140 games over 114 game-days, seed 7", "schedule hash", "longest road trip", "T01  ", "T20  "} {
		if !strings.Contains(a, want) {
			t.Errorf("output lacks %q:\n%s", want, a)
		}
	}
	c, _, _ := simcli(t, "schedule", "--seed", "8")
	if a == c {
		t.Error("different seeds, same output")
	}
}

func TestScheduleCommandConfig(t *testing.T) {
	testEnv(t)
	out, stderr, code := simcli(t, "schedule", "--config", "../../config/season.dev.yaml", "--games")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(out, "6 teams, 20 games each, 60 games over 20 game-days") || strings.Count(out, " @ ") != 60 {
		t.Errorf("unexpected output:\n%s", out)
	}

	// a config that gives only what it changes
	path := filepath.Join(t.TempDir(), "small.yaml")
	if err := os.WriteFile(path, []byte("teams: 12\nleagues: 2\ndivisionsPerLeague: 2\ngamesPerTeam: 30\nseasonDuration: 48h\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, stderr, code = simcli(t, "schedule", "--config", path)
	if code != 0 || !strings.Contains(out, "12 teams, 30 games each, 180 games") {
		t.Fatalf("exit %d: %s\n%s", code, stderr, out)
	}

	// problems: an invalid config is a usage error, a missing file a failure
	bad := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(bad, []byte("teams: 31\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code = simcli(t, "schedule", "--config", bad); code != 2 || !strings.Contains(stderr, "teams (31)") {
		t.Errorf("invalid config: exit %d: %s", code, stderr)
	}
	if _, _, code = simcli(t, "schedule", "--config", filepath.Join(t.TempDir(), "missing.yaml")); code != 1 {
		t.Errorf("missing file: exit %d, want 1", code)
	}
}
