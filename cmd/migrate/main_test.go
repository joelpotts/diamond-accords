package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpStatusDown(t *testing.T) {
	ctx := context.Background()
	t.Setenv("APP_ENV", "test")
	t.Setenv("DATABASE_PATH", filepath.Join(t.TempDir(), "m.db"))

	cmd := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := run(ctx, args, &out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out.String()
	}
	expect := func(out, want string) {
		t.Helper()
		if !strings.Contains(out, want) {
			t.Fatalf("output %q does not contain %q", out, want)
		}
	}

	expect(cmd("status"), "00001_init.sql                 pending")
	expect(cmd("up"), "applied  00001_init.sql")
	expect(cmd("up"), "no pending migrations")
	status := cmd("status")
	expect(status, "00001_init.sql                 applied ")
	if strings.Contains(status, "pending") {
		t.Fatalf("pending migrations after up:\n%s", status)
	}

	// Down one step at a time, newest first, until nothing is left.
	for i := 0; ; i++ {
		out := cmd("down")
		if strings.Contains(out, "nothing to revert") {
			break
		}
		expect(out, "reverted ")
		if i > 100 {
			t.Fatal("down never finished")
		}
	}
	if status := cmd("status"); strings.Contains(status, "applied") {
		t.Fatalf("still applied after reverting everything:\n%s", status)
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"sideways"}, {"create"}} {
		if err := run(context.Background(), args, &bytes.Buffer{}); err == nil {
			t.Errorf("%v: want usage error", args)
		}
	}
}

func TestProdRequiresDatabasePath(t *testing.T) {
	t.Setenv("APP_ENV", "prod")
	t.Setenv("DATABASE_PATH", "")
	os.Unsetenv("DATABASE_PATH")
	err := run(context.Background(), []string{"up"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "DATABASE_PATH") {
		t.Fatalf("err = %v", err)
	}
}
