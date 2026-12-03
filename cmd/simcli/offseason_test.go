package main

import (
	"os"
	"strings"
	"testing"
)

// simcli offseason prints a full Audit and Reveal, the same every run,
// and never touches the database.
func TestOffseasonCommand(t *testing.T) {
	db := testEnv(t)
	out, errOut, code := simcli(t, "offseason", "--seed", "7")
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, want := range []string{"The Audit", "The Reveal (last place first)", "1. T06 (rank 6) drew slot", "6. T01 (rank 1) drew slot", "seq 1 "} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if again, _, _ := simcli(t, "offseason", "--seed", "7"); again != out {
		t.Error("two runs differ")
	}
	if _, err := os.Stat(db); err == nil {
		t.Error("simcli offseason created a database")
	}
	if _, _, code := simcli(t, "offseason", "--teams", "1"); code != exitUsage {
		t.Errorf("--teams 1: exit %d", code)
	}
}
