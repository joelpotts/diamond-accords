package games_test

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/narration"
	"baseball-sim/internal/runner"
	"baseball-sim/internal/stats"
	"baseball-sim/internal/store/storetest"
)

var updateWeb = flag.Bool("update", false, "rewrite the web test fixtures (web/src/test/fixtures)")

// The web tests' recorded game: one full narrated game as the game stream
// sends it (NDJSON envelopes), and its box score as stats.FromEvents
// scores it. The frontend's tallies and line score are checked against it
// (E7.5, E7.6). Regenerate after engine or narration changes:
//
//	go test ./internal/games -run TestWebFixture -update
func TestWebFixture(t *testing.T) {
	root := storetest.Root(t)
	c, err := simcfg.Load(filepath.Join(root, "config", "sim.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	lib, _, err := narration.Load(os.DirFS(filepath.Join(root, "content", "narration")))
	if err != nil {
		t.Fatal(err)
	}
	setup := enginetest.RandomSetup(20261110, c)
	setup.GameID = "FIXTURE-1"
	_, evts, err := runner.RunHeadless(context.Background(), setup, lib, narration.Options{})
	if err != nil {
		t.Fatal(err)
	}
	box, err := stats.FromEvents(evts)
	if err != nil {
		t.Fatal(err)
	}
	var ndjson bytes.Buffer
	for _, ev := range evts {
		b, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		ndjson.Write(b)
		ndjson.WriteByte('\n')
	}
	boxJSON, err := json.MarshalIndent(box, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "web", "src", "test", "fixtures")
	files := map[string][]byte{"game.ndjson": ndjson.Bytes(), "game-boxscore.json": append(boxJSON, '\n')}
	for name, want := range files {
		path := filepath.Join(dir, name)
		if *updateWeb {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is stale (%v): run go test ./internal/games -run TestWebFixture -update", path, err)
		}
	}
}
