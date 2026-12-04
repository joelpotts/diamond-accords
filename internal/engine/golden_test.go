package engine_test

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"baseball-sim/internal/domain/gen"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
)

var update = flag.Bool("update", false, "rewrite the golden event streams in testdata/golden")

// Golden games. Changing the engine or sim.yaml changes these streams;
// review the diff, bump engine.CodeVersion if the code changed behavior,
// and regenerate with:
//
//	go test ./internal/engine -run Golden -update
var goldenGames = []struct {
	seed   uint64
	opts   []enginetest.SetupOpt
	extras bool // must go to extra innings (pick another seed if not)
}{
	{seed: 1},
	{seed: 2},
	{seed: 3},
	{seed: 4, opts: []enginetest.SetupOpt{enginetest.WithMode(gen.ModeAllAverage)}},
	{seed: 12, extras: true}, // E24.3: 34 stopped going to extras
}

func TestGolden(t *testing.T) {
	c := engine.TestConstants()
	for _, g := range goldenGames {
		name := fmt.Sprintf("seed_%d", g.seed)
		t.Run(name, func(t *testing.T) {
			evs := enginetest.RunGame(t, enginetest.RandomSetup(g.seed, c, g.opts...))
			if end := evs[len(evs)-1].Payload.(events.GameEnd); g.extras && end.Innings <= 9 {
				t.Fatalf("seed %d no longer goes to extra innings (%d innings): choose another extras seed", g.seed, end.Innings)
			}
			got := enginetest.Encode(evs)
			path := filepath.Join("testdata", "golden", name+".ndjson")
			if *update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("%s differs from its golden file:\n%s\nIf the change is intended, bump engine.CodeVersion if needed and run: go test ./internal/engine -run Golden -update",
					name, firstDiff(want, got))
			}
		})
	}
}

// firstDiff describes the first differing line of two NDJSON streams.
func firstDiff(want, got []byte) string {
	wl, gl := bytes.Split(want, []byte("\n")), bytes.Split(got, []byte("\n"))
	for i := 0; i < max(len(wl), len(gl)); i++ {
		var w, g []byte
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if !bytes.Equal(w, g) {
			return fmt.Sprintf("first difference at seq %d:\n  golden: %s\n  now:    %s", i+1, w, g)
		}
	}
	return "no difference"
}
