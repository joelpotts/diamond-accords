package ratings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"baseball-sim/internal/domain"
)

// configPath is the committed config, relative to this package's directory
// (go test runs each package with its own directory as the working dir).
var configPath = filepath.Join("..", "..", "..", "config", "ratings.yaml")

// loadConfig loads the committed ratings.yaml, failing the test on error.
func loadConfig(t *testing.T) Weights {
	t.Helper()
	w, err := LoadWeights(configPath)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestCommittedConfigIsValid(t *testing.T) {
	w := loadConfig(t)
	if len(w.Overall) != 9 {
		t.Errorf("overall covers %d positions, want 9", len(w.Overall))
	}
}

// Derive's float sums are only bit-identical across runs if every formula
// adds its terms in the same order, so the parser must sort them.
func TestFormulasAreSorted(t *testing.T) {
	w := loadConfig(t)
	all := []Formula{w.FieldingDefault}
	for _, f := range w.Ratings {
		all = append(all, f)
	}
	for _, f := range w.FieldingByPos {
		all = append(all, f)
	}
	for _, f := range w.Overall {
		all = append(all, f)
	}
	for _, f := range all {
		if !slices.IsSortedFunc(f, func(a, b Term) int { return strings.Compare(a.Key, b.Key) }) {
			t.Fatalf("formula terms not sorted by key: %v", f)
		}
	}
}

func TestValidateRejects(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(w *Weights)
		wantErr string
	}{
		{"sum above 1", func(w *Weights) { w.Ratings[Batting][0].Weight += 0.1 }, "ratings.batting: weights sum to 1.1"},
		{"unknown attribute", func(w *Weights) { w.Ratings[Power][0].Key = "Gapp" }, `ratings.power: unknown input "Gapp"`},
		{"missing rating", func(w *Weights) { delete(w.Ratings, Stamina) }, "ratings.stamina: missing"},
		{"unknown rating", func(w *Weights) { w.Ratings["speed"] = Formula{{"Speed", 1}} }, "ratings.speed: unknown rating"},
		{"missing overall position", func(w *Weights) { delete(w.Overall, domain.PosCF) }, "overall.CF: missing"},
		{"bad blend input", func(w *Weights) { w.Overall[domain.PosC][0].Key = "Batting" }, `overall.C: unknown input "Batting"`},
		{"negative weight", func(w *Weights) { w.FieldingDefault[0].Weight = -0.1 }, "negative weight"},
		{"missing overall pitcher", func(w *Weights) { delete(w.Overall, domain.PosP) }, "overall.P: missing"},
		{"floor out of range", func(w *Weights) { w.ProficiencyFloor = 1.5 }, "proficiencyFloor: 1.5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := loadConfig(t) // fresh copy per case: the mutations write into its slices and maps
			tt.mutate(&w)
			err := w.Validate()
			if err == nil {
				t.Fatalf("want error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error %q does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{"typo in field name", "version: 1\nratngs: {}\n", "field ratngs not found"},
		{"unknown position", "fielding: {proficiencyFloor: 0.5}\noverall:\n  XX: {batting: 1}\n", `unknown domain.Position "XX"`},
		{"missing floor", "version: 1\n", "proficiencyFloor is required"},
		{"not a number", "ratings:\n  power: {Power: lots}\n", "cannot unmarshal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseWeights([]byte(tt.yaml))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got error %v, want one containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadWeightsFSNamesTheFile(t *testing.T) {
	fsys := fstest.MapFS{
		"bad.yaml": {Data: []byte("version: 1\nfielding: {proficiencyFloor: 0.5}\n")},
	}
	_, err := LoadWeightsFS(fsys, "bad.yaml")
	if err == nil || !strings.Contains(err.Error(), "bad.yaml") || !strings.Contains(err.Error(), "ratings.batting: missing") {
		t.Fatalf("got %v", err)
	}
}

func TestAlternateWeightsChangeOutput(t *testing.T) {
	// testdata/alt_ratings.yaml is config/ratings.yaml with batting = Contact only.
	w, err := LoadWeightsFS(os.DirFS("testdata"), "alt_ratings.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p := makePlayer(map[domain.AttrID]int{domain.Contact: 83, domain.Power: 20}, pos(domain.Pos2B, 100))
	if got := Derive(w, p).Batting; got != 83 {
		t.Errorf("Batting = %d, want 83 (Contact only)", got)
	}
	if got := Derive(loadConfig(t), p).Batting; got == 83 {
		t.Errorf("committed config should not give Contact-only batting")
	}
}
