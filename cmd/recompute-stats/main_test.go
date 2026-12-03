package main

import (
	"bytes"
	"context"
	"reflect"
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

// A database migrated from before E18.1: the Audit's counters are 0 and
// there are no team lines. One run fills them; a second changes nothing.
func TestRecomputeFillsAuditCounters(t *testing.T) {
	s := storetest.New(t)
	teams := storetest.League(t, s, 2)
	storetest.FinishedGame(t, s, "EX1", teams[0], teams[1], 5)
	storetest.FinishedGame(t, s, "EX2", teams[1], teams[0], 6)
	ctx := context.Background()
	type snap struct {
		b  []db.BattingLine
		p  []db.PitchingLine
		tl []db.TeamLine
	}
	take := func(id string) snap {
		b, p, _ := linesSnapshot(t, s, id)
		tl, err := s.R.ListTeamLines(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return snap{b, p, tl}
	}
	before := map[string]snap{"EX1": take("EX1"), "EX2": take("EX2")}
	var seen int64
	for _, l := range before["EX1"].b {
		seen += l.PitchesSeen
	}
	if seen == 0 || len(before["EX1"].tl) != 2 {
		t.Fatalf("EX1 has %d pitches seen, %d team lines", seen, len(before["EX1"].tl))
	}

	for _, q := range []string{
		`UPDATE batting_lines SET pitches_seen = 0, fouls = 0, bunts = 0, wt_flyouts = 0, hr_long_ft = 0, ability_triggers = 0`,
		`UPDATE pitching_lines SET wp = 0`,
		`DELETE FROM team_lines`,
	} {
		if _, err := s.WriteDB().ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	var out bytes.Buffer
	if err := recompute(ctx, s, flags{all: true, concurrency: 2}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "2 final games checked, 2 recomputed") {
		t.Fatalf("first run:\n%s", out.String())
	}
	for id, want := range before {
		if got := take(id); !reflect.DeepEqual(got, want) {
			t.Errorf("%s after recompute:\n%+v\nwant\n%+v", id, got, want)
		}
	}
	out.Reset()
	if err := recompute(ctx, s, flags{all: true, concurrency: 2}, &out); err != nil {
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
