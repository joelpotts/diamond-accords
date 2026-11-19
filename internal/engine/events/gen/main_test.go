package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"baseball-sim/internal/engine/events"
)

const root = "../../../.."

// The committed files must match what the generator produces now; if this
// fails, run `go generate ./internal/engine/events` and commit the result.
func TestGeneratedFilesAreFresh(t *testing.T) {
	for _, o := range outputs {
		want, err := o.render()
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(root, o.path))
		if err != nil {
			t.Fatalf("%v (run go generate ./internal/engine/events)", err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale: run go generate ./internal/engine/events", o.path)
		}
	}
}

// The NDJSON fixture has every MVP type, contiguous seq, and decodes.
func TestSampleDecodes(t *testing.T) {
	f, err := os.Open(filepath.Join(root, "docs/examples/events-sample.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	seen := map[events.Type]bool{}
	sc := bufio.NewScanner(f)
	for n := int64(1); sc.Scan(); n++ {
		ev, err := events.Decode(sc.Bytes())
		if err != nil {
			t.Fatalf("line %d: %v", n, err)
		}
		if ev.Seq != n {
			t.Errorf("line %d has seq %d", n, ev.Seq)
		}
		seen[ev.Type] = true
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	for _, info := range events.MVP() {
		if !seen[info.Type] {
			t.Errorf("sample has no %s event", info.Type)
		}
	}
}
