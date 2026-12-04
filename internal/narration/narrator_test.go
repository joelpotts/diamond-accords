package narration

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"text/template"

	"baseball-sim/internal/config/simcfg"
	"baseball-sim/internal/engine"
	"baseball-sim/internal/engine/enginetest"
	"baseball-sim/internal/engine/events"
	"baseball-sim/internal/engine/rng"
)

var update = flag.Bool("update", false, "rewrite testdata/narration_golden.txt")

func mustLoad(t testing.TB, files map[string]string) *Library {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	lib, diags, err := Load(fsys)
	if err != nil {
		t.Fatalf("%v\n%s", err, errorsText(diags))
	}
	return lib
}

// repoFiles reads content/narration, so tests can add files to it.
func repoFiles(t testing.TB) map[string]string {
	t.Helper()
	files := map[string]string{}
	paths, err := filepath.Glob("../../content/narration/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(p)] = string(b)
	}
	return files
}

func testNarrator(lib *Library, seed uint64, opts Options) *Narrator {
	return New(lib, rng.New(seed).Stream(rng.Narration), dir, opts)
}

func noRepeat(o Options) Options { o.RepeatWindow = 0; return o }

// A 1-1 ball in the top of the 1st, nobody on, nobody out.
var (
	ballPrev = st(1, events.Top, 0, 1, 1, empty, 0, 0)
	ballEvt  = pitchEv(events.ResultBall, events.Count{Balls: 1, Strikes: 1}, events.Count{Balls: 2, Strikes: 1},
		st(1, events.Top, 0, 2, 1, empty, 0, 0))
)

// pick narrates ballEvt n times and returns the texts.
func pick(n *Narrator, times int) []string {
	out := make([]string, times)
	for i := range out {
		out[i] = n.Narrate(ballEvt, ballPrev).Text
	}
	return out
}

func TestMostSpecificTierWins(t *testing.T) {
	lib := mustLoad(t, map[string]string{"t.yaml": `
- key: pitch.ball
  text: [generic]
- key: pitch.ball
  when: { count: ["1-1"] }
  text: [one]
- key: pitch.ball
  when: { count: ["1-1"], outs: ["0"] }
  text: [two-a, two-b]
- key: pitch.ball
  when: { count: ["1-1"], outs: ["0"], half: [bottom] }
  text: [three-unmatched]
`})
	seen := map[string]int{}
	for seed := range uint64(1000) {
		seen[pick(testNarrator(lib, seed, DefaultOptions()), 1)[0]]++
	}
	if len(seen) != 2 || seen["two-a"] == 0 || seen["two-b"] == 0 {
		t.Fatalf("chosen: %v; want only two-a and two-b", seen)
	}
}

func TestFallsThroughToLessSpecificKey(t *testing.T) {
	lib := mustLoad(t, map[string]string{"t.yaml": `
- key: pitch.ball
  when: { half: [bottom] }
  text: [unmatched]
- key: pitch
  text: [any pitch]
`})
	res := testNarrator(lib, 1, DefaultOptions()).Narrate(ballEvt, ballPrev)
	if res.Text != "any pitch" || res.Key != "pitch" || res.LineID != "pitch#1.0@t.yaml" {
		t.Fatalf("got %+v", res)
	}
}

func TestWeights(t *testing.T) {
	lib := mustLoad(t, map[string]string{"t.yaml": `
- key: pitch.ball
  weight: 3
  text: [heavy]
- key: pitch.ball
  text: [light]
`})
	const n = 10_000
	heavy := 0
	for _, s := range pick(testNarrator(lib, 7, noRepeat(DefaultOptions())), n) {
		if s == "heavy" {
			heavy++
		}
	}
	if share := float64(heavy) / n; math.Abs(share-0.75) > 0.02 {
		t.Fatalf("heavy share %.3f, want 0.75 ± 0.02", share)
	}
}

func linesYAML(key string, n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- key: %s\n  text:\n", key)
	for i := range n {
		fmt.Fprintf(&b, "    - \"line %d\"\n", i)
	}
	return b.String()
}

func TestNoRepeatsWithinWindow(t *testing.T) {
	t.Run("21 lines: 21 picks all different", func(t *testing.T) {
		lib := mustLoad(t, map[string]string{"t.yaml": linesYAML("pitch.ball", 21)})
		for seed := range uint64(50) {
			got := pick(testNarrator(lib, seed, DefaultOptions()), 100)
			for i := range got {
				for j := max(0, i-20); j < i; j++ {
					if got[i] == got[j] {
						t.Fatalf("seed %d: %q at %d and %d", seed, got[i], j, i)
					}
				}
			}
		}
	})
	t.Run("5 lines: least recently used cycle", func(t *testing.T) {
		lib := mustLoad(t, map[string]string{"t.yaml": linesYAML("pitch.ball", 5)})
		got := pick(testNarrator(lib, 3, DefaultOptions()), 30)
		for i := 5; i < len(got); i++ {
			if got[i] != got[i-5] {
				t.Fatalf("pick %d is %q, want %q (LRU): %v", i, got[i], got[i-5], got)
			}
		}
		seen := map[string]bool{}
		for _, s := range got[:5] {
			seen[s] = true
		}
		if len(seen) != 5 {
			t.Fatalf("first five not distinct: %v", got[:5])
		}
		// Result.Reused flags exactly the least-recently-used picks.
		n := testNarrator(lib, 3, DefaultOptions())
		for i := range 8 {
			if r := n.Narrate(ballEvt, ballPrev); r.Reused != (i >= 5) {
				t.Fatalf("pick %d: Reused = %v", i, r.Reused)
			}
		}
	})
	t.Run("penalty keeps recent lines possible", func(t *testing.T) {
		lib := mustLoad(t, map[string]string{"t.yaml": linesYAML("pitch.ball", 2)})
		opts := DefaultOptions()
		opts.RepeatPenalty = 0.5
		repeats := 0
		got := pick(testNarrator(lib, 3, opts), 1000)
		for i := 1; i < len(got); i++ {
			if got[i] == got[i-1] {
				repeats++
			}
		}
		// Both lines are always recent, so weights stay equal: about half.
		if repeats < 400 || repeats > 600 {
			t.Fatalf("%d immediate repeats in 1000", repeats)
		}
	})
}

// countingSource records draws, to check how many a selection makes.
type countingSource struct {
	inner interface{ Uint64() uint64 }
	n     int
}

func (c *countingSource) Uint64() uint64 { c.n++; return c.inner.Uint64() }

func newRand(src rand.Source) *rand.Rand { return rand.New(src) }

func template1(t *testing.T, text string) *template.Template {
	t.Helper()
	return template.Must(template.New("bad").Funcs(Helpers).Option("missingkey=error").Parse(text))
}

func TestDrawsOnlyWithAChoice(t *testing.T) {
	for _, tc := range []struct {
		lines, picks, want int
	}{
		{1, 10, 0},   // one line: never a draw
		{3, 3, 2},    // 3 then 2 lines left, then 1: two draws
		{3, 10, 2},   // after that LRU, no draws
		{21, 21, 20}, // the last pick has one line left
	} {
		lib := mustLoad(t, map[string]string{"t.yaml": linesYAML("pitch.ball", tc.lines)})
		src := &countingSource{inner: rng.New(1).Stream(rng.Narration)}
		n := New(lib, newRand(src), dir, DefaultOptions())
		pick(n, tc.picks)
		if src.n != tc.want {
			t.Errorf("%d lines, %d picks: %d draws, want %d", tc.lines, tc.picks, src.n, tc.want)
		}
	}
}

func TestFallbackAndLastResort(t *testing.T) {
	lib := mustLoad(t, map[string]string{"t.yaml": `
- key: fallback.pitch
  text: [A pitch.]
`})
	res := testNarrator(lib, 1, DefaultOptions()).Narrate(ballEvt, ballPrev)
	if res.Text != "A pitch." || res.Key != "fallback.pitch" {
		t.Fatalf("got %+v", res)
	}

	var logs bytes.Buffer
	opts := DefaultOptions()
	opts.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	empty := mustLoad(t, map[string]string{"t.yaml": linesYAML("hit", 1)})
	res = New(empty, rng.New(1).Stream(rng.Narration), dir, opts).Narrate(ballEvt, ballPrev)
	if res.Text != "pitch." || res.LineID != "" {
		t.Fatalf("got %+v", res)
	}
	if !strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "no template") {
		t.Fatalf("no error logged: %q", logs.String())
	}
}

func TestRenderErrorUsesFallback(t *testing.T) {
	lib := mustLoad(t, map[string]string{"t.yaml": `
- key: pitch.ball
  text: ["{{.Pitch.Kind}}"]
- key: fallback.pitch
  text: [A pitch.]
`})
	// Validation renders every line, so a runtime failure can't come from
	// a loaded file: break a line by hand (indexing a nil value).
	bad := lib.Entries("pitch.ball")[0]
	bad.Lines[0].tmpl = template1(t, `{{index .Payload "x" 3}}`)
	var logs bytes.Buffer
	opts := DefaultOptions()
	opts.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	res := New(lib, rng.New(1).Stream(rng.Narration), dir, opts).Narrate(ballEvt, ballPrev)
	if res.Text != "A pitch." || !strings.Contains(logs.String(), "pitch.ball#0.0@t.yaml") {
		t.Fatalf("got %+v, logs %q", res, logs.String())
	}
}

func TestColorLines(t *testing.T) {
	files := map[string]string{"t.yaml": `
- key: pitch.ball
  text: [Ball.]
- key: color
  text: [generic colour]
- key: color
  when: { situation: [bases_empty] }
  text: [specific colour]
- key: color
  when: { situation: [bases_loaded] }
  text: [unmatched colour]
`}
	lib := mustLoad(t, files)
	opts := DefaultOptions()
	opts.ColorChance = 1
	if res := testNarrator(lib, 1, opts).Narrate(ballEvt, ballPrev); res.Text != "Ball.\nspecific colour" || res.Color != "specific colour" {
		t.Fatalf("got %+v", res)
	}
	opts.ColorChance = 0
	for _, s := range pick(testNarrator(lib, 1, opts), 100) {
		if s != "Ball." {
			t.Fatalf("colour with chance 0: %q", s)
		}
	}
	// The default chance gives some colour, some not.
	withColor := 0
	for _, s := range pick(testNarrator(lib, 1, noRepeat(DefaultOptions())), 1000) {
		if strings.Contains(s, "\n") {
			withColor++
		}
	}
	if withColor < 250 || withColor > 350 {
		t.Errorf("%d of 1000 with colour at 0.3", withColor)
	}
	// Generic colour alone never applies.
	generic := mustLoad(t, map[string]string{"t.yaml": "- key: pitch.ball\n  text: [Ball.]\n- key: color\n  text: [generic colour]\n"})
	opts.ColorChance = 1
	if res := testNarrator(generic, 1, opts).Narrate(ballEvt, ballPrev); res.Color != "" {
		t.Fatalf("generic colour used: %+v", res)
	}
}

func TestResultTags(t *testing.T) {
	lib := mustLoad(t, map[string]string{"t.yaml": linesYAML("pitch.ball", 1)})
	e := ballEvt
	e.Tags = []string{"ability:clutch_gene"}
	res := testNarrator(lib, 1, DefaultOptions()).Narrate(e, ballPrev)
	if want := []string{"ability:clutch_gene", "bases_empty"}; !reflect.DeepEqual(res.Tags, want) {
		t.Fatalf("tags %v, want %v", res.Tags, want)
	}
	if len(e.Tags) != 1 {
		t.Fatalf("Narrate changed the event's tags: %v", e.Tags)
	}
}

// ---------------------------------------------------------------- full games

func simulatedGame(t testing.TB, seed uint64) (engine.Setup, []events.Event) {
	t.Helper()
	c, err := simcfg.Load("../../config/sim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	setup := enginetest.RandomSetup(seed, c)
	return setup, enginetest.RunGame(t, setup)
}

func TestDeterministicOverAGame(t *testing.T) {
	lib := mustLoad(t, repoFiles(t))
	setup, evs := simulatedGame(t, 11)
	d := NewDirectory(setup.Away, setup.Home)
	first := NarrateAll(lib, setup.Seed, d, DefaultOptions(), evs)
	if !reflect.DeepEqual(first, NarrateAll(lib, setup.Seed, d, DefaultOptions(), evs)) {
		t.Fatal("two narrations of the same game differ")
	}
	for i, r := range first {
		if r.LineID == "" {
			t.Fatalf("seq %d %s: last-resort text", evs[i].Seq, evs[i].Type)
		}
	}
}

func TestStreamIsolation(t *testing.T) {
	lib := mustLoad(t, repoFiles(t))
	setup, evs := simulatedGame(t, 12)
	d := NewDirectory(setup.Away, setup.Home)
	opts := DefaultOptions()

	// Engine draws don't move the narration stream.
	busy := rng.New(setup.Seed)
	for _, s := range []string{rng.Pitch, rng.Swing, rng.Contact, rng.BattedBall, rng.Fielding} {
		for range 1000 {
			busy.Stream(s).Uint64()
		}
	}
	n := New(lib, busy.Stream(rng.Narration), d, opts)
	var prev events.StateSnapshot
	want := NarrateAll(lib, setup.Seed, d, opts, evs)
	for i, ev := range evs {
		if got := n.Narrate(ev, prev); !reflect.DeepEqual(got, want[i]) {
			t.Fatalf("seq %d: %+v, want %+v", ev.Seq, got, want[i])
		}
		prev = ev.State
	}

	// Narrating while the game plays doesn't change the game.
	g, err := engine.New(setup)
	if err != nil {
		t.Fatal(err)
	}
	n = New(lib, rng.New(setup.Seed).Stream(rng.Narration), d, opts)
	prev = events.StateSnapshot{}
	var played []events.Event
	for {
		batch, err := g.Next()
		if errors.Is(err, engine.ErrGameOver) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range batch {
			n.Narrate(ev, prev)
			prev = ev.State
		}
		played = append(played, batch...)
	}
	if !bytes.Equal(enginetest.Encode(played), enginetest.Encode(evs)) {
		t.Fatal("narrating changed the game")
	}
}

// Plan §17: no line repeats within 20 events for a key with 20+ lines.
// 25 extra variants of the commonest line are added and checked here;
// TestPitchNarrationVariety checks the repo's own pitch lines (E4b.1)
// over 100 games. The repo's filtered ball lines now take part of the
// balls, so fewer of the extra lines are chosen per game.
func TestNoRepeatInASimulatedGame(t *testing.T) {
	files := repoFiles(t)
	files["zz_variety.yaml"] = linesYAML("pitch.ball", 25)
	lib := mustLoad(t, files)
	total := 0
	for seed := range uint64(20) {
		setup, evs := simulatedGame(t, seed)
		res := NarrateAll(lib, setup.Seed, NewDirectory(setup.Away, setup.Home), DefaultOptions(), evs)
		lastSeen := map[string]int{}
		checked := 0
		for i, r := range res {
			if !strings.HasSuffix(r.LineID, "@zz_variety.yaml") {
				continue
			}
			checked++
			if j, ok := lastSeen[r.LineID]; ok && i-j <= 20 {
				t.Fatalf("seed %d: %s at events %d and %d", seed, r.LineID, j, i)
			}
			lastSeen[r.LineID] = i
		}
		// Not vacuous: every game uses some, and the 20 games plenty (a
		// short game with few balls may use only a handful; seed 13 used 9
		// after E24.3).
		if checked == 0 {
			t.Fatalf("seed %d: no variety lines chosen", seed)
		}
		total += checked
	}
	if total < 400 {
		t.Fatalf("only %d variety lines chosen over 20 games", total)
	}
}

func TestNarrationGolden(t *testing.T) {
	lib := mustLoad(t, repoFiles(t))
	setup, evs := simulatedGame(t, 42)
	var b strings.Builder
	for i, r := range NarrateAll(lib, setup.Seed, NewDirectory(setup.Away, setup.Home), DefaultOptions(), evs) {
		fmt.Fprintf(&b, "%d %s [%s] %s\n", evs[i].Seq, evs[i].Type, r.LineID, strings.ReplaceAll(r.Text, "\n", " / "))
	}
	const path = "testdata/narration_golden.txt"
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if b.String() != string(want) {
		t.Fatalf("narration differs from %s. If templates, selection or the engine changed on purpose, run:\n"+
			"  go test ./internal/narration -run Golden -update", path)
	}
}

func BenchmarkNarrate(b *testing.B) {
	lib := mustLoad(b, repoFiles(b))
	setup, evs := simulatedGame(b, 42)
	d := NewDirectory(setup.Away, setup.Home)
	b.ReportAllocs()
	b.ResetTimer()
	var n *Narrator
	var prev events.StateSnapshot
	for i := range b.N {
		k := i % len(evs)
		if k == 0 {
			n, prev = New(lib, rng.New(setup.Seed).Stream(rng.Narration), d, DefaultOptions()), events.StateSnapshot{}
		}
		n.Narrate(evs[k], prev)
		prev = evs[k].State
	}
}

// Custom events (E8.3): the hook's key first, then custom.<subtype>, then
// custom; reserved subtypes are tagged; templates see the payload fields.
func TestCustomEventNarration(t *testing.T) {
	ev := func(c events.Custom) events.Envelope {
		return events.Envelope{Type: events.TypeCustom, Seq: 5, Payload: c, State: ballPrev}
	}
	keys := CandidateKeys(ev(events.Custom{Subtype: "flavor_event", NarrationKey: "flavor.brownout"}))
	if !reflect.DeepEqual(keys, []string{"flavor.brownout", "custom.flavor_event", "custom"}) {
		t.Errorf("keys %v", keys)
	}
	lib := mustLoad(t, map[string]string{"t.yaml": `
- key: custom.delay
  text: ["Delay: {{.Payload.reason}}."]
- key: custom
  text: ["Something happened."]
- key: custom
  when: { subtype: [flavor_event] }
  text: ["A flavor event."]
- key: fallback.custom
  text: ["Fallback."]
`})
	n := testNarrator(lib, 1, DefaultOptions())
	say := func(c events.Custom) string { return n.Narrate(ev(c), ballPrev).Text }
	if got := say(events.Custom{Subtype: "delay", DelayMs: 5000, Fields: map[string]any{"reason": "lights"}}); got != "Delay: lights." {
		t.Errorf("custom.delay: %q", got)
	}
	// The subtype tag works in filters (reserved subtypes only).
	if got := say(events.Custom{Subtype: "flavor_event"}); got != "A flavor event." {
		t.Errorf("subtype filter: %q", got)
	}
	if got := say(events.Custom{Subtype: "made_up"}); got != "Something happened." {
		t.Errorf("unreserved subtype: %q", got)
	}
}

// ability_triggered names the ability, its owner and what it did.
func TestAbilityTriggeredNarration(t *testing.T) {
	lib := mustLoad(t, map[string]string{"t.yaml": `
- key: ability.clutch_gene.trigger
  text: ["{{.Player.Last}}: {{.Ability.Name}}, {{.Ability.Effect}}."]
`})
	at := events.AbilityTriggered{AbilityID: "clutch_gene", AbilityName: "Clutch Gene", PlayerID: "rhb",
		Effects: []events.AbilityEffect{{Attr: "Contact", Op: "add", Amount: 12}, {Attr: "Power", Op: "multiply", Amount: 1.5}}}
	ev := events.Envelope{Type: events.TypeCustom, Seq: 4, State: ballPrev, Payload: events.Custom{
		Subtype: "ability_triggered", NarrationKey: "ability.clutch_gene.trigger", Fields: at.Fields()}}
	got := testNarrator(lib, 1, DefaultOptions()).Narrate(ev, ballPrev).Text
	if got != "rhb: Clutch Gene, +12 Contact, ×1.5 Power." {
		t.Errorf("%q", got)
	}
	if s := EffectText([]events.AbilityEffect{{Attr: "Contact", Op: "add", Amount: -15}, {Attr: "Control", Op: "set", Amount: 30}}); s != "-15 Contact, Control set to 30" {
		t.Errorf("EffectText = %q", s)
	}
}
