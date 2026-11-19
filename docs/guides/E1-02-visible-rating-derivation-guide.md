# Guide: building E1.2 (visible rating derivation) in Go

In this story you build `internal/domain/ratings`: a package that turns a player's 28 hidden attributes into the handful of 1–100 ratings viewers see (Batting, Power, Running, Fielding, Catching, Pitching, Stamina, Overall). The weights live in `config/ratings.yaml`, so designers can tune them without recompiling. The story is [E1.2](../../stories/E1-02-visible-rating-derivation.md).

**Time:** 2–3 hours. Type the code rather than pasting it, and run `go build ./...` after each file. Every listing was compiled and tested with `go1.27.3 darwin/arm64`, on top of **your** E1.1 code in `internal/domain`.

This guide assumes the [E1.1 guide](E1-01-domain-types-go-guide.md). Concepts covered there (receivers, comma-ok, nil vs empty, table tests) are linked, not re-explained.

---

## 0. What's new in this story

| Python | Go | Where |
|---|---|---|
| `pip install` plus `requirements.txt` / lock file | `go get` writes `go.mod` (requirements) and `go.sum` (checksums) | Step 2 |
| subpackage `domain/ratings/` | a directory is a package. Imports are **one-way**, and cycles are a compile error | Step 4 |
| `sorted(d.keys())` | `slices.Sorted(maps.Keys(d))`, using Go 1.23 iterators | Step 4 |
| `Optional[float]` / `None` | a pointer, `*float64`, with `nil` meaning "absent" | Step 4 |
| `pathlib` / `importlib.resources` | `io/fs.FS`, one interface for disk, embedded files and in-memory test files | Step 4 |
| `raise` for "can't happen" | `panic`, reserved for programmer errors. Ordinary failures return `error` | Step 5 |
| passing a lambda | function values: `func(key string) float64` | Step 5 |

Files you'll create or change:

```
internal/domain/enums.go, attributes.go   Step 1 (small addition)
go.mod, go.sum                            Step 2
config/ratings.yaml                       Step 3
internal/domain/ratings/weights.go        Step 4
internal/domain/ratings/derive.go         Step 5
cmd/server/main.go                        Step 6 (small addition)
internal/domain/ratings/*_test.go         Step 7
internal/domain/ratings/testdata/         Step 7
```

---

## Step 1: add compile-time interface checks to your E1.1 code

You hit this in E1.1: `UnarshalText` (typo) compiled fine and only failed at runtime, because Go interfaces are implicit. This story leans on those methods even harder: the YAML decoder uses `Position.UnmarshalText` for map keys, and `encoding/json` uses `Position.MarshalText`. So lock them in now.

Change the import at the top of `internal/domain/enums.go` to:

```go
import (
	"encoding"
	"fmt"
)
```

and add at the bottom of the file:

```go

// Compile-time checks: the build fails if a method is missing or misspelled.
var (
	_ encoding.TextMarshaler   = Hand(0)
	_ encoding.TextUnmarshaler = (*Hand)(nil)
	_ encoding.TextMarshaler   = Position(0)
	_ encoding.TextUnmarshaler = (*Position)(nil)
	_ encoding.TextMarshaler   = PitchKind(0)
	_ encoding.TextUnmarshaler = (*PitchKind)(nil)
	_ encoding.TextMarshaler   = BullpenRole(0)
	_ encoding.TextUnmarshaler = (*BullpenRole)(nil)
	_ encoding.TextMarshaler   = Group(0)
	_ encoding.TextUnmarshaler = (*Group)(nil)
)
```

Add at the bottom of `internal/domain/attributes.go` (`encoding/json` is already imported there):

```go

// Compile-time checks for the custom JSON methods above.
var (
	_ json.Marshaler   = Attributes{}
	_ json.Unmarshaler = (*Attributes)(nil)
)
```

- `_` is the blank identifier. The value is thrown away, but the assignment must still type-check, so the compiler verifies the interface is satisfied.
- Value types are checked with a zero value (`Hand(0)`, `Attributes{}`). Pointer-receiver methods are checked with a typed nil pointer (`(*Hand)(nil)`). This also documents which receiver each method uses (E1.1 Step 3).
- With this in place, your E1.1 typo becomes a build error:

```
internal/domain/enums.go:174:31: cannot use (*Hand)(nil) (value of type *Hand) as encoding.TextUnmarshaler value in variable declaration: *Hand does not implement encoding.TextUnmarshaler (missing method UnmarshalText)
```

> **Key takeaways: interface checks**
> - `var _ Interface = Value` makes the compiler check implicit interface satisfaction.
> - Use `T(0)` / `T{}` for value receivers and `(*T)(nil)` for pointer receivers.
> - Add one whenever a method exists *only* to satisfy an interface used by reflection (`encoding/json`, YAML, `fmt`).

---

## Step 2: add your first third-party dependency

From the repo root:

```sh
go get go.yaml.in/yaml/v3
```

Your `go.mod` now has a `require` line, and a new `go.sum` file appears:

```
module baseball-sim

go 1.23

require go.yaml.in/yaml/v3 v3.0.6 // indirect
```

- **`go.mod`** lists direct requirements with minimum versions, roughly `requirements.txt`. **`go.sum`** holds cryptographic hashes of every module version used, like a lock file's hashes. **Commit both.**
- `// indirect` means "nothing imports this yet". Once Step 4 imports it, run `go mod tidy` and the comment disappears. Run `go mod tidy` whenever imports change. It adds what's missing and removes what's unused.
- **Import paths are URLs-ish.** The `/v3` suffix is *semantic import versioning*: a major version is part of the path, so `v2` and `v3` of a library can coexist in one build. No `pip`-style resolver conflicts.
- Downloads go through the Go module proxy (`proxy.golang.org`) and are verified against the public checksum database. Downloaded modules are cached in `$(go env GOMODCACHE)`, shared across projects. There's no per-project `venv`.
- **Why not `gopkg.in/yaml.v3`?** The plan (§3) names it, but that repository has been archived. `go.yaml.in/yaml/v3` is its maintained continuation under the YAML organisation, with the same API.

> **Key takeaways: modules**
> - `go get <path>` adds a dependency. `go mod tidy` keeps `go.mod`/`go.sum` in sync with your imports.
> - Commit `go.sum`. It pins exact content, not just versions.
> - A major version lives in the import path (`/v3`).

---

## Step 3: the config file (`config/ratings.yaml`)

```yaml
# Visible rating weights (plan §5.2). Visible ratings are display-only:
# the engine never reads them, so this file is NOT part of the engine
# version hash.
#
# Every formula is a weighted sum whose weights must sum to 1.
# Inputs are hidden attribute keys exactly as in the domain registry
# (case-sensitive), plus one computed input:
#   $bestPitchGrade  highest Grade in the player's pitch repertoire
#
# Fielding at a position is scaled by proficiency at that position:
#   fielding = raw × (proficiencyFloor + (1 − proficiencyFloor) × proficiency/100)
version: 1

ratings:
  batting:  { Contact: 0.30, Power: 0.25, Eye: 0.20, Gap: 0.15, AvoidK: 0.10 }
  power:    { Power: 0.80, Gap: 0.20 }
  running:  { Speed: 0.50, BaseRunning: 0.30, Stealing: 0.20 }
  catching: { Framing: 0.35, Blocking: 0.30, ArmStrength: 0.20, ArmAccuracy: 0.15 }
  pitching: { Velocity: 0.25, Movement: 0.30, Control: 0.30, $bestPitchGrade: 0.15 }
  stamina:  { Stamina: 1.0 }

fielding:
  proficiencyFloor: 0.5
  default: { Range: 0.30, Reaction: 0.20, Hands: 0.30, ArmStrength: 0.10, ArmAccuracy: 0.10 }
  byPosition: # overrides of default; proposed values, tune freely
    1B: { Range: 0.15, Reaction: 0.20, Hands: 0.50, ArmStrength: 0.05, ArmAccuracy: 0.10 }
    2B: { Range: 0.35, Reaction: 0.25, Hands: 0.30, ArmStrength: 0.05, ArmAccuracy: 0.05 }
    3B: { Range: 0.20, Reaction: 0.30, Hands: 0.25, ArmStrength: 0.15, ArmAccuracy: 0.10 }
    SS: { Range: 0.40, Reaction: 0.20, Hands: 0.25, ArmStrength: 0.10, ArmAccuracy: 0.05 }
    LF: { Range: 0.40, Reaction: 0.20, Hands: 0.25, ArmStrength: 0.10, ArmAccuracy: 0.05 }
    CF: { Range: 0.45, Reaction: 0.25, Hands: 0.20, ArmStrength: 0.10 }
    RF: { Range: 0.35, Reaction: 0.20, Hands: 0.20, ArmStrength: 0.15, ArmAccuracy: 0.10 }

# Blend of *visible* ratings at the player's primary position. Every position
# must be listed. Inputs: batting, power, running, fielding, catching,
# pitching, stamina.
overall:
  P:  { pitching: 0.85, stamina: 0.15 }
  C:  { batting: 0.45, catching: 0.40, running: 0.05, power: 0.10 }
  1B: { batting: 0.55, power: 0.25, fielding: 0.15, running: 0.05 }
  2B: { batting: 0.45, power: 0.10, fielding: 0.35, running: 0.10 }
  3B: { batting: 0.45, power: 0.20, fielding: 0.30, running: 0.05 }
  SS: { batting: 0.45, power: 0.10, fielding: 0.35, running: 0.10 }
  LF: { batting: 0.50, power: 0.20, fielding: 0.20, running: 0.10 }
  CF: { batting: 0.40, power: 0.10, fielding: 0.35, running: 0.15 }
  RF: { batting: 0.50, power: 0.20, fielding: 0.20, running: 0.10 }
  DH: { batting: 0.70, power: 0.30 }
```

The 2B, 3B, LF and RF fielding weights and the whole `overall` block are proposals (the plan leaves them open). The structure is what matters. `.gitkeep` in `config/` can go now that the directory has a real file.

---

## Step 4: parsing and validating weights (`internal/domain/ratings/weights.go`)

Create the directory `internal/domain/ratings/`. It's a separate package that **imports** `domain`. `domain` must never import `ratings` back: Go forbids import cycles at compile time (`import cycle not allowed`). That rule is why dependency direction (engine → domain, never the reverse) is a real architectural constraint here, not just a convention.

### Part 1: types

```go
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
```

- **Import grouping:** stdlib first, then third-party, then this module, separated by blank lines. `gofmt` sorts within each group. gopls (via `goimports`) adds missing imports on save and separates the stdlib automatically. The third-party/local split is a convention you keep by hand.
- **The package name is the last path element of the import path's directory** (`yaml` here, not `v3`), so you write `yaml.NewDecoder`.
- **Package-qualified names read well:** inside this package the constant is `Batting`, and callers write `ratings.Batting`. Go style avoids stutter like `ratings.RatingBatting`.
- **`type Formula []Term` gets methods,** like `type Hand uint8` did. A named slice type is a cheap way to attach behaviour to a list.
- **Determinism, and why `Formula` is a sorted slice, not a map:** floating-point addition isn't associative. In Go:

  ```go
  x, y, z := 0.1, 0.2, 0.3
  fmt.Println((x+y)+z, x+(y+z)) // 0.6000000000000001 0.6
  ```

  If terms were summed in map iteration order, which Go randomises on every `range`, the same player could get bit-different sums on different runs. After rounding that is rare but possible, exactly the kind of flake that's impossible to debug. Sorting the terms once, at load time, removes the hazard.
- `eval` takes a **function value** (`input func(key string) float64`), so one summing loop serves both attribute formulas and the overall blend. Think of it as passing a lambda.
- **`fielding()` is lowercase:** callers outside the package can't see it. Unexported helpers are the default. Export only what other packages need.

### Part 2: parsing

```go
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
```

- **Two structs: raw and domain.** `rawWeights` mirrors the file, and `Weights` is what the program uses. This is the same idea as a Pydantic input schema plus a domain model, and it keeps YAML tags out of the type everyone else uses.
- **Anonymous nested struct:** `Fielding struct { ... }` declares a type inline. That's handy when a shape is used exactly once.
- **`yaml:"..."` tags** work like the `json:"..."` tags from E1.1. Each library reads its own tag key, and a field can carry several: `` `json:"a" yaml:"b"` ``.
- **`map[domain.Position]...` keys decode through your `Position.UnmarshalText`.** The YAML library sees that `*Position` implements `encoding.TextUnmarshaler` (Step 1's check guarantees it does) and turns `"SS"` into `PosSS`. An unknown key such as `XX` produces your E1.1 error message: `unknown domain.Position "XX"`. You wrote zero YAML-specific code for this. This is implicit interfaces paying off.
- **`*float64` for "required" values:** a plain `float64` can't tell "missing" from `0`, because both are the zero value. A pointer is `nil` when the key is absent. This is Go's `Optional[float]`. Read it with `*ptr`, and only after the nil check, because dereferencing `nil` panics.
- **`dec.KnownFields(true)`:** by default, unknown keys are silently ignored, so `ratngs:` would leave you with no ratings at all. Strict decoding turns config typos into startup errors.
- **`errors.New` vs `fmt.Errorf`:** use `errors.New` for a fixed message, and `fmt.Errorf` when formatting or wrapping with `%w`.
- **Iterators (Go 1.23):** `maps.Keys(m)` returns an *iterator*, the equivalent of Python's `dict.keys()` view, not a list. `slices.Sorted` consumes it into a sorted slice. You can also `range` over an iterator directly.
- **`make(Formula, 0, len(m))`:** length 0, capacity `len(m)`. `append` then fills it without reallocating. This is the standard "I know how many items are coming" idiom.

### Part 3: validation

```go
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
		if pos == domain.PosUnknown || pos == domain.PosDH {
			add("%s: not a fielding position", where)
		}
		errs = append(errs, checkFormula(where, w.FieldingByPos[pos], isFormulaInput)...)
	}
	if w.ProficiencyFloor < 0 || w.ProficiencyFloor > 1 {
		add("fielding.proficiencyFloor: %g, want 0..1", w.ProficiencyFloor)
	}

	for pos := domain.PosP; pos <= domain.PosDH; pos++ {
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
```

- **Sorted iteration for stable error messages.** Every loop over a map that *produces output* goes through `slices.Sorted(maps.Keys(...))`. `slices.Sorted` works on `Position` keys because `Position` is an integer type, so it's ordered. That's the determinism rule from E1.1 Step 6 again.
- **`for pos := domain.PosP; pos <= domain.PosDH; pos++`** loops over enum values. It relies on `iota` order from E1.1, so keep `PosP` first and `PosDH` last if you ever add positions.
- **`errs = append(errs, checkFormula(...)...)`:** the trailing `...` spreads one slice into `append`, like `list.extend`.
- **Floats and tolerance:** weights like `0.45 + 0.10 + 0.35 + 0.10` aren't guaranteed to add to exactly `1.0` in binary floating point, so compare with `math.Abs(sum-1) > 1e-6`, never `sum != 1`.
- **`%g`** prints floats compactly (`1.1`, not `1.100000`). `%v` on a slice prints `[batting power ...]`.

### Part 4: loading

```go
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
```

- **`io/fs.FS`** is a one-method interface (`Open(name)`). `os.DirFS(dir)`, an `embed.FS`, and the in-memory `testing/fstest.MapFS` all implement it. Code that takes an `fs.FS` doesn't care where bytes come from, much like accepting any file-like object in Python.
- **Why not embed the YAML into the binary here?** `//go:embed` only accepts files at or below the package's own directory. Trying `//go:embed ../../../config/ratings.yaml` fails with `pattern ../../../config/ratings.yaml: invalid pattern syntax`. Embedding will be done by a package at the repo root (E14.3) and passed in through `LoadWeightsFS`, which is why that function exists.
- Run `go mod tidy` now. The `// indirect` comment on the YAML requirement disappears, because this file imports it.

> **Key takeaways: weights**
> - Separate the raw file shape (`rawWeights`) from the domain type (`Weights`).
> - Use a pointer field to tell "absent" from "zero". Turn on strict decoding for config.
> - Never let map iteration order reach output or float sums: sort keys with `slices.Sorted(maps.Keys(m))`.
> - Compare floats with a tolerance.
> - Accept `fs.FS` when the source of a file should be swappable.

---

## Step 5: deriving ratings (`internal/domain/ratings/derive.go`)

```go
package ratings

import (
	"fmt"
	"math"
	"slices"

	"baseball-sim/internal/domain"
)

// Visible is the set of display-only ratings for one player, each 1-100.
// Zero means "not applicable" and is omitted from JSON.
type Visible struct {
	Batting       int                     `json:"batting"`
	Power         int                     `json:"power"`
	Running       int                     `json:"running"`
	Fielding      int                     `json:"fielding,omitempty"` // at primary position; 0 for DH
	Catching      int                     `json:"catching,omitempty"` // catchers only
	Pitching      int                     `json:"pitching,omitempty"` // players with a repertoire only
	Stamina       int                     `json:"stamina"`
	Overall       int                     `json:"overall"`
	FieldingByPos map[domain.Position]int `json:"fieldingByPos,omitempty"`
}

// Derive computes a player's visible ratings. It is pure: the same weights
// and player always give the same result. w must have passed Validate.
func Derive(w Weights, p domain.Player) Visible {
	attr := func(key string) float64 {
		if key == BestPitchGrade {
			return float64(bestPitchGrade(p.Pitches))
		}
		d, ok := domain.AttrByKey(key)
		if !ok {
			panic(fmt.Sprintf("ratings: unknown input %q (were the weights validated?)", key))
		}
		return float64(p.Attrs.Get(d.ID))
	}

	v := Visible{
		Batting: toRating(w.Ratings[Batting].eval(attr)),
		Power:   toRating(w.Ratings[Power].eval(attr)),
		Running: toRating(w.Ratings[Running].eval(attr)),
		Stamina: toRating(w.Ratings[Stamina].eval(attr)),
	}
	if hasPosition(p, domain.PosC) {
		v.Catching = toRating(w.Ratings[Catching].eval(attr))
	}
	if len(p.Pitches) > 0 {
		v.Pitching = toRating(w.Ratings[Pitching].eval(attr))
	}

	for _, pr := range p.Positions {
		if pr.Position == domain.PosDH {
			continue // DH doesn't field
		}
		raw := w.fielding(pr.Position).eval(attr)
		scale := w.ProficiencyFloor + (1-w.ProficiencyFloor)*float64(pr.Proficiency)/100
		if v.FieldingByPos == nil {
			v.FieldingByPos = make(map[domain.Position]int, len(p.Positions))
		}
		v.FieldingByPos[pr.Position] = toRating(raw * scale)
	}

	if len(p.Positions) > 0 {
		primary := p.Positions[0].Position
		v.Fielding = v.FieldingByPos[primary] // missing key (DH) gives 0
		visible := map[string]int{
			Batting: v.Batting, Power: v.Power, Running: v.Running, Fielding: v.Fielding,
			Catching: v.Catching, Pitching: v.Pitching, Stamina: v.Stamina,
		}
		v.Overall = toRating(w.Overall[primary].eval(func(k string) float64 { return float64(visible[k]) }))
	}
	return v
}

// toRating rounds half away from zero and clamps to 1..100.
func toRating(x float64) int {
	return min(max(int(math.Round(x)), 1), 100)
}

func bestPitchGrade(pitches []domain.PitchType) int {
	best := 0
	for _, pt := range pitches {
		best = max(best, pt.Grade)
	}
	return best
}

func hasPosition(p domain.Player, pos domain.Position) bool {
	return slices.ContainsFunc(p.Positions, func(r domain.PositionRating) bool { return r.Position == pos })
}
```

- **Closures capture variables:** `attr` uses `p` from the enclosing function, and the overall blend passes an inline closure over `visible`. Each closure has the `func(string) float64` shape that `eval` expects.
- **`panic` vs `error`:** `Derive` returns no error because, once weights have passed `Validate`, there is nothing that can fail. An unknown key at this point means a *programmer* skipped validation, which is a bug, not a runtime condition, so it panics. Go convention: return `error` for things the caller can reasonably handle, and `panic` for broken invariants. Ignoring `ok` instead (`d, _ := domain.AttrByKey(key)`) would be far worse. `d` would be the zero `AttrDef`, whose `ID` 0 is `Contact`, so every bad key would silently read the Contact value.
- **Reading a missing map key returns the zero value,** so `v.FieldingByPos[primary]` is `0` for a DH (no entry) and `visible[k]` is `0` for an unknown blend input. Writing to a nil map panics, which is why `FieldingByPos` is created lazily with `make`. Leaving it `nil` for a DH also lets `omitempty` drop it from JSON (E1.1 Step 4).
- **`int(math.Round(x))`:** `math.Round` rounds half away from zero (64.5 → 65), as the story requires. Converting a float to an `int` with `int(...)` *truncates* toward zero, so always round first.
- **`map[domain.Position]int` as a JSON object:** `encoding/json` uses `Position.MarshalText` for map keys and sorts them, so the output is `"fieldingByPos":{"1B":46,"SS":61}`, not numeric keys. This is the second payoff from Step 1.
- **Purity:** `Derive` reads no clock, global RNG or file, and only ranges over a slice. That's what makes it deterministic, and it's the same discipline the engine (E2) will follow.

> **Key takeaways: derive**
> - Pass behaviour as function values. Closures capture what they need.
> - `panic` for violated invariants, `error` for expected failures. Never discard a comma-ok `ok` that matters.
> - Missing map keys read as zero, and writes need `make` first.
> - Round before converting a float to an `int`.

---

## Step 6: fail fast at startup (`cmd/server/main.go`)

Add the import and the check at the top of `main`:

```go
import (
	"log"
	"net/http"
	"time"

	"baseball-sim/internal/domain/ratings"
)
```

```go
func main() {
	// Fail fast: a broken config must stop the process before it serves anything.
	if _, err := ratings.LoadWeights("config/ratings.yaml"); err != nil {
		log.Fatalf("startup: %v", err)
	}

	srv := &http.Server{
```

`log.Fatalf` prints and exits with status 1. The weights are discarded (`_`) for now. E12.6 will keep them to serve player ratings, and E0.4 will make the path configurable. The relative path works because `make dev` runs from the repo root.

With a typo in the config (`Gapp: 0.25`), `go run ./cmd/server` prints every problem at once and exits:

```
2026/11/05 16:54:20 startup: ratings: config/ratings.yaml: invalid weights:
ratings.power: unknown input "Gapp"
ratings.power: weights sum to 1.05, want 1
exit status 1
```

`cmd/seed` is still a stub. Wire the same check into it when you do E1.5.

---

## Step 7: tests

### Test data

```sh
mkdir -p internal/domain/ratings/testdata
cp config/ratings.yaml internal/domain/ratings/testdata/alt_ratings.yaml
```

In `alt_ratings.yaml`, change the batting line to:

```yaml
  batting:  { Contact: 1.0 }
```

### `weights_test.go`

```go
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
	if len(w.Overall) != 10 {
		t.Errorf("overall covers %d positions, want 10", len(w.Overall))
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
		{"bad blend input", func(w *Weights) { w.Overall[domain.PosDH][0].Key = "Batting" }, `overall.DH: unknown input "Batting"`},
		{"negative weight", func(w *Weights) { w.FieldingDefault[0].Weight = -0.1 }, "negative weight"},
		{"DH fielding override", func(w *Weights) { w.FieldingByPos[domain.PosDH] = w.FieldingDefault }, "fielding.byPosition.DH: not a fielding position"},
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
```

- **`go test` runs each package in its own directory,** so the committed config is `../../../config/ratings.yaml` from here, while `testdata/...` is right next to the tests. Use `filepath.Join` so the separators are right on every OS.
- **Testing the committed config** (`TestCommittedConfigIsValid`) means a bad edit to `ratings.yaml` fails CI, not just startup.
- **`TestFormulasAreSorted` tests the invariant, not a symptom.** A sorting bug would almost never change a rounded rating, so an output-based test wouldn't catch it. Checking the property the determinism depends on does catch it, every time (see Step 8).
- **`w.Ratings[Batting][0].Weight += 0.1` compiles** because the map value is a *slice*, and slice elements are addressable through the slice's pointer. Had the map stored a struct, Go would refuse: `players["p1"].Nickname = "Oak"` gives `cannot assign to struct field players["p1"].Nickname in map`. Map values aren't addressable, because the map may move them in memory. You'd have to copy out, modify, and store back.
- **`fstest.MapFS`** is an in-memory filesystem from the standard library. It's a fixture without touching disk, and it proves `LoadWeightsFS` works with any `fs.FS`.

### `derive_test.go`

```go
package ratings

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"

	"baseball-sim/internal/domain"
)

// makePlayer returns a player with default (50) attributes, the given
// overrides, and the given positions (the first is primary).
func makePlayer(attrs map[domain.AttrID]int, positions ...domain.PositionRating) domain.Player {
	a := domain.DefaultAttributes()
	for id, v := range attrs {
		a.Set(id, v)
	}
	return domain.Player{ID: "p_test", Attrs: a, Positions: positions}
}

func pos(p domain.Position, proficiency int) domain.PositionRating {
	return domain.PositionRating{Position: p, Proficiency: proficiency}
}

func TestDeriveHandComputed(t *testing.T) {
	w := loadConfig(t)

	hitter := makePlayer(map[domain.AttrID]int{
		domain.Contact: 80, domain.Power: 60, domain.Eye: 70, domain.Gap: 50, domain.AvoidK: 40,
		domain.Speed: 90, domain.BaseRunning: 70, domain.Stealing: 40,
	}, pos(domain.PosSS, 100))

	catcher := makePlayer(map[domain.AttrID]int{
		domain.Framing: 80, domain.Blocking: 60, domain.ArmStrength: 70, domain.ArmAccuracy: 40,
	}, pos(domain.PosC, 100))

	pitcher := makePlayer(map[domain.AttrID]int{
		domain.Velocity: 90, domain.Movement: 70, domain.Control: 62, domain.Stamina: 35,
	}, pos(domain.PosP, 100))
	pitcher.Pitches = []domain.PitchType{
		{Kind: domain.PitchFourSeam, Grade: 55, Usage: 0.6},
		{Kind: domain.PitchSlider, Grade: 80, Usage: 0.4},
	}

	tests := []struct {
		name   string
		player domain.Player
		get    func(Visible) int
		want   int
	}{
		// .30·80 + .25·60 + .20·70 + .15·50 + .10·40 = 64.5 → rounds half away from zero
		{"batting", hitter, func(v Visible) int { return v.Batting }, 65},
		// .80·60 + .20·50 = 58
		{"power", hitter, func(v Visible) int { return v.Power }, 58},
		// .50·90 + .30·70 + .20·40 = 74
		{"running", hitter, func(v Visible) int { return v.Running }, 74},
		// SS: .40·50 + .20·50 + .25·50 + .10·50 + .05·50 = 50, × (0.5 + 0.5·1.00)
		{"fielding", hitter, func(v Visible) int { return v.Fielding }, 50},
		// SS blend: .45·65 + .10·58 + .35·50 + .10·74 = 59.7
		{"overall SS", hitter, func(v Visible) int { return v.Overall }, 60},
		// .35·80 + .30·60 + .20·70 + .15·40 = 66
		{"catching", catcher, func(v Visible) int { return v.Catching }, 66},
		// .25·90 + .30·70 + .30·62 + .15·80 (best pitch) = 74.1
		{"pitching", pitcher, func(v Visible) int { return v.Pitching }, 74},
		{"stamina", pitcher, func(v Visible) int { return v.Stamina }, 35},
		// P blend: .85·74 + .15·35 = 68.15
		{"overall P", pitcher, func(v Visible) int { return v.Overall }, 68},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.get(Derive(w, tt.player)); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestFieldingIsPositionWeighted(t *testing.T) {
	w := loadConfig(t)
	rangy := map[domain.AttrID]int{domain.Range: 90, domain.Hands: 30}

	v := Derive(w, makePlayer(rangy, pos(domain.PosSS, 100), pos(domain.Pos1B, 100)))
	// SS: 36 + 10 + 7.5 + 5 + 2.5 = 61;  1B: 13.5 + 10 + 15 + 2.5 + 5 = 46
	if v.FieldingByPos[domain.PosSS] != 61 || v.FieldingByPos[domain.Pos1B] != 46 {
		t.Fatalf("FieldingByPos = %v, want SS:61 1B:46", v.FieldingByPos)
	}

	lowProf := Derive(w, makePlayer(rangy, pos(domain.PosSS, 60)))
	// 61 × (0.5 + 0.5·0.60) = 48.8
	if got := lowProf.FieldingByPos[domain.PosSS]; got != 49 {
		t.Errorf("SS fielding at proficiency 60 = %d, want 49", got)
	}
}

func TestDeriveExtremes(t *testing.T) {
	w := loadConfig(t)
	for _, level := range []int{1, 50, 100} {
		attrs := map[domain.AttrID]int{}
		for _, d := range domain.AllAttrs() {
			attrs[d.ID] = level
		}
		// A catcher who can also pitch, so every rating applies.
		p := makePlayer(attrs, pos(domain.PosC, 100), pos(domain.PosP, 100))
		p.Pitches = []domain.PitchType{{Kind: domain.PitchFourSeam, Grade: level, Usage: 1}}

		v := Derive(w, p)
		got := map[string]int{
			"batting": v.Batting, "power": v.Power, "running": v.Running, "fielding": v.Fielding,
			"catching": v.Catching, "pitching": v.Pitching, "stamina": v.Stamina, "overall": v.Overall,
			"fielding P": v.FieldingByPos[domain.PosP],
		}
		for name, r := range got {
			if r < level-1 || r > level+1 {
				t.Errorf("all attributes %d: %s = %d, want %d±1", level, name, r, level)
			}
		}
	}
}

func TestApplicability(t *testing.T) {
	w := loadConfig(t)
	dh := makePlayer(nil, pos(domain.PosDH, 100))
	v := Derive(w, dh)
	if v.Catching != 0 || v.Pitching != 0 || v.Fielding != 0 || v.FieldingByPos != nil {
		t.Fatalf("DH got catching=%d pitching=%d fielding=%d byPos=%v, want all empty",
			v.Catching, v.Pitching, v.Fielding, v.FieldingByPos)
	}

	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"catching"`, `"pitching"`, `"fielding"`, `"fieldingByPos"`} {
		if strings.Contains(string(b), key) {
			t.Errorf("JSON %s should omit %s", b, key)
		}
	}
}

func TestVisibleJSONUsesPositionNames(t *testing.T) {
	w := loadConfig(t)
	p := makePlayer(map[domain.AttrID]int{domain.Range: 90, domain.Hands: 30}, pos(domain.PosSS, 100), pos(domain.Pos1B, 100))
	b, err := json.Marshal(Derive(w, p))
	if err != nil {
		t.Fatal(err)
	}
	if want := `"fieldingByPos":{"1B":46,"SS":61}`; !strings.Contains(string(b), want) {
		t.Errorf("JSON %s does not contain %s", b, want)
	}
}

func TestDeriveAlwaysInRange(t *testing.T) {
	w := loadConfig(t)
	r := rand.New(rand.NewPCG(7, 8))
	allPositions := []domain.Position{
		domain.PosP, domain.PosC, domain.Pos1B, domain.Pos2B, domain.Pos3B,
		domain.PosSS, domain.PosLF, domain.PosCF, domain.PosRF, domain.PosDH,
	}

	for i := range 2000 {
		attrs := map[domain.AttrID]int{}
		for _, d := range domain.AllAttrs() {
			attrs[d.ID] = d.Min + r.IntN(d.Max-d.Min+1)
		}
		var positions []domain.PositionRating
		for range 1 + r.IntN(3) {
			positions = append(positions, pos(allPositions[r.IntN(len(allPositions))], 1+r.IntN(100)))
		}
		p := makePlayer(attrs, positions...)
		for range r.IntN(4) {
			p.Pitches = append(p.Pitches, domain.PitchType{Kind: domain.PitchCurve, Grade: 1 + r.IntN(100), Usage: 1})
		}

		v := Derive(w, p)
		always := []int{v.Batting, v.Power, v.Running, v.Stamina, v.Overall}
		for _, x := range v.FieldingByPos {
			always = append(always, x)
		}
		if hasPosition(p, domain.PosC) {
			always = append(always, v.Catching)
		} else if v.Catching != 0 {
			t.Fatalf("case %d: non-catcher has catching %d", i, v.Catching)
		}
		if len(p.Pitches) > 0 {
			always = append(always, v.Pitching)
		} else if v.Pitching != 0 {
			t.Fatalf("case %d: non-pitcher has pitching %d", i, v.Pitching)
		}
		for _, x := range always {
			if x < 1 || x > 100 {
				t.Fatalf("case %d: rating %d out of 1..100 in %+v", i, x, v)
			}
		}
	}
}

func TestDerivePanicsOnUnvalidatedWeights(t *testing.T) {
	w := loadConfig(t)
	w.Ratings[Power] = Formula{{"Pwoer", 1}} // skipped Validate on purpose

	defer func() {
		if recover() == nil {
			t.Fatal("want panic for unknown input")
		}
	}()
	Derive(w, makePlayer(nil, pos(domain.Pos1B, 100)))
}
```

- **Variadic parameters:** `makePlayer(attrs, positions ...domain.PositionRating)` collects the trailing arguments into a slice, and `makePlayer(attrs, positions...)` spreads one back in. It works like `*args`.
- **`makePlayer(nil, ...)`:** a nil map is fine to *range over* (zero iterations) and to read from. Only writing to it panics.
- **Comments show the hand calculation** next to each expected value. That's what makes a hand-computed test reviewable, and when weights change you can see which numbers to redo.
- **Ranging over the `got` map in `TestDeriveExtremes` is fine:** the order only affects the order of failure messages, not results. Contrast with `Validate`, where messages are output and must be stable.
- **`defer` plus `recover()`:** `defer` runs a function when the enclosing function returns, *including during a panic*. Inside a deferred function, `recover()` stops the panic and returns its value (or `nil` if there was none). This is the only way to test a panic, and roughly equivalent to `pytest.raises`. Outside tests and the HTTP server's top level, you'll rarely use `recover`.
- **Seeded property test** (`rand.NewPCG(7, 8)`), same idea as E1.1 Step 7.

### Run them

```sh
go mod tidy
go test ./internal/domain/... -count=1          # ... = this package and all below it
go test ./internal/domain/ratings -run TestDeriveHandComputed -v
go test ./... -count=1
go vet ./...
```

`./internal/domain/...` runs both `domain` and `domain/ratings`. The `...` wildcard means "this directory and everything under it". You should see 13 top-level tests pass in `ratings` (35 including subtests).

> **Key takeaways: testing**
> - Tests run with the package directory as the working directory, so locate fixtures relative to it.
> - Test invariants (sorted terms) when symptoms (wrong output) are too rare to catch.
> - Map values aren't addressable, but slice elements inside them are.
> - `defer`/`recover` is how you assert a panic.
> - `fstest.MapFS` gives you in-memory file fixtures for anything that takes `fs.FS`.

---

## Step 8: break it on purpose

Make each change, run `go test ./internal/domain/... -count=1` (or `go build ./...`), read the failure, then revert.

1. **Lax YAML decoding.** Delete `dec.KnownFields(true)`. The typo case now fails because the misspelled section was silently ignored, and only a later check notices something is missing:
   ```
   --- FAIL: TestParseErrors/typo_in_field_name
       weights_test.go:102: got error parse: fielding.proficiencyFloor is required, want one containing "field ratngs not found"
   ```
2. **Unsorted formula terms.** In `toFormula`, replace the sorted loop with `for k, v := range m { f = append(f, Term{Key: k, Weight: v}) }`. Every rating test still passes, which is the danger. Only the invariant test catches it, and the term order it prints changes from run to run:
   ```
   --- FAIL: TestFormulasAreSorted
       weights_test.go:51: formula terms not sorted by key: [{Range 0.3} {Reaction 0.2} {Hands 0.3} {ArmStrength 0.1} {ArmAccuracy 0.1}]
   ```
3. **Discarding `ok`.** In `Derive`, replace the lookup and `panic` with `d, _ := domain.AttrByKey(key)` (and drop the now-unused `fmt` import). The bad key silently reads `Contact`:
   ```
   --- FAIL: TestDerivePanicsOnUnvalidatedWeights
       derive_test.go:204: want panic for unknown input
   ```
4. **Plain `float64` for a required field.** Change `ProficiencyFloor *float64` to `float64`, delete the nil check, and use `raw.Fielding.ProficiencyFloor` directly. A missing floor is now indistinguishable from `0`:
   ```
   --- FAIL: TestParseErrors/missing_floor
       weights_test.go:102: got error <nil>, want one containing "proficiencyFloor is required"
   ```
5. **Embedding from a parent directory.** Add a file `embed.go` in `ratings` containing `import _ "embed"` and `//go:embed ../../../config/ratings.yaml` above `var defaultYAML []byte`. `go build` fails with `pattern ../../../config/ratings.yaml: invalid pattern syntax`.
6. **Your E1.1 typo, now caught at build time.** Rename `UnmarshalText` on `*Hand` to `UnarshalText`. `go build ./...` fails with the `missing method UnmarshalText` error shown in Step 1.

---

## Step 9: check against the story's acceptance criteria

| Acceptance criterion (E1.2) | Covered by |
|---|---|
| Each rating equals hand-computed values | `TestDeriveHandComputed` |
| Position-weighted fielding (SS > 1B for high Range, low Hands); lower proficiency gives lower value | `TestFieldingIsPositionWeighted` |
| All-50 gives 50±1, all-100 gives 100, all-1 gives 1 | `TestDeriveExtremes` |
| `Validate` rejects bad sums, unknown attributes and a missing `overall` position, naming the key | `TestValidateRejects` |
| Pitching uses the best pitch grade; non-pitchers have no Pitching and non-catchers no Catching | `TestDeriveHandComputed` ("pitching"), `TestApplicability`, `TestDeriveAlwaysInRange` |
| Changing YAML changes output without recompiling (alternate file from `testdata/`) | `TestAlternateWeightsChangeOutput` |
| Committed config is valid; property test keeps ratings in 1..100 | `TestCommittedConfigIsValid`, `TestDeriveAlwaysInRange` |
| Startup fails fast on bad config | Step 6 (`cmd/server`), `TestParseErrors`, `TestLoadWeightsFSNamesTheFile` |

Finish with `gofmt -l .` (should print nothing), `go vet ./...`, `go mod tidy` (no changes), and `make test`.

**Deliberate deviations from the story**, worth noting in your PR description:
- **YAML library:** `go.yaml.in/yaml/v3` instead of `gopkg.in/yaml.v3`. The latter is archived, and this is its maintained continuation with the same API.
- **`proficiencyFloor`:** the fielding proficiency factor is configurable as `fielding.proficiencyFloor` (0.5), which is required in the YAML.
- **`LoadWeights` validates:** it calls `Validate` itself, so callers can't forget. `ParseWeights` plus `Validate` remain available separately.
- **Stricter `Validate`:** it also rejects negative weights, a DH fielding override, unknown rating names, and a floor outside 0..1.
- **Overall uses rounded inputs:** it blends the rounded visible ratings, not the raw float values.
- **`Derive` can panic:** it panics if given weights that were never validated. That's a programmer error.
- **`cmd/seed` not wired yet:** the startup check is wired into `cmd/server` only. `cmd/seed` follows in E1.5, since it's still a stub.

---

## Summary: the Go ideas this story taught you

1. **Compile-time interface checks** (`var _ I = T(0)`) turn implicit-interface typos into build errors.
2. **Modules:** `go get`, `go mod tidy`, commit `go.sum`, and major versions in import paths (`/v3`).
3. **Packages are one-way dependencies.** Import cycles don't compile, so `domain` can't import `ratings`.
4. **Raw versus domain types** for config, struct tags per library, and strict decoding with `KnownFields(true)`.
5. **Pointers for optional values** (`*float64`, nil = absent), dereferenced only after a nil check.
6. **Determinism with floats:** addition isn't associative, so sort terms once with `slices.Sorted(maps.Keys(m))` and never let map order reach a sum or output.
7. **Iterators** (`maps.Keys`) and the `slices` helpers (`Sorted`, `Contains`, `ContainsFunc`, `IsSortedFunc`).
8. **Function values and closures** as pluggable inputs (`eval(input func(string) float64)`).
9. **`panic` for broken invariants, `error` for expected failures.** `defer`/`recover` lets a test assert a panic.
10. **`io/fs.FS`** abstracts file sources. `//go:embed` can't reach parent directories.
11. **Map semantics:** missing keys read as zero, writes need `make`, and values aren't addressable (slice elements inside them are).

Next up is [E1.3](../../stories/E1-03-player-generator.md) (player generator). It generates `domain.Player` values with seeded `math/rand/v2` streams and can call `ratings.Derive` to show each generated player's visible ratings.
