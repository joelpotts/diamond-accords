package narration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"baseball-sim/internal/engine/events"
)

func load(t *testing.T, files map[string]string) (*Library, []Diagnostic, error) {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return Load(fsys)
}

// errorsText joins the error diagnostics.
func errorsText(diags []Diagnostic) string {
	var b strings.Builder
	for _, d := range diags {
		if d.Severity == SevError {
			b.WriteString(d.String() + "\n")
		}
	}
	return b.String()
}

// The plan's §9.3 example file.
const planExample = `
- key: hit.double
  when: { quality: [solid, barrel], zone: [left_center_gap, right_center_gap] }
  weight: 3
  text:
    - "{{.Batter}} drives one into the {{.ZoneText}}! It rolls to the wall — {{.Batter.Last}} cruises into second."
    - "Smoked! {{.Batter.Last}} splits the outfielders and that's a stand-up double."
- key: out.flyout
  when: { quality: [weak, under], zone: [center] }
  text:
    - "{{.Batter.Last}} gets under it — a lazy fly to center. {{.Fielder.Last}} camps under it. One away."
- key: pitch.called_strike
  when: { count_after: ["0-2", "1-2", "2-2", "3-2"] }
  text:
    - "{{.Pitch.Kind}} on the black, {{.Batter.Last}} freezes — {{.Count}}."
`

func TestPlanExampleLoads(t *testing.T) {
	lib, diags, err := load(t, map[string]string{"hits.yaml": planExample})
	if err != nil {
		t.Fatalf("%v\n%s", err, errorsText(diags))
	}
	want := map[string]int{"hit.double": 2, "out.flyout": 1, "pitch.called_strike": 1}
	if len(lib.Keys()) != 3 {
		t.Fatalf("keys %v", lib.Keys())
	}
	for key, n := range want {
		e := lib.Entries(key)
		if len(e) != 1 || len(e[0].Lines) != n {
			t.Errorf("%s: %d entries", key, len(e))
		}
	}
	if e := lib.Entries("hit.double")[0]; e.Weight != 3 || e.Lines[1].ID != "hit.double#0.1@hits.yaml" {
		t.Errorf("weight %v id %q", e.Weight, e.Lines[1].ID)
	}
}

func TestValidationErrors(t *testing.T) {
	tests := []struct {
		name, yaml string
		want       []string // all must appear in the errors
	}{
		{"unknown field on a person", `
- key: hit.single
  text: ["{{.Batter.Middle}} singles."]`, []string{"bad.yaml:3 hit.single[0]", "Middle"}},
		{"person not in the event", `
- key: pitch.ball
  text: ["{{.Fielder.Last}} watches."]`, []string{"pitch.ball[0]", "nil pointer", "Last"}},
		{"unknown filter value", `
- key: hit.double
  when: { zone: [left_centre_gap] }
  text: ["x"]`, []string{"unknown value \"left_centre_gap\"", "left_center_gap", "right_center_gap"}},
		{"unknown filter tag", `
- key: hit.double
  when: { leverage: high }
  text: ["x"]`, []string{"unknown tag \"leverage\""}},
		{"misspelled entry field", `
- key: hit.single
  wieght: 3
  text: ["x"]`, []string{"bad.yaml:3", "unknown field \"wieght\""}},
		{"unparsable template", `
- key: hit.single
  text: ["{{.Batter"]`, []string{"bad.yaml:3 hit.single[0]", "parse"}},
		{"unknown key", `
- key: hits.single
  text: ["x"]`, []string{"unknown key \"hits.single\""}},
		{"unknown sub-key", `
- key: hit.quadruple
  text: ["x"]`, []string{"unknown key \"hit.quadruple\""}},
		{"bad ability key", `
- key: ability.moonshot
  text: ["x"]`, []string{"unknown key \"ability.moonshot\""}},
		{"team ability key without .active", `
- key: team_ability.grudge
  text: ["x"]`, []string{"unknown key \"team_ability.grudge\""}},
		{"team ability key with another suffix", `
- key: team_ability.grudge.trigger
  text: ["x"]`, []string{"unknown key \"team_ability.grudge.trigger\""}},
		{"fallback with a filter", `
- key: fallback.hit
  when: { quality: solid }
  text: ["x"]`, []string{"fallbacks can't have a when filter"}},
		{"bad weight", `
- key: hit.single
  weight: 0
  text: ["x"]`, []string{"weight"}},
		{"no text", `
- key: hit.single
  text: []`, []string{"no text lines"}},
		{"missing payload key", `
- key: custom.crowd_roar
  text: ["{{.Payload.animal}} on the field"]`, []string{"animal"}},
		{"empty value rendered", `
- key: hit.single
  text: ["{{.Runner}} scores"]`, []string{"renders an empty value"}},
		{"not a list", `key: hit.single`, []string{"want a list"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lib, diags, err := load(t, map[string]string{"bad.yaml": tt.yaml})
			if !errors.Is(err, ErrInvalid) || lib != nil {
				t.Fatalf("err = %v, lib = %v", err, lib)
			}
			got := errorsText(diags)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("errors don't mention %q:\n%s", w, got)
				}
			}
		})
	}
}

func TestAllErrorsAcrossFilesAreReported(t *testing.T) {
	_, diags, err := load(t, map[string]string{
		"a.yaml": "- key: hit.single\n  text: [\"{{.Batter\"]\n- key: nope\n  text: [x]\n",
		"b.yaml": "- key: hit.double\n  wieght: 1\n  text: [x]\n",
	})
	if err == nil || !strings.Contains(err.Error(), "3 errors") {
		t.Fatalf("err = %v\n%s", err, errorsText(diags))
	}
	got := errorsText(diags)
	for _, w := range []string{"a.yaml:2", "a.yaml:3", "b.yaml:2"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %s in:\n%s", w, got)
		}
	}
}

func TestCustomKeysWarnButLoad(t *testing.T) {
	lib, diags, err := load(t, map[string]string{"c.yaml": "- key: custom.goat_on_field\n  text: [\"A goat!\"]\n"})
	if err != nil || lib == nil {
		t.Fatalf("err = %v", err)
	}
	if len(diags) != 1 || diags[0].Severity != SevWarning {
		t.Errorf("diags = %v", diags)
	}
}

func TestVersion(t *testing.T) {
	a, _, _ := load(t, map[string]string{"x.yaml": "- key: hit.single\n  text: [\"Single.\"]\n"})
	b, _, _ := load(t, map[string]string{"x.yaml": "- key: hit.single\n  text: [\"Single.\"]\n"})
	c, _, _ := load(t, map[string]string{"x.yaml": "- key: hit.single\n  text: [\"Base hit.\"]\n"})
	if a.Version() != b.Version() || a.Version() == c.Version() || a.Version() == "" {
		t.Errorf("versions %s %s %s", a.Version(), b.Version(), c.Version())
	}
}

func TestHelpers(t *testing.T) {
	ord := map[int]string{1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th",
		21: "21st", 22: "22nd", 23: "23rd", 101: "101st", 111: "111th"}
	for n, want := range ord {
		if got := Ordinal(n); got != want {
			t.Errorf("Ordinal(%d) = %s", n, got)
		}
	}
	for in, want := range map[string]string{"Rivera": "Rivera's", "Jones": "Jones'", "Ross": "Ross'"} {
		if got := Possessive(in); got != want {
			t.Errorf("Possessive(%s) = %s", in, got)
		}
	}
	for in, want := range map[float64]string{97.4: "97 mph", 97.5: "98 mph", 100: "100 mph"} {
		if got := Mph(in); got != want {
			t.Errorf("Mph(%v) = %s", in, got)
		}
	}
	checks := map[string]string{
		PitchName("FourSeam"):       "four-seamer",
		PitchName("four_seam"):      "four-seamer",
		PitchName("Curve"):          "curveball",
		InningText("top", 6):        "top of the 6th",
		OutsText(1):                 "one away",
		PosName("SS"):               "shortstop",
		ZoneText("left_center_gap"): "the left-center gap", Words("ground_ball"): "ground ball", QualityText("barrel"): "crushed",
		ZoneText("some_new_zone"): "some new zone",
		Plural(1, "run", "runs"):  "1 run",
		Plural(3, "run", "runs"):  "3 runs",
	}
	for got, want := range checks {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// Every zone and pitch kind the engine can produce has readable text.
func TestEveryZoneHasText(t *testing.T) {
	for _, z := range TagSchema()["zone"] {
		if _, ok := zoneTexts[z]; !ok {
			t.Errorf("zone %s has no text", z)
		}
	}
}

func TestHotReload(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("- key: hit.single\n  text: [\"Old line.\"]\n")
	lib, _, err := Load(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	r := NewReloader(dir, lib)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	var reports []error
	go r.Run(ctx, 20*time.Millisecond, func(_ []Diagnostic, err error) {
		mu.Lock()
		reports = append(reports, err)
		mu.Unlock()
	})
	text := func() string { return r.Library().Entries("hit.single")[0].Lines[0].Text }
	waitFor := func(cond func() bool) bool {
		for range 150 { // up to 3 s
			if cond() {
				return true
			}
			time.Sleep(20 * time.Millisecond)
		}
		return false
	}

	time.Sleep(30 * time.Millisecond) // mtime granularity
	write("- key: hit.single\n  text: [\"New line.\"]\n")
	if !waitFor(func() bool { return text() == "New line." }) {
		t.Fatalf("valid edit not picked up: %q", text())
	}

	write("- key: hit.single\n  text: [\"{{.Batter\"]\n")
	if !waitFor(func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(reports) >= 2 && reports[len(reports)-1] != nil
	}) {
		t.Fatal("invalid edit not reported")
	}
	if text() != "New line." {
		t.Errorf("invalid edit replaced the library: %q", text())
	}
}

// The repo's real content loads with no errors (run by go test ./..., so CI).
func TestRepoContent(t *testing.T) {
	lib, diags, err := Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatalf("%v\n%s", err, errorsText(diags))
	}
	if len(lib.Keys()) == 0 {
		t.Fatal("no templates")
	}
}

// E4.4: every catalog type has a fallback with no filter that renders
// cleanly against its fixture, and every M1 sub-variant key has a line.
func TestFallbackCoverage(t *testing.T) {
	lib, _, err := Load(os.DirFS("../../content/narration"))
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range events.Catalog {
		key := FallbackKey(info.Type)
		entries := lib.Entries(key)
		if len(entries) == 0 {
			t.Errorf("no %s", key)
			continue
		}
		data, _ := Fixture(info.Type)
		for _, e := range entries {
			if len(e.When) > 0 {
				t.Errorf("%s has a filter", key)
			}
			for _, line := range e.Lines {
				out, err := lib.Render(line, data)
				if err != nil || out == "" || len(out) > 200 || strings.Contains(out, "{{") || strings.Contains(out, "<no value>") {
					t.Errorf("%s renders %q (%v)", line.ID, out, err)
				}
			}
		}
	}
	for typ, subs := range subKeys {
		for sub := range subs {
			key := string(typ) + "." + sub
			if len(lib.Entries(key)) == 0 {
				t.Errorf("no baseline line for %s", key)
			}
		}
	}
}

// team_ability.<id>.active keys load (E21.3), and their lines may name
// .Team and .Opponent.
func TestTeamAbilityKey(t *testing.T) {
	lib, _, err := Load(fstest.MapFS{"t.yaml": {Data: []byte(`
- key: team_ability.grudge.active
  text: ["The {{.Team.Name}} haven't forgotten the {{.Opponent.Name}}."]
`)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Entries("team_ability.grudge.active")) != 1 {
		t.Error("the key didn't load")
	}
}
