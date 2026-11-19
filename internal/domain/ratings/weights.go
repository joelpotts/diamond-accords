// Package ratings derives display-only visible ratings (1-100) from a
// player's hidden attributes, using weights loaded from config/ratings.yaml.
package ratings

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"slices"

	"go.yaml.in/yaml/v3"

	"baseball-sim/internal/domain"
)

// BestPitchGrade is a computed formula input: the highest Grade in the
// player's pitch repertoire.
const BestPitchGrade = "$bestPitchGrade"

// Visible rating names, as written in ratings.yaml.
const (
	Batting  = "batting"
	Power    = "power"
	Running  = "running"
	Fielding = "fielding"
	Catching = "catching"
	Pitching = "pitching"
	Stamina  = "stamina"
)

// formulaRatings must all appear under `ratings:` in the YAML.
var formulaRatings = []string{Batting, Power, Running, Catching, Pitching, Stamina}

// blendInputs are the visible ratings an `overall:` blend may use.
var blendInputs = []string{Batting, Power, Running, Fielding, Catching, Pitching, Stamina}

const sumTolerance = 1e-6

// Term is one weighted input of a formula.
type Term struct {
	Key    string // attribute key, BestPitchGrade, or (in blends) a visible rating name
	Weight float64
}

// Formula is a weighted sum. Terms are sorted by Key so that evaluation
// always adds them in the same order (float addition is not associative).
type Formula []Term

// Sum returns the total of the weights.
func (f Formula) Sum() float64 {
	var s float64
	for _, t := range f {
		s += t.Weight
	}
	return s
}

// eval returns Σ weight × input(key), in term order.
func (f Formula) eval(input func(key string) float64) float64 {
	var s float64
	for _, t := range f {
		s += t.Weight * input(t.Key)
	}
	return s
}

// Weights is the parsed, validated content of ratings.yaml.
type Weights struct {
	Version          int
	Ratings          map[string]Formula // keyed by formulaRatings names
	FieldingDefault  Formula
	FieldingByPos    map[domain.Position]Formula
	ProficiencyFloor float64
	Overall          map[domain.Position]Formula // terms keyed by blendInputs names
}

// fielding returns the fielding formula for pos.
func (w Weights) fielding(pos domain.Position) Formula {
	if f, ok := w.FieldingByPos[pos]; ok {
		return f
	}
	return w.FieldingDefault
}

// rawWeights mirrors the YAML layout exactly.
type rawWeights struct {
	Version  int                           `yaml:"version"`
	Ratings  map[string]map[string]float64 `yaml:"ratings"`
	Fielding struct {
		ProficiencyFloor *float64                               `yaml:"proficiencyFloor"`
		Default          map[string]float64                     `yaml:"default"`
		ByPosition       map[domain.Position]map[string]float64 `yaml:"byPosition"`
	} `yaml:"fielding"`
	Overall map[domain.Position]map[string]float64 `yaml:"overall"`
}

// ParseWeights decodes ratings.yaml content. It rejects unknown YAML fields
// but does not check weights; call Validate for that.
func ParseWeights(data []byte) (Weights, error) {
	var raw rawWeights
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // a typo like "ratngs:" is an error, not silently ignored
	if err := dec.Decode(&raw); err != nil {
		return Weights{}, fmt.Errorf("parse: %w", err)
	}
	if raw.Fielding.ProficiencyFloor == nil {
		return Weights{}, errors.New("parse: fielding.proficiencyFloor is required")
	}

	w := Weights{
		Version:          raw.Version,
		Ratings:          make(map[string]Formula, len(raw.Ratings)),
		FieldingDefault:  toFormula(raw.Fielding.Default),
		FieldingByPos:    make(map[domain.Position]Formula, len(raw.Fielding.ByPosition)),
		ProficiencyFloor: *raw.Fielding.ProficiencyFloor,
		Overall:          make(map[domain.Position]Formula, len(raw.Overall)),
	}
	// Ranging over maps here is fine: we only build other maps, and the
	// order-sensitive part (the terms) is sorted by toFormula.
	for name, m := range raw.Ratings {
		w.Ratings[name] = toFormula(m)
	}
	for pos, m := range raw.Fielding.ByPosition {
		w.FieldingByPos[pos] = toFormula(m)
	}
	for pos, m := range raw.Overall {
		w.Overall[pos] = toFormula(m)
	}
	return w, nil
}

// toFormula turns a YAML map into terms sorted by key.
func toFormula(m map[string]float64) Formula {
	f := make(Formula, 0, len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		f = append(f, Term{Key: k, Weight: m[k]})
	}
	return f
}

// Validate reports every problem: missing or unknown ratings, unknown input
// keys, negative weights, sums other than 1, and positions missing from
// overall.
func (w Weights) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	for _, name := range formulaRatings {
		f, ok := w.Ratings[name]
		if !ok {
			add("ratings.%s: missing", name)
			continue
		}
		errs = append(errs, checkFormula("ratings."+name, f, isFormulaInput)...)
	}
	for _, name := range slices.Sorted(maps.Keys(w.Ratings)) {
		if !slices.Contains(formulaRatings, name) {
			add("ratings.%s: unknown rating (want one of %v)", name, formulaRatings)
		}
	}

	errs = append(errs, checkFormula("fielding.default", w.FieldingDefault, isFormulaInput)...)
	for _, pos := range slices.Sorted(maps.Keys(w.FieldingByPos)) {
		where := fmt.Sprintf("fielding.byPosition.%s", pos)
		if pos == domain.PosUnknown {
			add("%s: not a fielding position", where)
		}
		errs = append(errs, checkFormula(where, w.FieldingByPos[pos], isFormulaInput)...)
	}
	if w.ProficiencyFloor < 0 || w.ProficiencyFloor > 1 {
		add("fielding.proficiencyFloor: %g, want 0..1", w.ProficiencyFloor)
	}

	for pos := domain.PosP; pos <= domain.PosRF; pos++ {
		f, ok := w.Overall[pos]
		if !ok {
			add("overall.%s: missing", pos)
			continue
		}
		errs = append(errs, checkFormula("overall."+pos.String(), f, isBlendInput)...)
	}
	if _, ok := w.Overall[domain.PosUnknown]; ok {
		add("overall: empty position key")
	}

	return errors.Join(errs...)
}

func checkFormula(where string, f Formula, validInput func(string) bool) []error {
	if len(f) == 0 {
		return []error{fmt.Errorf("%s: no inputs", where)}
	}
	var errs []error
	for _, t := range f {
		if !validInput(t.Key) {
			errs = append(errs, fmt.Errorf("%s: unknown input %q", where, t.Key))
		}
		if t.Weight < 0 {
			errs = append(errs, fmt.Errorf("%s.%s: negative weight %g", where, t.Key, t.Weight))
		}
	}
	if sum := f.Sum(); math.Abs(sum-1) > sumTolerance {
		errs = append(errs, fmt.Errorf("%s: weights sum to %g, want 1", where, sum))
	}
	return errs
}

func isFormulaInput(key string) bool {
	_, ok := domain.AttrByKey(key)
	return ok || key == BestPitchGrade
}

func isBlendInput(key string) bool { return slices.Contains(blendInputs, key) }

// LoadWeights reads, parses and validates a ratings file from disk.
// Call it at startup so a bad config stops the process immediately.
func LoadWeights(path string) (Weights, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Weights{}, fmt.Errorf("ratings: %w", err)
	}
	return load(data, path)
}

// LoadWeightsFS is LoadWeights for any fs.FS (embedded files, test fixtures).
func LoadWeightsFS(fsys fs.FS, path string) (Weights, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return Weights{}, fmt.Errorf("ratings: %w", err)
	}
	return load(data, path)
}

func load(data []byte, path string) (Weights, error) {
	w, err := ParseWeights(data)
	if err != nil {
		return Weights{}, fmt.Errorf("ratings: %s: %w", path, err)
	}
	if err := w.Validate(); err != nil {
		return Weights{}, fmt.Errorf("ratings: %s: invalid weights:\n%w", path, err)
	}
	return w, nil
}
