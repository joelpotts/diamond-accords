package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"baseball-sim/internal/store"
	"baseball-sim/internal/store/db"
	"baseball-sim/internal/store/storetest"
)

func linesSnapshot(t *testing.T, s *store.Store, id string) ([]db.BattingLine, []db.PitchingLine, []db.FieldingLine) {
	t.Helper()
	ctx := context.Background()
	b, err := s.R.ListBattingLines(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.R.ListPitchingLines(ctx, id)
	f, _ := s.R.ListFieldingLines(ctx, id)
	return b, p, f
}

func TestRecomputeRestoresCorruptedLines(t *testing.T) {
	s := storetest.New(t)
	teams := storetest.League(t, s, 2)
	storetest.FinishedGame(t, s, "EX1", teams[0], teams[1], 5)
	storetest.FinishedGame(t, s, "EX2", teams[1], teams[0], 6)
	ctx := context.Background()
	b0, p0, f0 := linesSnapshot(t, s, "EX1")

	// Corrupt EX1: lose its batting lines.
	if err := s.W.DeleteBattingLines(ctx, "EX1"); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := recompute(ctx, s, flags{all: true, dryRun: true, concurrency: 2}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "2 final games checked, 1 would change") || !strings.Contains(out.String(), "EX1") {
		t.Fatalf("dry run output:\n%s", out.String())
	}
	if b, _, _ := linesSnapshot(t, s, "EX1"); len(b) != 0 {
		t.Fatal("dry run wrote")
	}

	out.Reset()
	if err := recompute(ctx, s, flags{game: "EX1", concurrency: 1}, &out); err != nil {
		t.Fatal(err)
	}
	b1, p1, f1 := linesSnapshot(t, s, "EX1")
	if len(b1) != len(b0) || len(p1) != len(p0) || len(f1) != len(f0) {
		t.Fatalf("restored %d/%d/%d lines, had %d/%d/%d", len(b1), len(p1), len(f1), len(b0), len(p0), len(f0))
	}
	for i := range b0 {
		if b0[i] != b1[i] {
			t.Fatalf("batting line %d: %+v, was %+v", i, b1[i], b0[i])
		}
	}

	// Idempotent: nothing left to change.
	out.Reset()
	if err := recompute(ctx, s, flags{all: true, concurrency: 4}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "2 final games checked, 0 recomputed") {
		t.Fatalf("second run:\n%s", out.String())
	}
}

func TestFlags(t *testing.T) {
	for _, args := range [][]string{{}, {"--all", "--game", "x"}, {"--season", "s", "--concurrency", "0"}} {
		if _, err := parseFlags(args, &bytes.Buffer{}); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if f, err := parseFlags([]string{"--season", "2026", "--dry-run"}, &bytes.Buffer{}); err != nil || f.season != "2026" || !f.dryRun {
		t.Errorf("%+v %v", f, err)
	}
}
