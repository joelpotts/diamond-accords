package games_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"baseball-sim/internal/abilities"
	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/flavor"
	"baseball-sim/internal/games"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/store"
	"baseball-sim/internal/store/storetest"
)

// gearlessGolden records a game built from stored teams nobody gave gear
// to: the hashes of its setup_snapshot, games.hooks and narrated event
// stream. It was written before gear existed (E20.1), so it proves gear
// changes nothing for a game without any. Regenerate only when the engine,
// the content or the snapshot format changes on purpose:
//
//	go test ./internal/games -run TestGearlessGamesUnchanged -update
const gearlessGolden = "testdata/gearless.golden"

// gearlessBuilder is a builder with the server's planners: flavor events
// and the rosters' abilities.
func gearlessBuilder(t *testing.T, st *store.Store) *games.Builder {
	t.Helper()
	root := storetest.Root(t)
	c, err := simcfg.Load(filepath.Join(root, "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	params := abilities.ParamKeys(c.Params)
	cat, err := abilities.LoadDir(filepath.Join(root, "content", "abilities"), abilities.Options{Params: params})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := abilities.NewRegistry(cat)
	if err != nil {
		t.Fatal(err)
	}
	fl, err := flavor.LoadDir(filepath.Join(root, "content", "flavor"), flavor.Options{Params: params})
	if err != nil {
		t.Fatal(err)
	}
	return &games.Builder{Store: st, Constants: c,
		Planner: games.Planners{games.GlobalEvents{Flavor: fl}, games.RosterAbilities{Registry: reg}}}
}

// gearlessRecord builds and plays one game and returns the golden's text.
func gearlessRecord(t *testing.T, b *games.Builder, away, home string) string {
	t.Helper()
	ctx := context.Background()
	prep, err := b.Build(ctx, "GEARLESS-1", away, home, 20261204, games.RosterSeason)
	if err != nil {
		t.Fatal(err)
	}
	snap, hooksJSON, err := prep.Rows()
	if err != nil {
		t.Fatal(err)
	}
	lib, _, err := narration.Load(os.DirFS(filepath.Join(storetest.Root(t), "content", "narration")))
	if err != nil {
		t.Fatal(err)
	}
	_, evts, err := runner.RunHeadless(ctx, prep.Setup, lib, narration.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var stream bytes.Buffer
	for _, ev := range evts {
		raw, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		stream.Write(raw)
		stream.WriteByte('\n')
	}
	sum := func(s []byte) string { h := sha256.Sum256(s); return hex.EncodeToString(h[:]) }
	return fmt.Sprintf("setup_snapshot %s\ngames.hooks %s\nevents %d %s\n",
		sum([]byte(snap)), sum([]byte(hooksJSON)), len(evts), sum(stream.Bytes()))
}

// TestGearlessGamesUnchanged: a game between teams without gear is the
// same bytes as before gear existed (E20.1).
func TestGearlessGamesUnchanged(t *testing.T) {
	st := storetest.New(t)
	teams := storetest.League(t, st, 2)
	got := gearlessRecord(t, gearlessBuilder(t, st), teams[0], teams[1])
	if *updateWeb {
		if err := os.MkdirAll(filepath.Dir(gearlessGolden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(gearlessGolden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(gearlessGolden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("a gear-less game changed:\n got %s\nwant %s", got, want)
	}
}
