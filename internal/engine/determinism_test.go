package engine_test

import (
	"encoding/json"
	"fmt"
	"runtime"
	"sync"
	"testing"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/bip"
	"baseball-sim/internal/engine/chaos"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/pitch"
)

// snapshot is the part of a Setup stored with a game (D10): enough to
// replay it exactly.
type snapshot struct {
	GameID     string
	Seed       uint64
	Away, Home engine.TeamSnapshot
	Rules      engine.RuleSet
	Constants  engine.Constants
}

// replaySetup rebuilds a setup from its stored JSON, as a replay or crash
// recovery would.
func replaySetup(t *testing.T, s engine.Setup) engine.Setup {
	t.Helper()
	blob, err := json.Marshal(snapshot{s.GameID, s.Seed, s.Away, s.Home, s.Rules, s.Constants})
	if err != nil {
		t.Fatal(err)
	}
	var back snapshot
	if err := json.Unmarshal(blob, &back); err != nil {
		t.Fatal(err)
	}
	return engine.Setup{
		GameID: back.GameID, Seed: back.Seed, Away: back.Away, Home: back.Home, Rules: back.Rules,
		Version: engine.Version(back.Constants), Constants: back.Constants,
		Pitch: pitch.NewResolver(back.Constants.Pitch).WithBunts(back.Constants.Chaos.Bunt),
		BIP:   bip.NewTableResolver(back.Constants.BIP).WithBunts(back.Constants.Chaos.Bunt), Chaos: chaos.NewResolver(back.Constants.Chaos),
	}
}

// Same seed and setup, byte-identical event stream: for 100 seeds, two
// fresh engines and a setup restored from JSON all produce the same hash.
func TestDeterminism(t *testing.T) {
	c := engine.TestConstants()
	for seed := uint64(1); seed <= 100; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			first := enginetest.Hash(enginetest.RunGame(t, enginetest.RandomSetup(seed, c)))
			second := enginetest.Hash(enginetest.RunGame(t, enginetest.RandomSetup(seed, c)))
			if first != second {
				t.Fatalf("seed %d: two runs differ", seed)
			}
			replayed := enginetest.Hash(enginetest.RunGame(t, replaySetup(t, enginetest.RandomSetup(seed, c))))
			if replayed != first {
				t.Fatalf("seed %d: the setup restored from JSON plays a different game", seed)
			}
		})
	}
}

// Games running in parallel goroutines don't affect each other: hashes
// with GOMAXPROCS=1, played one after another, match hashes played 8 at a
// time with the default.
func TestDeterminismIgnoresGOMAXPROCS(t *testing.T) {
	c := engine.TestConstants()
	const n = 24
	hashes := func(parallel int) [n][32]byte {
		var out [n][32]byte
		var wg sync.WaitGroup
		sem := make(chan struct{}, parallel)
		for i := range n {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				out[i] = enginetest.Hash(enginetest.RunGame(t, enginetest.RandomSetup(uint64(1000+i), c)))
			}()
		}
		wg.Wait()
		return out
	}
	parallel := hashes(8)
	prev := runtime.GOMAXPROCS(1)
	sequential := hashes(1)
	runtime.GOMAXPROCS(prev)
	if parallel != sequential {
		t.Fatal("results depend on scheduling")
	}
}
