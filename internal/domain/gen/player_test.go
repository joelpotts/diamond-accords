package gen

import (
	"bytes"
	"encoding/json"
	"flag"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"baseball-sim/internal/domain"
)

var update = flag.Bool("update", false, "rewrite golden files in testdata/")

// loadTestConfig reads the committed name lists once per test binary.
var loadTestConfig = sync.OnceValues(func() (Config, error) {
	names, err := LoadNames(filepath.Join("..", "..", "..", "content", "names"))
	if err != nil {
		return Config{}, err
	}
	return DefaultConfig(names), nil
})

func testConfig(t *testing.T) Config {
	t.Helper()
	cfg, err := loadTestConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func newGen(t *testing.T, seed uint64) *PlayerGenerator {
	t.Helper()
	g, err := NewPlayerGenerator(seed, testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func generate(t *testing.T, seed uint64, n int, opts Options) []domain.Player {
	t.Helper()
	g := newGen(t, seed)
	out := make([]domain.Player, n)
	for i := range out {
		out[i] = g.Player(opts)
	}
	return out
}

func meanAttr(ps []domain.Player, id domain.AttrID) float64 {
	var sum float64
	for _, p := range ps {
		sum += float64(p.Attrs.Get(id))
	}
	return sum / float64(len(ps))
}

func TestDeterministic(t *testing.T) {
	a, _ := json.Marshal(generate(t, 7, 1000, Options{}))
	b, _ := json.Marshal(generate(t, 7, 1000, Options{}))
	if !bytes.Equal(a, b) {
		t.Fatal("same seed produced different players")
	}
	c, _ := json.Marshal(generate(t, 8, 1000, Options{}))
	if bytes.Equal(a, c) {
		t.Fatal("different seeds produced identical players")
	}
}

func TestEveryPlayerValidates(t *testing.T) {
	for _, mode := range []Mode{ModeNormal, ModeAllAverage, ModeSpread} {
		for _, pos := range []domain.Position{domain.PosUnknown, domain.PosP} {
			for _, p := range generate(t, 11, 1000, Options{Mode: mode, Position: pos}) {
				if err := p.Validate(); err != nil {
					t.Fatalf("mode %d: %v", mode, err)
				}
			}
		}
	}
}

func TestDistributions(t *testing.T) {
	rep := Summarize(generate(t, 42, 2000, Options{}))
	t.Log("\n" + rep.String())
	for _, s := range rep.Attrs {
		d, _ := domain.AttrByKey(s.Key)
		if s.Min < d.Min || s.Max > d.Max {
			t.Errorf("%s: values %d..%d outside registry range %d..%d", s.Key, s.Min, s.Max, d.Min, d.Max)
		}
		if d.ID == domain.VsLHP || d.ID == domain.VsRHP {
			if math.Abs(s.Mean) > 1 {
				t.Errorf("%s: mean %.2f, want 0±1", s.Key, s.Mean)
			}
			continue
		}
		if math.Abs(s.Mean-50) > 2 || s.SD < 10 || s.SD > 14 {
			t.Errorf("%s: mean %.1f SD %.1f, want 50±2 and SD ≈ 12", s.Key, s.Mean, s.SD)
		}
	}
}

// TestNoRoleBasedStats guards the "fully random" rule: pitchers and position
// players draw from the same distribution, so no role is better at anything.
func TestNoRoleBasedStats(t *testing.T) {
	hitters := generate(t, 21, 2000, Options{})
	pitchers := generate(t, 22, 2000, Options{Position: domain.PosP})
	for _, d := range domain.AllAttrs() {
		if diff := meanAttr(pitchers, d.ID) - meanAttr(hitters, d.ID); math.Abs(diff) > 1.5 {
			t.Errorf("%s: pitchers and hitters differ by %.1f on average", d.Key, diff)
		}
	}
}

func TestHandedness(t *testing.T) {
	ps := generate(t, 5, 3000, Options{})
	cfg := testConfig(t)
	var bats [4]int
	throwsL := 0
	for _, p := range ps {
		bats[p.Bats]++
		if p.Throws == domain.HandL {
			throwsL++
		}
	}
	check := func(name string, got int, want float64) {
		if share := float64(got) / float64(len(ps)); math.Abs(share-want) > 0.03 {
			t.Errorf("%s: %.3f, want %.2f±0.03", name, share, want)
		}
	}
	check("bats R", bats[domain.HandR], cfg.Bats.R)
	check("bats L", bats[domain.HandL], cfg.Bats.L)
	check("bats S", bats[domain.HandS], cfg.Bats.S)
	check("throws L", throwsL, cfg.ThrowsL)
}

func TestRepertoire(t *testing.T) {
	sizes := map[int]int{}
	for _, p := range generate(t, 3, 2000, Options{Position: domain.PosP}) {
		fastballs := 0
		var usage float64
		for _, pt := range p.Pitches {
			if IsFastball(pt.Kind) {
				fastballs++
			}
			usage += pt.Usage
		}
		if fastballs != 1 || !IsFastball(p.Pitches[0].Kind) || p.Pitches[0].VeloOff != 0 {
			t.Fatalf("%s: want exactly one fastball, first, with VeloOff 0: %+v", p.ID, p.Pitches)
		}
		if math.Abs(usage-1) > 1e-9 {
			t.Fatalf("%s: usage sums to %v", p.ID, usage)
		}
		sizes[len(p.Pitches)]++
	}
	for n := 2; n <= 5; n++ {
		if sizes[n] == 0 {
			t.Errorf("no pitcher with %d pitches", n)
		}
	}
	if len(sizes) != 4 {
		t.Errorf("repertoire sizes %v, want only 2-5", sizes)
	}
	for _, p := range generate(t, 3, 100, Options{}) {
		if p.Pitches != nil {
			t.Fatalf("%s: position player has pitches", p.ID)
		}
	}
}

func TestAllAverageAndOverrides(t *testing.T) {
	opts := Options{Mode: ModeAllAverage, Position: domain.PosP, Overrides: map[string]int{"Contact": 90, "VsLHP": 99}}
	for _, p := range generate(t, 1, 500, opts) {
		for _, d := range domain.AllAttrs() {
			want := d.Default
			switch d.ID {
			case domain.Contact:
				want = 90
			case domain.VsLHP:
				want = 15 // override clamped to the registry range
			}
			if got := p.Attrs.Get(d.ID); got != want {
				t.Fatalf("%s %s = %d, want %d", p.ID, d.Key, got, want)
			}
		}
		for _, pt := range p.Pitches {
			if pt.Grade != 50 {
				t.Fatalf("%s: %s grade %d, want 50", p.ID, pt.Kind, pt.Grade)
			}
		}
	}
}

func TestPositions(t *testing.T) {
	for _, pos := range []domain.Position{domain.PosC, domain.PosSS, domain.PosRF} {
		for _, p := range generate(t, 2, 50, Options{Position: pos}) {
			if got := p.Positions[0].Position; got != pos {
				t.Fatalf("asked for %s, got primary %s", pos, got)
			}
		}
	}
	for _, p := range generate(t, 2, 50, Options{Position: domain.PosP}) {
		if len(p.Positions) != 1 || !p.CanPitch() {
			t.Fatalf("pitcher %s positions %v", p.ID, p.Positions)
		}
	}
	primaries := map[domain.Position]int{}
	for _, p := range generate(t, 2, 2000, Options{}) {
		primaries[p.Positions[0].Position]++
		if p.CanPitch() || len(p.Positions) != 1 {
			t.Fatalf("random position player %s has positions %v, want exactly one non-P", p.ID, p.Positions)
		}
	}
	if len(primaries) != len(fieldPositions) {
		t.Errorf("random positions %v, want all of %v", primaries, fieldPositions)
	}
}

func TestUnknownOverridePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("want panic")
		}
	}()
	newGen(t, 1).Player(Options{Overrides: map[string]int{"Charisma": 99}})
}

func TestNicknameRate(t *testing.T) {
	nicked := 0
	ps := generate(t, 4, 10_000, Options{})
	for _, p := range ps {
		if p.Nickname != "" {
			nicked++
		}
	}
	// E1.7: lore §8.2 says "often a nickname".
	if share := float64(nicked) / float64(len(ps)); share < 0.27 || share > 0.33 {
		t.Errorf("nickname share %.3f, want about 0.30", share)
	}
}

func TestConfigValidate(t *testing.T) {
	cfg := DefaultConfig(Names{First: []string{"A"}, Last: []string{"B"}, Nicknames: []string{"C"}})
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
	cfg.Bats.S = 0.5
	cfg.Names.First = nil
	if _, err := NewPlayerGenerator(1, cfg); err == nil {
		t.Fatal("want error for bad bats ratio and missing names")
	}
}

func TestGolden(t *testing.T) {
	got, err := json.MarshalIndent(generate(t, 42, 10, Options{}), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "players_seed42.golden.json", got)
}

func checkGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run `go test ./internal/domain/gen -update` to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s changed; if intended, rerun with -update and review the diff", name)
	}
}
