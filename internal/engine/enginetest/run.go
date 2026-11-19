package enginetest

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"testing"

	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/events"
)

// RunGame plays a game to the end and returns every event. It fails the
// test on any engine error or invariant violation (the Checker runs on
// every event).
func RunGame(t testing.TB, setup engine.Setup) []events.Event {
	t.Helper()
	evs, err := Play(setup)
	if err != nil {
		t.Fatalf("seed %d: %v", setup.Seed, err)
	}
	return evs
}

// Play is RunGame without a testing.TB: it returns the first engine error
// or invariant violation.
func Play(setup engine.Setup) ([]events.Event, error) {
	g, err := engine.New(setup)
	if err != nil {
		return nil, err
	}
	chk := NewChecker(setup)
	var all []events.Event
	for beats := 0; ; beats++ {
		evs, err := g.Next()
		if errors.Is(err, engine.ErrGameOver) {
			break
		}
		if err != nil {
			return all, err
		}
		for _, ev := range evs {
			if err := chk.Check(ev); err != nil {
				return all, err
			}
		}
		all = append(all, evs...)
		if beats > 200_000 {
			return all, errors.New("enginetest: game never ended")
		}
	}
	if !chk.Done() {
		return all, errors.New("enginetest: no game_end")
	}
	return all, nil
}

// Encode is the event stream as NDJSON, the E2.5 wire encoding.
func Encode(evs []events.Event) []byte {
	var b bytes.Buffer
	for _, ev := range evs {
		line, err := json.Marshal(ev)
		if err != nil {
			panic(err) // events always encode; a failure is a bug in events
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.Bytes()
}

// Hash is the SHA-256 of Encode: equal hashes mean byte-identical games.
func Hash(evs []events.Event) [32]byte { return sha256.Sum256(Encode(evs)) }
