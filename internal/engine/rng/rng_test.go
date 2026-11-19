package rng

import (
	"go/parser"
	"go/token"
	"hash/fnv"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var wellKnown = []string{Pitch, Swing, Contact, BattedBall, Fielding, Running, Chaos, Narration}

func draw(r *RNG, name string, n int) []uint64 {
	out := make([]uint64, n)
	s := r.Stream(name)
	for i := range out {
		out[i] = s.Uint64()
	}
	return out
}

func equal(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSameSeedSameSequences(t *testing.T) {
	for root := range uint64(100) {
		a, b := New(root), New(root)
		for _, name := range wellKnown {
			if !equal(draw(a, name, 1000), draw(b, name, 1000)) {
				t.Fatalf("root %d stream %s: two instances diverge", root, name)
			}
		}
	}
}

func TestStreamsAreIndependent(t *testing.T) {
	const root = 7
	want := draw(New(root), Swing, 100) // swing alone

	busy := New(root)
	draw(busy, Pitch, 10_000) // heavy use of another stream first
	if !equal(draw(busy, Swing, 100), want) {
		t.Error("drawing from pitch changed swing's values")
	}

	withHook := New(root)
	draw(withHook, HookStream("x"), 500) // a new hook appears
	if !equal(draw(withHook, Swing, 100), want) {
		t.Error("adding hook:x changed swing's values")
	}
}

func TestStreamIsMemoized(t *testing.T) {
	r := New(42)
	s1, s2 := r.Stream(Pitch), r.Stream(Pitch)
	if s1 != s2 {
		t.Fatal("Stream returned a different generator for the same name")
	}
	// Two draws through separate Stream calls continue one sequence.
	first := r.Stream(Pitch).Uint64()
	second := r.Stream(Pitch).Uint64()
	if want := draw(New(42), Pitch, 2); first != want[0] || second != want[1] {
		t.Errorf("got %#x %#x, want %#x %#x (sequence restarted?)", first, second, want[0], want[1])
	}
}

func TestDifferentNamesAndRootsDiffer(t *testing.T) {
	if New(1).Stream(Pitch).Uint64() == New(1).Stream(Swing).Uint64() {
		t.Error("pitch and swing start with the same value")
	}
	if New(1).Stream(Pitch).Uint64() == New(2).Stream(Pitch).Uint64() {
		t.Error("roots 1 and 2 start pitch with the same value")
	}

	// No two (root, name) pairs share a first value or a seed.
	seen := make(map[uint64]string, 10_000*len(wellKnown))
	for root := range uint64(10_000) {
		for _, name := range wellKnown {
			s1, _ := DeriveSeed(root, name)
			v := New(root).Stream(name).Uint64()
			key := name + "@" + strconv.FormatUint(root, 10)
			for _, x := range []uint64{s1, v} {
				if prev, dup := seen[x]; dup {
					t.Fatalf("collision: %s and %s", prev, key)
				}
				seen[x] = key
			}
		}
	}
}

// Golden values: if this test fails, the seed derivation or the PCG source
// changed, and with it every game ever simulated. Only update these on
// purpose, together with the engine version and golden games (E2.9).
func TestFrozenDerivation(t *testing.T) {
	s1, s2 := DeriveSeed(42, Pitch)
	if s1 != 0xc0f3249b91d1eaf4 || s2 != 0x0ae640d2098eaaf9 {
		t.Errorf("DeriveSeed(42, pitch) = %#x, %#x", s1, s2)
	}
	want := []uint64{
		0x6d9434bc5fd146ef, 0x62b1f480718fd410, 0x778c5906b01daf4d,
		0x880a19275854af91, 0x26df52828f218bfb,
	}
	if got := draw(New(42), Pitch, 5); !equal(got, want) {
		t.Errorf("New(42).Stream(pitch) first 5 = %#x\nwant %#x", got, want)
	}
	if got := Hash64(42, "g_1"); got != 0xf651d2f56bd797c2 {
		t.Errorf("Hash64(42, g_1) = %#x", got)
	}
}

func TestHash64(t *testing.T) {
	if Hash64(1, "ab") == Hash64(1, "a", "b") {
		t.Error(`("ab") and ("a", "b") must differ`)
	}
	if Hash64(1, "g_1") == Hash64(2, "g_1") || Hash64(1, "g_1") == Hash64(1, "g_2") {
		t.Error("different inputs gave the same seed")
	}
	if Hash64(1) == 1 {
		t.Error("Hash64 with no parts should still mix the root")
	}
}

func TestFNV1a64MatchesStdlib(t *testing.T) {
	for _, s := range []string{"", "pitch", "hook:clutch_gene", "team:identity", "ü"} {
		h := fnv.New64a()
		h.Write([]byte(s))
		if got, want := FNV1a64(s), h.Sum64(); got != want {
			t.Errorf("FNV1a64(%q) = %#x, want %#x", s, got, want)
		}
	}
}

func TestUniformitySanity(t *testing.T) {
	s := New(3).Stream(Contact)
	var sum float64
	const n = 100_000
	for range n {
		sum += s.Float64()
	}
	if mean := sum / n; math.Abs(mean-0.5) > 0.005 {
		t.Errorf("mean of %d Float64 draws = %.4f, want 0.5 ± 0.005", n, mean)
	}
}

func TestHookStreamName(t *testing.T) {
	if got := HookStream("clutch_gene"); got != "hook:clutch_gene" {
		t.Errorf("HookStream = %q", got)
	}
}

// The engine must stay pure: this package may only import math/rand/v2.
// (E0.3's lint will enforce the wider engine rules; this guards the root
// of determinism directly.)
func TestImportsAreRestricted(t *testing.T) {
	allowed := map[string]bool{"math/rand/v2": true}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range parsed.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if !allowed[path] {
				t.Errorf("%s imports %q; rng may only import math/rand/v2", f, path)
			}
		}
	}
}

func BenchmarkStreamLookup(b *testing.B) {
	r := New(1)
	r.Stream(Pitch)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = r.Stream(Pitch)
	}
}

func BenchmarkHookStreamLookup(b *testing.B) {
	r := New(1)
	name := HookStream("clutch_gene")
	r.Stream(name)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = r.Stream(name)
	}
}
