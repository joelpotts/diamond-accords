package domain

import (
	"bytes"
	"encoding/json"
	"flag"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files in testdata/")

// roundTrip marshals v, checks the bytes are stable, and unmarshals into a new T.
func roundTrip[T any](t *testing.T, v T) T {
	t.Helper()
	b1, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	b2, _ := json.Marshal(v)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("marshal is not stable:\n%s\n%s", b1, b2)
	}
	var out T
	if err := json.Unmarshal(b1, &out); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, b1)
	}
	return out
}

func TestPlayerJSONRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) // seeded: failures are reproducible
	for i := range 1000 {
		p := randomPlayer(r)
		if got := roundTrip(t, p); !reflect.DeepEqual(got, p) {
			t.Fatalf("case %d: round trip changed player\n got: %+v\nwant: %+v", i, got, p)
		}
	}
}

func TestTeamJSONRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for i := range 1000 {
		tm := randomTeam(r)
		if got := roundTrip(t, tm); !reflect.DeepEqual(got, tm) {
			t.Fatalf("case %d: round trip changed team\n got: %+v\nwant: %+v", i, got, tm)
		}
	}
}

func TestPlayerGolden(t *testing.T) {
	got, err := json.MarshalIndent(samplePlayer(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "player.golden.json")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run `go test ./internal/domain -update` to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("player JSON changed; if intended, rerun with -update\n got: %s", got)
	}
}

// Parks stored before E10.1 have climate: {tempMinF, tempMaxF} and no
// wind. They still decode (the export reads old snapshots): no wind, the
// rest intact.
func TestOldParkJSONDecodes(t *testing.T) {
	var p Park
	old := `{"name":"Lima Park","dimensions":{"points":[]},"hrFactor":1.02,"hitFactor":0.98,"climate":{"tempMinF":55,"tempMaxF":88},"dome":false}`
	if err := json.Unmarshal([]byte(old), &p); err != nil {
		t.Fatal(err)
	}
	if p.Name != "Lima Park" || p.HRFactor != 1.02 || p.Wind != (WindExposure{}) {
		t.Errorf("decoded %+v", p)
	}
}
