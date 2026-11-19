# Guide: building E1.1 (attribute registry and domain types) in Go

This guide walks you through implementing [E1.1](../../stories/E1-01-attribute-registry-and-domain-types.md) yourself. It assumes you already know how to program, and know Python and Vue well. It spends its words on what is different in Go.

**You will build:** `internal/domain`, the package that defines players, teams and the 28 hidden attributes. Everything else in the project (generator, engine, DB, API) imports it.

**Time:** 2–4 hours if you type it out and run the tests as you go.

**How to use it:** create each file as you reach its step and type the code rather than pasting it. Run `go build ./...` after each file. Every listing was compiled and tested with Go 1.27 against this repo's `go.mod`. Each section ends with a **Key takeaways** box.

---

## 0. Go orientation for a Python developer

The mapping you need for this story:

| Python | Go | Notes |
|---|---|---|
| package = directory with `__init__.py` | package = directory; every file starts `package domain` | All files in a directory share one namespace. There are no per-file imports of each other's symbols. |
| `pyproject.toml` | `go.mod` | Ours declares `module baseball-sim`, so this package imports as `baseball-sim/internal/domain`. |
| `_private` by convention | **lowercase = unexported, Capitalized = exported** | The compiler enforces this. `registry` is invisible outside the package and `Registry` would be visible. |
| `internal` by convention | `internal/` directory | The compiler forbids imports of `internal/...` from outside this module. |
| `class` with methods | `type X struct{...}` plus `func (x X) Method()` | Methods attach to any named type, even `type Hand uint8`. Go has no inheritance. |
| `None` | zero values | Every type has one: `0`, `""`, `false`, `nil`. A `var p Player` is fully usable. |
| exceptions | `error` return values | `if err != nil { return err }` is the normal control flow. |
| `black` | `gofmt` | Formatting isn't up for debate. Tabs for indentation. Run `gofmt -w .` or let the editor do it on save. |
| `pytest` | `go test` | Tests live in `*_test.go` files next to the code (Step 7). |

Two more things matter all through this guide:

- **Arrays are values; slices and maps are references.** `[28]int16` is 28 numbers stored inline. Assigning it copies all 28. `[]int16` (a slice) is a small header pointing at a shared backing array, much like a Python list. This distinction drives several design choices below.
- **Interfaces are satisfied implicitly.** If your type has a method `MarshalText() ([]byte, error)`, it *is* an `encoding.TextMarshaler`. You never write `implements`. It works like Python duck typing, except the compiler checks it.

Your editor should run `gopls` (the Go language server). In VS Code, install the official **Go** extension. It installs `gopls` and formats on save.

Files you will create, all in `internal/domain/` (the `doc.go` from E0.1 is already there):

```
enums.go        Step 1
attributes.go   Steps 2-3
player.go       Steps 4-5
team.go         Steps 4-5
park.go         Step 4
validate.go     Step 6
*_test.go       Step 7
testdata/       Step 7
```

---

## Step 1: enums (`enums.go`)

Go has no `enum` keyword. The idiom is a **named integer type** plus a block of constants using **`iota`**: a counter that starts at 0 and increments on each line of a `const` block.

```go
package domain

import "fmt"

// Hand is a batting or throwing hand.
type Hand uint8

const (
	HandUnknown Hand = iota // zero value: "not set"
	HandL
	HandR
	HandS // switch hitter (batting only)
)

var handNames = []string{"", "L", "R", "S"}

func (h Hand) String() string                { return enumString(h, handNames) }
func (h Hand) MarshalText() ([]byte, error)  { return enumMarshal(h, handNames) }
func (h *Hand) UnmarshalText(b []byte) error { return enumUnmarshal(h, handNames, b) }
```

Things to notice:

- **The zero value is deliberately "unknown".** `var h Hand` gives `HandUnknown`, so a forgotten field shows up as invalid instead of silently meaning "Left". This is idiomatic Go: design types so the zero value is safe or obviously empty.
- **`String()`** satisfies `fmt.Stringer`, Go's equivalent of `__str__`. `fmt.Println(h)` and `%v` use it automatically.
- **`MarshalText` / `UnmarshalText`** satisfy `encoding.TextMarshaler`/`TextUnmarshaler`. `encoding/json` checks for these, so a `Hand` field serialises as `"R"` instead of `2`. You don't register anything; having the methods is enough.
- **Receivers:** `(h Hand)` is a *value receiver* (gets a copy, like a normal argument). `(h *Hand)` is a *pointer receiver*, needed by `UnmarshalText` because it must change the caller's variable. Python's `self` is always a reference, but Go makes you choose. See the rule in Step 3.

The three helpers are shared by all five enums, using **generics**:

```go
// --- generic helpers shared by every enum above ---

func enumString[T ~uint8](v T, names []string) string {
	if int(v) < len(names) {
		return names[v]
	}
	return fmt.Sprintf("%T(%d)", v, v)
}

func enumMarshal[T ~uint8](v T, names []string) ([]byte, error) {
	if int(v) >= len(names) {
		return nil, fmt.Errorf("invalid %T value %d", v, v)
	}
	return []byte(names[v]), nil
}

func enumUnmarshal[T ~uint8](dst *T, names []string, b []byte) error {
	s := string(b)
	for i, name := range names {
		if name == s {
			*dst = T(i)
			return nil
		}
	}
	return fmt.Errorf("unknown %T %q", *dst, s)
}
```

- `[T ~uint8]` declares a type parameter. The **`~`** means "any type whose underlying type is `uint8`", so `Hand`, `Position` and the rest all qualify. Without `~`, only `uint8` itself would.
- `%T` prints the type name (`domain.Hand`), which makes error messages self-describing for free.
- `for i, name := range names` is Go's `for i, name in enumerate(names)`.
- Functions return `(value, error)` pairs. There is no `raise`.

Now add the other four enums the same way. Put them between `Hand` and the helpers:

```go
// Position is a defensive position (or DH).
type Position uint8

const (
	PosUnknown Position = iota
	PosP
	PosC
	Pos1B
	Pos2B
	Pos3B
	PosSS
	PosLF
	PosCF
	PosRF
	PosDH
)

var positionNames = []string{"", "P", "C", "1B", "2B", "3B", "SS", "LF", "CF", "RF", "DH"}

func (p Position) String() string                { return enumString(p, positionNames) }
func (p Position) MarshalText() ([]byte, error)  { return enumMarshal(p, positionNames) }
func (p *Position) UnmarshalText(b []byte) error { return enumUnmarshal(p, positionNames, b) }

// PitchKind is a pitch in a pitcher's repertoire.
type PitchKind uint8

const (
	PitchUnknown PitchKind = iota
	PitchFourSeam
	PitchSinker
	PitchCutter
	PitchSlider
	PitchCurve
	PitchChangeup
	PitchSplitter
	PitchKnuckle
)

var pitchKindNames = []string{"", "FourSeam", "Sinker", "Cutter", "Slider", "Curve", "Changeup", "Splitter", "Knuckle"}

func (k PitchKind) String() string                { return enumString(k, pitchKindNames) }
func (k PitchKind) MarshalText() ([]byte, error)  { return enumMarshal(k, pitchKindNames) }
func (k *PitchKind) UnmarshalText(b []byte) error { return enumUnmarshal(k, pitchKindNames, b) }

// BullpenRole is a reliever's role.
type BullpenRole uint8

const (
	RoleUnknown BullpenRole = iota
	RoleCloser
	RoleSetup
	RoleMiddle
	RoleLong
)

var bullpenRoleNames = []string{"", "Closer", "Setup", "Middle", "Long"}

func (r BullpenRole) String() string                { return enumString(r, bullpenRoleNames) }
func (r BullpenRole) MarshalText() ([]byte, error)  { return enumMarshal(r, bullpenRoleNames) }
func (r *BullpenRole) UnmarshalText(b []byte) error { return enumUnmarshal(r, bullpenRoleNames, b) }

// Group is an attribute group.
type Group uint8

const (
	GroupUnknown Group = iota
	GroupHitting
	GroupRunning
	GroupFielding
	GroupPitching
	GroupGeneral
)

var groupNames = []string{"", "Hitting", "Running", "Fielding", "Pitching", "General"}

func (g Group) String() string                { return enumString(g, groupNames) }
func (g Group) MarshalText() ([]byte, error)  { return enumMarshal(g, groupNames) }
func (g *Group) UnmarshalText(b []byte) error { return enumUnmarshal(g, groupNames, b) }
```

Run `go build ./...`. No output means success.

> **Key takeaways: enums**
> - An enum is `type X uint8` plus `const ( A X = iota; B; C )`. Reserve the zero value for "unknown".
> - Methods can hang off *any* named type, even an integer.
> - Interfaces are implicit. Adding `MarshalText` is all it takes to change how `encoding/json` encodes your type.
> - Use generics with `~` constraints to share logic across named types that have the same underlying type.

---

## Step 2: the attribute registry (`attributes.go`, part 1)

The story wants every hidden attribute defined **once**. The design:

- `AttrID` constants (`Contact`, `Power`, …) via `iota`, and a final `NumAttrs` that equals the count.
- A fixed-size **array** of definitions indexed by `AttrID`.
- `Attributes` (Step 3) is *also* a fixed array indexed by `AttrID`, so reading `Contact` is a single array index. The engine does this millions of times during calibration, which is why it isn't a `map[string]int`.

Start the file:

```go
package domain

import (
	"encoding/json"
	"errors"
	"fmt"
)

// AttrID identifies a hidden attribute. Its value indexes both the registry
// and Attributes.
//
// To add an attribute: add a constant below (before NumAttrs) and a registry
// entry; update config/ratings.yaml if a visible rating uses it.
type AttrID uint8

const (
	// Hitting
	Contact AttrID = iota
	Power
	Eye
	AvoidK
	Gap
	VsLHP
	VsRHP
	Bunting
	Clutch
	// Running
	Speed
	BaseRunning
	Stealing
	// Fielding
	Range
	Reaction
	Hands
	ArmStrength
	ArmAccuracy
	Framing
	Blocking
	// Pitching
	Velocity
	Movement
	Control
	Stamina
	Composure
	Holding
	// General
	Durability
	Consistency
	Leadership

	NumAttrs // must stay last: the number of attributes
)
```

**The `NumAttrs` trick:** because `iota` counts lines, the last constant equals the number of entries before it (28). We use it as an array length, so adding an attribute automatically grows every array.

Next, the definition type and two small constructors:

```go
// AttrDef describes one hidden attribute.
type AttrDef struct {
	ID          AttrID
	Key         string // canonical, case-sensitive name, e.g. "Contact"
	Group       Group
	Min, Max    int
	Default     int
	Description string
}

// Clamp limits v to the attribute's range.
func (d AttrDef) Clamp(v int) int { return min(max(v, d.Min), d.Max) }

// std builds the common 1..100 (default 50) definition.
func std(id AttrID, key string, g Group, desc string) AttrDef {
	return AttrDef{ID: id, Key: key, Group: g, Min: 1, Max: 100, Default: 50, Description: desc}
}

// platoon builds a -15..+15 (default 0) platoon-split definition.
func platoon(id AttrID, key, desc string) AttrDef {
	return AttrDef{ID: id, Key: key, Group: GroupHitting, Min: -15, Max: 15, Default: 0, Description: desc}
}
```

- `min` and `max` are built-in functions (since Go 1.21).
- `AttrDef{ID: id, Key: key, ...}` is a **composite literal** with named fields, like a dataclass constructor with keyword arguments. Fields you omit get their zero value.
- `key, desc string`: consecutive parameters of the same type can share it.

Now the registry itself:

```go
// registry is the single source of truth for hidden attributes.
// It is unexported so no other package can modify it; use the accessors.
var registry = [NumAttrs]AttrDef{
	Contact:     std(Contact, "Contact", GroupHitting, "Probability of contact when swinging"),
	Power:       std(Power, "Power", GroupHitting, "Exit velocity mean"),
	Eye:         std(Eye, "Eye", GroupHitting, "Swing decisions on balls vs strikes"),
	AvoidK:      std(AvoidK, "AvoidK", GroupHitting, "Fouling off two-strike pitches"),
	Gap:         std(Gap, "Gap", GroupHitting, "Line-drive tendency and extra-base hit share"),
	VsLHP:       platoon(VsLHP, "VsLHP", "Platoon adjustment vs left-handed pitchers"),
	VsRHP:       platoon(VsRHP, "VsRHP", "Platoon adjustment vs right-handed pitchers"),
	Bunting:     std(Bunting, "Bunting", GroupHitting, "Sacrifice/bunt success"),
	Clutch:      std(Clutch, "Clutch", GroupHitting, "Small boost in high-leverage situations"),
	Speed:       std(Speed, "Speed", GroupRunning, "Home-to-first time, outfield coverage"),
	BaseRunning: std(BaseRunning, "BaseRunning", GroupRunning, "Extra-base decisions, tag-ups"),
	Stealing:    std(Stealing, "Stealing", GroupRunning, "Jump and steal success"),
	Range:       std(Range, "Range", GroupFielding, "Fielder movement speed and coverage"),
	Reaction:    std(Reaction, "Reaction", GroupFielding, "Time before the fielder starts moving"),
	Hands:       std(Hands, "Hands", GroupFielding, "Converting reachable balls into outs; error rate"),
	ArmStrength: std(ArmStrength, "ArmStrength", GroupFielding, "Throw velocity"),
	ArmAccuracy: std(ArmAccuracy, "ArmAccuracy", GroupFielding, "Throwing error rate"),
	Framing:     std(Framing, "Framing", GroupFielding, "Catchers: stolen strikes"),
	Blocking:    std(Blocking, "Blocking", GroupFielding, "Catchers: passed balls and wild pitches"),
	Velocity:    std(Velocity, "Velocity", GroupPitching, "Fastball speed band"),
	Movement:    std(Movement, "Movement", GroupPitching, "Weak contact, whiffs"),
	Control:     std(Control, "Control", GroupPitching, "Strike-zone rate, walk rate, HBP"),
	Stamina:     std(Stamina, "Stamina", GroupPitching, "Pitches before fatigue"),
	Composure:   std(Composure, "Composure", GroupPitching, "Performance with runners on or in high leverage"),
	Holding:     std(Holding, "Holding", GroupPitching, "Holding runners, pickoffs"),
	Durability:  std(Durability, "Durability", GroupGeneral, "Fatigue recovery"),
	Consistency: std(Consistency, "Consistency", GroupGeneral, "Day-to-day variance"),
	Leadership:  std(Leadership, "Leadership", GroupGeneral, "Team morale (hook-driven)"),
}
```

- **Keyed array literal:** `Contact: ...` sets index `Contact`. Order doesn't matter, and the compiler rejects an index ≥ `NumAttrs`.
- **But it does *not* reject a missing entry.** That slot is silently left as a zero `AttrDef{}`. We catch this with a test in Step 7, and you'll prove it in the exercises.
- **Why unexported?** Go has no `const` arrays or frozen objects. If this were `var Registry`, any package could write `domain.Registry[0].Max = 5`. Keeping it lowercase and exposing read-only accessors is the Go way to get immutability. (The story text says `var Registry`; this is an intentional, small deviation.)

Lookup by name, plus the accessors:

```go
// byKey is built once, at package initialisation, from the registry.
var byKey = func() map[string]AttrID {
	m := make(map[string]AttrID, NumAttrs)
	for _, d := range registry {
		m[d.Key] = d.ID
	}
	return m
}()

// Def returns the attribute's definition.
func (id AttrID) Def() AttrDef { return registry[id] }

// String returns the attribute's canonical key.
func (id AttrID) String() string {
	if id >= NumAttrs {
		return fmt.Sprintf("AttrID(%d)", id)
	}
	return registry[id].Key
}

// AttrByKey looks up an attribute by its exact, case-sensitive key.
func AttrByKey(key string) (AttrDef, bool) {
	id, ok := byKey[key]
	if !ok {
		return AttrDef{}, false
	}
	return registry[id], true
}

// AllAttrs returns every attribute definition in ID order.
func AllAttrs() []AttrDef {
	cp := registry // arrays are values: this copies all definitions
	return cp[:]
}

// AttrsInGroup returns the definitions belonging to g, in ID order.
func AttrsInGroup(g Group) []AttrDef {
	var out []AttrDef
	for _, d := range registry {
		if d.Group == g {
			out = append(out, d)
		}
	}
	return out
}
```

- **Package-level initialisation:** `byKey` is computed by an immediately-invoked function when the package loads, like module-level code in Python. Go orders package variable initialisation by dependency, so `registry` is ready first even if you put `byKey` above it.
- **`make(map[K]V, n)`** creates a map with a capacity hint. A `nil` map can be read but panics on write, so always `make` before writing.
- **The comma-ok idiom:** `id, ok := byKey[key]`. A missing key returns the zero value, so you need `ok` to tell "missing" from "present with value 0". The equivalent of `dict.get` returning `None` is spelled out.
- **`AllAttrs` returns a copy.** `cp := registry` copies the array (value semantics), and `cp[:]` turns it into a slice over the *copy*. Returning `registry[:]` would hand callers a slice that writes straight into the registry.
- **`var out []AttrDef` plus `append`:** a nil slice is a valid empty slice. `append` allocates as needed, so you never write `out = []AttrDef{}` first.

> **Key takeaways: registry**
> - `iota` plus a trailing `NumAttrs` gives you a counted enum you can use as an array length.
> - Arrays (`[N]T`) are copied on assignment; slices (`[]T`) share memory. Choose deliberately.
> - Go has no immutability keyword. Get it by unexporting the data and returning copies.
> - `v, ok := m[k]` is how you test map membership.

---

## Step 3: the `Attributes` value type (`attributes.go`, part 2)

Append to `attributes.go`:

```go
// Attributes holds one value per hidden attribute, indexed by AttrID.
type Attributes [NumAttrs]int16

// DefaultAttributes returns attributes with every value at its default.
func DefaultAttributes() Attributes {
	var a Attributes
	for _, d := range registry {
		a[d.ID] = int16(d.Default)
	}
	return a
}

// Get returns the value of attribute id.
func (a Attributes) Get(id AttrID) int { return int(a[id]) }

// Set stores v for attribute id, clamped to the attribute's range.
func (a *Attributes) Set(id AttrID, v int) { a[id] = int16(registry[id].Clamp(v)) }

// Clamp forces every value into its attribute's range.
func (a *Attributes) Clamp() {
	for _, d := range registry {
		a[d.ID] = int16(d.Clamp(int(a[d.ID])))
	}
}

// Validate reports every value outside its attribute's range.
func (a Attributes) Validate() error {
	var errs []error
	for _, d := range registry {
		if v := int(a[d.ID]); v < d.Min || v > d.Max {
			errs = append(errs, fmt.Errorf("attribute %s = %d, want %d..%d", d.Key, v, d.Min, d.Max))
		}
	}
	return errors.Join(errs...) // nil when errs is empty
}
```

- **No implicit numeric conversion.** `int16` and `int` are different types, and Go makes you write `int16(x)` and `int(x)`. That's noisy, but you always know where a value might truncate. We store `int16` for compactness and give callers plain `int`.
- **`if v := ...; cond {`:** an `if` with an init statement. `v` exists only inside the `if`, a scoping tool Python lacks.
- **`a[d.ID]` on a pointer:** Go auto-dereferences pointers to arrays and structs, so you never write `(*a)[i]`.
- **`errors.Join(errs...)`** combines errors into one and returns `nil` for an empty list. `errs...` spreads a slice into variadic arguments, like `*args`.

### Custom JSON, and Go's most surprising rule about methods

The story wants `Attributes` encoded as `{"Contact":55,...}` with sorted keys. By default an array would become `[55,62,...]`. We implement `json.Marshaler` / `json.Unmarshaler`:

```go
// MarshalJSON encodes attributes as {"Key": value, ...} with sorted keys.
func (a Attributes) MarshalJSON() ([]byte, error) {
	m := make(map[string]int, NumAttrs)
	for _, d := range registry {
		m[d.Key] = int(a[d.ID])
	}
	return json.Marshal(m) // encoding/json sorts map keys
}

// UnmarshalJSON rejects unknown keys and out-of-range values, and fills
// missing keys with their defaults so old snapshots keep loading.
func (a *Attributes) UnmarshalJSON(b []byte) error {
	var m map[string]int
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("attributes: %w", err)
	}
	out := DefaultAttributes()
	for k, v := range m {
		d, ok := AttrByKey(k)
		if !ok {
			return fmt.Errorf("attributes: unknown attribute %q", k)
		}
		if v < d.Min || v > d.Max {
			return fmt.Errorf("attributes: %s = %d, want %d..%d", k, v, d.Min, d.Max)
		}
		out[d.ID] = int16(v)
	}
	*a = out
	return nil
}
```

- `encoding/json` always sorts map keys when encoding, so the output is byte-stable, which the determinism tests need.
- `%w` in `fmt.Errorf` **wraps** the underlying error, so callers can still inspect it with `errors.Is`/`errors.As`. This is the closest thing to `raise ... from err`.
- `*a = out` replaces the whole array only after everything has validated, so a failed unmarshal never leaves a half-written value.
- **Unmarshal is stricter than the story asks:** it also rejects out-of-range values, because silently converting `70000` into an `int16` would wrap around.

**The receiver rule.** Notice `MarshalJSON` uses a *value* receiver and `UnmarshalJSON` a *pointer* receiver. This is required:

> A method with a pointer receiver is only callable when Go can take the address of the value. When you call `json.Marshal(player)` (a value, not `&player`), its `Attrs` field is not addressable. If `MarshalJSON` had a `*Attributes` receiver, `encoding/json` would **silently skip it** and emit the raw array.

When I flipped `MarshalJSON` to a pointer receiver, the tests produced exactly that: `"attrs":[77,62,79,80,24,-14,...]` with no error. The rule of thumb:

- Use a **pointer receiver** when the method mutates (`Set`, `Clamp`, `UnmarshalJSON`) or the struct is large.
- Use a **value receiver** for read-only methods on small value types, and *always* for `MarshalJSON`/`MarshalText`/`String`.
- The standard library mixes them the same way (e.g. `time.Time`).

> **Key takeaways: Attributes**
> - Numeric types never convert implicitly. Write `int(x)`.
> - Errors are values: collect them, `errors.Join` them, wrap with `%w`.
> - Value receiver for reading and marshalling, pointer receiver for mutating and unmarshalling. Getting `MarshalJSON` wrong fails *silently*.
> - Mutate a temporary, then assign once (`*a = out`) to keep updates all-or-nothing.

---

## Step 4: the structs (`player.go`, `team.go`, `park.go`)

### `player.go`

```go
package domain

import (
	"maps"
	"slices"
)

// PlayerID identifies a player, e.g. "p_1042".
type PlayerID string

// Player is a player's identity, hidden attributes and abilities.
type Player struct {
	ID        PlayerID         `json:"id"`
	FirstName string           `json:"firstName"`
	LastName  string           `json:"lastName"`
	Nickname  string           `json:"nickname,omitempty"` // used in narration occasionally
	Bats      Hand             `json:"bats"`               // L, R, S
	Throws    Hand             `json:"throws"`             // L, R
	Positions []PositionRating `json:"positions"`
	Attrs     Attributes       `json:"attrs"`
	Pitches   []PitchType      `json:"pitches"`
	Abilities []AbilityRef     `json:"abilities"`
	Traits    Traits           `json:"traits"`
	Condition Condition        `json:"condition"`
}

// PositionRating is an eligible position and proficiency (1-100).
type PositionRating struct {
	Position    Position `json:"position"`
	Proficiency int      `json:"proficiency"`
}

// PitchType is one pitch in a pitcher's repertoire.
type PitchType struct {
	Kind    PitchKind `json:"kind"`
	Grade   int       `json:"grade"`   // 1-100 quality
	Usage   float64   `json:"usage"`   // base selection weight, > 0
	VeloOff float64   `json:"veloOff"` // mph relative to fastball, e.g. -8
}

// AbilityRef references an ability by ID with optional parameters.
// Param values must be JSON scalars (string, float64, bool): numbers
// always decode as float64.
type AbilityRef struct {
	ID     string         `json:"id"`
	Params map[string]any `json:"params"`
}

// Traits are batting tendencies. All values are fractions in 0..1.
type Traits struct {
	PullPct        float64 `json:"pullPct"`
	GroundBallPct  float64 `json:"groundBallPct"`
	Aggressiveness float64 `json:"aggressiveness"`
}

// Condition changes across a season. Fatigue 0 (fresh) to 100; Morale 1-100.
type Condition struct {
	Fatigue int `json:"fatigue"`
	Morale  int `json:"morale"`
}

// CanPitch reports whether P is among the player's positions.
func (p Player) CanPitch() bool {
	return slices.ContainsFunc(p.Positions, func(r PositionRating) bool { return r.Position == PosP })
}
```

- **`type PlayerID string`** is a *new type*, not an alias. Unlike Python's `NewType`, the compiler enforces it: you can't pass a `TeamID` where a `PlayerID` is expected without an explicit conversion. That's a cheap way to prevent mixing up IDs.
- **Struct tags** (`` `json:"firstName"` ``) are string metadata read by `encoding/json` through reflection, a bit like Pydantic `Field(alias=...)`. We use camelCase to match the event envelope in plan §7.1. Only **exported** (Capitalized) fields are serialised. A lowercase field is invisible to JSON.
- **`any`** is an alias for `interface{}`, meaning "any type". Gotcha: **JSON numbers decode into `any` as `float64`**, always. If you store `Params{"n": 3}` (an `int`), it comes back as `3.0` (a `float64`) and round-trip equality fails. That's why the comment says params are JSON scalars.
- **`omitempty` and nil vs empty:** a Go slice can be `nil` or empty-but-allocated. They behave the same, but `reflect.DeepEqual` treats them as different. Without `omitempty`, `nil` encodes as `null` and decodes back to `nil`, and `[]` decodes back to `[]`, so round-trips are exact. With `omitempty`, both are omitted and both come back as `nil`. That breaks the round-trip property test, so we only use `omitempty` on `Nickname`, a string, where `""` round-trips fine.

### `park.go`

```go
package domain

// Park is a ballpark.
type Park struct {
	Name       string       `json:"name"`
	Dimensions FenceProfile `json:"dimensions"`
	HRFactor   float64      `json:"hrFactor"`
	HitFactor  float64      `json:"hitFactor"`
	Climate    Climate      `json:"climate"`
	Dome       bool         `json:"dome"` // disables weather events
}

// FenceProfile is the outfield wall, sorted by spray angle (-45..+45).
type FenceProfile struct {
	Points []FencePoint `json:"points"`
}

// FencePoint is the wall distance and height at one spray angle.
type FencePoint struct {
	SprayDeg     float64 `json:"sprayDeg"` // negative = left field
	DistanceFt   float64 `json:"distanceFt"`
	WallHeightFt float64 `json:"wallHeightFt"`
}

// Climate drives weather generation.
type Climate struct {
	RainProb float64 `json:"rainProb"`
	TempMinF float64 `json:"tempMinF"`
	TempMaxF float64 `json:"tempMaxF"`
}
```

### `team.go`

```go
package domain

import "slices"

type (
	TeamID     string
	LeagueID   string
	DivisionID string
)

const (
	RosterSize   = 26
	RotationSize = 5
	LineupSize   = 9
)

// Team is a club: identity, park, roster and how it is used.
type Team struct {
	ID         TeamID     `json:"id"`
	City       string     `json:"city"`
	Name       string     `json:"name"`
	Abbrev     string     `json:"abbrev"` // "BCN"
	Colors     [2]string  `json:"colors"`
	LeagueID   LeagueID   `json:"leagueId"`
	DivisionID DivisionID `json:"divisionId"`
	Park       Park       `json:"park"`
	Roster     []PlayerID `json:"roster"`   // 26 active
	Lineups    Lineups    `json:"lineups"`  // vs RHP / vs LHP
	Rotation   []PlayerID `json:"rotation"` // 5 starters
	Bullpen    Bullpen    `json:"bullpen"`
	Strategy   Strategy   `json:"strategy"`
}

// LineupSlot is one batting-order slot.
type LineupSlot struct {
	PlayerID PlayerID `json:"playerId"`
	Position Position `json:"position"`
}

// Lineups holds the batting orders used against each pitcher hand.
type Lineups struct {
	VsRHP [LineupSize]LineupSlot `json:"vsRHP"`
	VsLHP [LineupSize]LineupSlot `json:"vsLHP"`
}

// Bullpen groups relievers by role.
type Bullpen struct {
	Closer PlayerID   `json:"closer"`
	Setup  []PlayerID `json:"setup"`
	Middle []PlayerID `json:"middle"`
	Long   []PlayerID `json:"long"`
}

// Strategy holds manager tendencies (1-100).
type Strategy struct {
	StealAggression  int  `json:"stealAggression"`
	BuntTendency     int  `json:"buntTendency"`
	HookQuickness    int  `json:"hookQuickness"` // how fast the starter is pulled
	IntentionalWalks bool `json:"intentionalWalks"`
	DefensiveShift   int  `json:"defensiveShift"`
}
```

- `type ( ... )` and `const ( ... )` group declarations. That's purely cosmetic.
- Untyped constants like `RosterSize = 26` take on whatever numeric type the context needs, so they work as an array length (`[LineupSize]LineupSlot`) and in `len(x) != RosterSize`.
- Lineups are **arrays** (`[9]LineupSlot`) because a lineup always has exactly nine slots. The type encodes the rule, and it copies for free (Step 5).
- **Composition, not inheritance:** `Team` *contains* a `Park`, `Lineups` and so on. Go has no class hierarchies, so build bigger types from smaller ones.

> **Key takeaways: structs**
> - `type PlayerID string` is a distinct, compiler-checked type, which makes it hard to mix up IDs.
> - Struct tags drive JSON names. Only exported fields are serialised.
> - Numbers inside `any` always decode as `float64`.
> - nil and empty slices are different to `reflect.DeepEqual`, and `omitempty` turns empty into nil.
> - Use arrays when the length is part of the rule (`[9]LineupSlot`).

---

## Step 5: deep copies (`Clone` in `player.go` and `team.go`)

The engine takes a **snapshot** of each roster at game start (decision D10). The snapshot must not change if the season later updates a player. So we need copies that share no memory.

This is where Go's value/reference split matters:

| Field kind | `c := p` gives you… |
|---|---|
| `string`, `int`, `float64`, `bool` | an independent copy (strings are immutable anyway) |
| arrays (`Attributes`, `[2]string`, `[9]LineupSlot`) | an independent copy |
| nested structs (`Traits`, `Park`) | a copy of the struct, **but any slices or maps inside it are still shared** |
| slices, maps | **shared** with the original |

Append to `player.go`:

```go
// Clone returns a deep copy that shares no slices or maps with p.
func (p Player) Clone() Player {
	c := p // copies every value field, including the Attrs array
	c.Positions = slices.Clone(p.Positions)
	c.Pitches = slices.Clone(p.Pitches)
	if p.Abilities != nil {
		c.Abilities = make([]AbilityRef, len(p.Abilities))
		for i, a := range p.Abilities {
			c.Abilities[i] = AbilityRef{ID: a.ID, Params: maps.Clone(a.Params)}
		}
	}
	return c
}
```

Append to `team.go`:

```go
// Clone returns a deep copy that shares no slices or maps with t.
func (t Team) Clone() Team {
	c := t // Colors and Lineups are arrays, so they are copied here
	c.Park.Dimensions.Points = slices.Clone(t.Park.Dimensions.Points)
	c.Roster = slices.Clone(t.Roster)
	c.Rotation = slices.Clone(t.Rotation)
	c.Bullpen.Setup = slices.Clone(t.Bullpen.Setup)
	c.Bullpen.Middle = slices.Clone(t.Bullpen.Middle)
	c.Bullpen.Long = slices.Clone(t.Bullpen.Long)
	return c
}
```

- `slices.Clone` and `maps.Clone` (standard library, Go 1.21+) are **shallow**, like Python's `list.copy()`. `slices.Clone` is enough for `[]PitchType` because `PitchType` contains only values. `[]AbilityRef` contains maps, so we clone each element's map by hand.
- Both return `nil` for `nil` input, which preserves the nil-vs-empty distinction from Step 4.
- The receiver is a value (`p Player`), so `p` is already a copy when the method starts. We only have to replace the reference fields.
- `Attrs` needs no work at all. Making it an array in Step 3 pays off here.

> **Key takeaways: copying**
> - Assignment copies structs and arrays but *shares* slices and maps, including ones nested inside structs.
> - A deep copy means "assign, then re-clone every slice and map field, recursively".
> - Prefer arrays and plain-value structs where the data allows. They copy correctly with no extra code.

---

## Step 6: validation (`validate.go`)

```go
package domain

import (
	"errors"
	"fmt"
)

// lineupPositions are the positions a lineup must cover, once each
// (universal DH, so no pitcher bats).
var lineupPositions = []Position{PosC, Pos1B, Pos2B, Pos3B, PosSS, PosLF, PosCF, PosRF, PosDH}

// Validate reports every rule the player breaks.
func (p Player) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if p.ID == "" {
		add("missing id")
	}
	if p.Bats != HandL && p.Bats != HandR && p.Bats != HandS {
		add("bats: invalid hand %q", p.Bats)
	}
	if p.Throws != HandL && p.Throws != HandR {
		add("throws: invalid hand %q", p.Throws)
	}
	if len(p.Positions) == 0 {
		add("no positions")
	}
	for _, r := range p.Positions {
		if r.Position == PosUnknown || int(r.Position) >= len(positionNames) {
			add("positions: invalid position %d", r.Position)
		}
		if r.Proficiency < 1 || r.Proficiency > 100 {
			add("positions: %s proficiency %d, want 1..100", r.Position, r.Proficiency)
		}
	}
	if err := p.Attrs.Validate(); err != nil {
		errs = append(errs, err)
	}
	if p.CanPitch() && len(p.Pitches) == 0 {
		add("pitcher has no pitches")
	}
	for _, pt := range p.Pitches {
		if pt.Kind == PitchUnknown || int(pt.Kind) >= len(pitchKindNames) {
			add("pitches: invalid kind %d", pt.Kind)
		}
		if pt.Grade < 1 || pt.Grade > 100 {
			add("pitches: %s grade %d, want 1..100", pt.Kind, pt.Grade)
		}
		if pt.Usage <= 0 {
			add("pitches: %s usage %g, want > 0", pt.Kind, pt.Usage)
		}
	}

	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("player %s: %w", p.ID, err)
	}
	return nil
}

// Validate reports every rule the team breaks. It checks references between
// the team's lists; players themselves are validated separately.
func (t Team) Validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	onRoster := make(map[PlayerID]struct{}, len(t.Roster)) // a set
	for _, id := range t.Roster {
		if _, dup := onRoster[id]; dup {
			add("roster: duplicate player %s", id)
		}
		onRoster[id] = struct{}{}
	}
	if len(t.Roster) != RosterSize {
		add("roster: %d players, want %d", len(t.Roster), RosterSize)
	}
	checkRef := func(where string, id PlayerID) {
		if _, ok := onRoster[id]; !ok {
			add("%s: player %q not on roster", where, id)
		}
	}

	checkLineup := func(name string, slots [LineupSize]LineupSlot) {
		seenPlayer := map[PlayerID]bool{}
		seenPos := map[Position]bool{}
		for i, s := range slots {
			where := fmt.Sprintf("lineup %s slot %d", name, i+1)
			checkRef(where, s.PlayerID)
			if seenPlayer[s.PlayerID] {
				add("%s: player %s listed twice", where, s.PlayerID)
			}
			if seenPos[s.Position] {
				add("%s: position %s listed twice", where, s.Position)
			}
			seenPlayer[s.PlayerID] = true
			seenPos[s.Position] = true
		}
		for _, pos := range lineupPositions {
			if !seenPos[pos] {
				add("lineup %s: no player at %s", name, pos)
			}
		}
	}
	checkLineup("vsRHP", t.Lineups.VsRHP)
	checkLineup("vsLHP", t.Lineups.VsLHP)

	if len(t.Rotation) != RotationSize {
		add("rotation: %d starters, want %d", len(t.Rotation), RotationSize)
	}
	for _, id := range t.Rotation {
		checkRef("rotation", id)
	}

	if t.Bullpen.Closer != "" {
		checkRef("bullpen closer", t.Bullpen.Closer)
	}
	// A slice (not a map) so errors come out in a stable order.
	roles := []struct {
		name string
		ids  []PlayerID
	}{
		{"setup", t.Bullpen.Setup}, {"middle", t.Bullpen.Middle}, {"long", t.Bullpen.Long},
	}
	for _, r := range roles {
		for _, id := range r.ids {
			checkRef("bullpen "+r.name, id)
		}
	}

	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("team %s: %w", t.ID, err)
	}
	return nil
}
```

- **Closures** (`add`, `checkRef`, `checkLineup`) capture `errs` and `onRoster` by reference, like Python's nested functions with `nonlocal`, but with no keyword needed.
- **`args ...any`** is variadic (`*args`). `args...` passes it on.
- **Sets:** Go has no set type. The idioms are `map[K]struct{}` (the empty struct takes zero bytes) or `map[K]bool` (easier to read: `if seen[x]`, because a missing key yields `false`). Both are used above.
- **Map iteration order is randomised** on purpose, every run. My first draft looped over a `map[string][]PlayerID` of bullpen roles, which would have made error messages come out in a different order each time. In a project built on determinism, **never range over a map when order is observable**. Use a slice, or sort the keys.
- **Anonymous structs** (`[]struct{ name string; ids []PlayerID }{...}`) are handy for one-off tables. You'll use the same pattern for tests next.
- **Error wrapping:** `fmt.Errorf("player %s: %w", p.ID, err)` prefixes context while keeping the joined errors inspectable.

> **Key takeaways: validation**
> - Report *all* problems: collect into `[]error`, then `errors.Join`.
> - Sets are `map[K]struct{}` or `map[K]bool`.
> - **Map iteration order is random.** Never let it leak into output in this project.
> - Closures over local state keep repetitive checks short without helper types.

---

## Step 7: tests

Go's testing rules:

- Test files end in `_test.go` and are compiled only by `go test`.
- Test functions are `func TestXxx(t *testing.T)`. There are no classes and no fixtures framework.
- Using the same `package domain` in tests (white-box) lets tests touch unexported things like `positionNames`.
- `t.Errorf` records a failure and continues. `t.Fatalf` records it and stops the test.
- A `testdata/` directory is ignored by the Go tool and is the conventional place for fixtures and golden files.
- **Table-driven tests** with `t.Run(name, ...)` subtests are the idiom, the equivalent of `pytest.mark.parametrize`.

We use only the standard library here. `testify` (recommended in plan §3) adds `assert`/`require` helpers if you want them later.

### `fixtures_test.go`: shared test data

```go
package domain

import (
	"fmt"
	"math/rand/v2"
)

// samplePlayer is a fixed, valid pitcher used by golden and validation tests.
func samplePlayer() Player {
	attrs := DefaultAttributes()
	attrs.Set(Velocity, 88)
	attrs.Set(Control, 72)
	attrs.Set(VsRHP, -4)
	return Player{
		ID: "p_2210", FirstName: "Ade", LastName: "Okafor", Nickname: "Oak",
		Bats: HandR, Throws: HandR,
		Positions: []PositionRating{{PosP, 90}},
		Attrs:     attrs,
		Pitches: []PitchType{
			{Kind: PitchFourSeam, Grade: 70, Usage: 0.55, VeloOff: 0},
			{Kind: PitchSlider, Grade: 64, Usage: 0.30, VeloOff: -9},
			{Kind: PitchChangeup, Grade: 51, Usage: 0.15, VeloOff: -8},
		},
		Abilities: []AbilityRef{{ID: "workhorse", Params: map[string]any{"factor": 0.8}}},
		Traits:    Traits{PullPct: 0.4, GroundBallPct: 0.45, Aggressiveness: 0.5},
		Condition: Condition{Fatigue: 0, Morale: 50},
	}
}

// sampleTeam is a fixed, valid team: players p01..p26, p22..p26 start.
func sampleTeam() Team {
	t := Team{
		ID: "BCN", City: "Barcelona", Name: "Gulls", Abbrev: "BCN",
		Colors: [2]string{"#004d98", "#a50044"}, LeagueID: "L1", DivisionID: "L1-East",
		Park: Park{
			Name: "Harbor Field", HRFactor: 1.02, HitFactor: 0.99,
			Dimensions: FenceProfile{Points: []FencePoint{{-45, 330, 10}, {0, 400, 8}, {45, 325, 12}}},
			Climate:    Climate{RainProb: 0.05, TempMinF: 55, TempMaxF: 88},
		},
		Strategy: Strategy{StealAggression: 50, BuntTendency: 30, HookQuickness: 50, DefensiveShift: 40},
	}
	for i := 1; i <= RosterSize; i++ {
		t.Roster = append(t.Roster, PlayerID(fmt.Sprintf("p%02d", i)))
	}
	for i, pos := range lineupPositions {
		t.Lineups.VsRHP[i] = LineupSlot{t.Roster[i], pos}
		t.Lineups.VsLHP[i] = LineupSlot{t.Roster[LineupSize-1-i], pos}
	}
	t.Rotation = slicesOf(t.Roster[21:26])
	t.Bullpen = Bullpen{Closer: t.Roster[20], Setup: slicesOf(t.Roster[18:20]), Middle: slicesOf(t.Roster[14:18]), Long: slicesOf(t.Roster[13:14])}
	return t
}

// slicesOf copies s so fixtures don't share backing arrays.
func slicesOf(s []PlayerID) []PlayerID { return append([]PlayerID(nil), s...) }

// randomPlayer builds an arbitrary player for round-trip property tests.
// It does not need to pass Validate.
func randomPlayer(r *rand.Rand) Player {
	var attrs Attributes
	for _, d := range AllAttrs() {
		attrs[d.ID] = int16(d.Min + r.IntN(d.Max-d.Min+1))
	}
	p := Player{
		ID:        PlayerID(fmt.Sprintf("p_%d", r.IntN(10000))),
		FirstName: randString(r), LastName: randString(r),
		Bats: Hand(r.IntN(len(handNames))), Throws: Hand(r.IntN(len(handNames))),
		Attrs:     attrs,
		Traits:    Traits{r.Float64(), r.Float64(), r.Float64()},
		Condition: Condition{r.IntN(101), r.IntN(101)},
	}
	if r.IntN(2) == 0 {
		p.Nickname = randString(r)
	}
	// Leave slices nil sometimes and empty-but-non-nil other times:
	// both must survive the round trip.
	if n := r.IntN(4); n > 0 {
		p.Positions = make([]PositionRating, n-1)
		for i := range p.Positions {
			p.Positions[i] = PositionRating{Position(r.IntN(len(positionNames))), r.IntN(100) + 1}
		}
	}
	for range r.IntN(4) {
		p.Pitches = append(p.Pitches, PitchType{PitchKind(r.IntN(len(pitchKindNames))), r.IntN(100) + 1, r.Float64(), -r.Float64() * 12})
	}
	for range r.IntN(3) {
		a := AbilityRef{ID: randString(r)}
		if r.IntN(2) == 0 {
			a.Params = map[string]any{"amount": r.Float64() * 20, "label": randString(r), "on": r.IntN(2) == 0}
		}
		p.Abilities = append(p.Abilities, a)
	}
	return p
}

// randomTeam builds an arbitrary team for round-trip property tests.
func randomTeam(r *rand.Rand) Team {
	t := sampleTeam()
	t.Name = randString(r)
	t.Park.HRFactor = 0.8 + r.Float64()*0.4
	r.Shuffle(len(t.Roster), func(i, j int) { t.Roster[i], t.Roster[j] = t.Roster[j], t.Roster[i] })
	if r.IntN(3) == 0 {
		t.Bullpen.Long = nil
	}
	return t
}

func randString(r *rand.Rand) string {
	const letters = "abcdefghijklmnopqrstuvwxyzÁéñ "
	runes := []rune(letters)
	b := make([]rune, 1+r.IntN(10))
	for i := range b {
		b[i] = runes[r.IntN(len(runes))]
	}
	return string(b)
}
```

- **Slicing shares memory.** `t.Roster[21:26]` is a *view* into `Roster`'s backing array, like a NumPy view rather than a Python list slice. Without `slicesOf`, writing to `t.Rotation[0]` would also change `t.Roster[21]`. This is the most common slice bug for Python developers.
- **`math/rand/v2` with an explicit seed** (`rand.New(rand.NewPCG(1, 2))`): the same generator the engine uses (plan §6.6). A seeded source makes "random" tests reproducible.
- `for range n` (Go 1.22+) loops `n` times. `for i := range b` loops over indices.
- **`[]rune`:** Go strings are UTF-8 byte sequences, and `rune` is a Unicode code point. Converting to `[]rune` lets us index characters such as `Á` safely. Indexing a `string` directly gives bytes.

### `attributes_test.go`

```go
package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRegistryInvariants(t *testing.T) {
	defs := AllAttrs()
	if len(defs) != 28 {
		t.Fatalf("got %d attributes, want 28", len(defs))
	}
	seen := map[string]bool{}
	for i, d := range defs {
		if d.ID != AttrID(i) {
			t.Errorf("registry[%d] has ID %d (copy-paste error?)", i, d.ID)
		}
		if d.Key == "" {
			t.Errorf("registry[%d] (%d) has no entry", i, d.ID)
		}
		if seen[d.Key] {
			t.Errorf("duplicate key %q", d.Key)
		}
		seen[d.Key] = true
		if d.Min >= d.Max || d.Default < d.Min || d.Default > d.Max {
			t.Errorf("%s: bad range min=%d max=%d default=%d", d.Key, d.Min, d.Max, d.Default)
		}
		if d.Group == GroupUnknown {
			t.Errorf("%s: no group", d.Key)
		}
	}
}

func TestAllAttrsReturnsCopy(t *testing.T) {
	AllAttrs()[0].Key = "Hacked"
	if Contact.Def().Key != "Contact" {
		t.Fatal("AllAttrs exposed the registry for mutation")
	}
}

func TestAttrByKey(t *testing.T) {
	if d, ok := AttrByKey("Contact"); !ok || d.ID != Contact {
		t.Errorf("AttrByKey(Contact) = %v, %v", d, ok)
	}
	if _, ok := AttrByKey("contact"); ok {
		t.Error("lookup must be case-sensitive")
	}
}

func TestSetClamps(t *testing.T) {
	tests := []struct {
		name string
		id   AttrID
		in   int
		want int
	}{
		{"in range", Contact, 70, 70},
		{"below min", Contact, -5, 1},
		{"above max", Contact, 150, 100},
		{"platoon low", VsLHP, -40, -15},
		{"platoon high", VsRHP, 40, 15},
		{"platoon zero", VsLHP, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var a Attributes
			a.Set(tt.id, tt.in)
			if got := a.Get(tt.id); got != tt.want {
				t.Errorf("Set(%s, %d) then Get = %d, want %d", tt.id, tt.in, got, tt.want)
			}
		})
	}
}

func TestAttributesJSON(t *testing.T) {
	a := DefaultAttributes()
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range AllAttrs() {
		if !strings.Contains(string(b), `"`+d.Key+`":`) {
			t.Errorf("JSON missing key %s", d.Key)
		}
	}

	t.Run("unknown key", func(t *testing.T) {
		var got Attributes
		if err := json.Unmarshal([]byte(`{"Contact":60,"Charisma":99}`), &got); err == nil {
			t.Fatal("want error for unknown key")
		}
	})
	t.Run("missing key gets default", func(t *testing.T) {
		var got Attributes
		if err := json.Unmarshal([]byte(`{"Contact":60}`), &got); err != nil {
			t.Fatal(err)
		}
		if got.Get(Contact) != 60 || got.Get(Power) != 50 || got.Get(VsLHP) != 0 {
			t.Errorf("got Contact=%d Power=%d VsLHP=%d", got.Get(Contact), got.Get(Power), got.Get(VsLHP))
		}
	})
	t.Run("out of range", func(t *testing.T) {
		var got Attributes
		if err := json.Unmarshal([]byte(`{"VsLHP":20}`), &got); err == nil {
			t.Fatal("want error for out-of-range value")
		}
	})
}
```

- Backtick strings (`` `{"Contact":60}` ``) are **raw strings**: no escapes, and they can span lines. Use them for JSON in tests.
- `json.Unmarshal(data, &got)` takes a *pointer* so it can fill your variable. Forgetting the `&` is a classic first-week mistake, and the error message tells you so.

### `json_test.go`: round-trips and the golden file

```go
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
```

- **`roundTrip[T any]`** is a generic helper. Here, `any` as a constraint means "any type at all".
- **`t.Helper()`** makes failures report the caller's line number, not the helper's.
- **`reflect.DeepEqual`** is Go's structural `==` for things that can't be compared with `==`, such as slices and maps. It's the strict check that catches nil-vs-empty and `int`-vs-`float64` drift.
- **`%+v`** prints a struct with field names. It's the most useful debugging verb.
- **Golden files:** `flag.Bool` defines a custom `go test` flag. When you change the JSON format on purpose, rerun with `-update` and review the diff in `testdata/` like any other code change.

### `clone_validate_test.go`

```go
package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestPlayerCloneIsDeep(t *testing.T) {
	orig := samplePlayer()
	c := orig.Clone()
	if !reflect.DeepEqual(c, orig) {
		t.Fatal("clone differs from original")
	}

	c.Positions[0].Proficiency = 1
	c.Pitches[0].Grade = 1
	c.Abilities[0].Params["factor"] = 99.0
	c.Attrs.Set(Contact, 1)

	if !reflect.DeepEqual(orig, samplePlayer()) {
		t.Fatal("mutating the clone changed the original")
	}
}

func TestTeamCloneIsDeep(t *testing.T) {
	orig := sampleTeam()
	c := orig.Clone()
	c.Roster[0] = "x"
	c.Rotation[0] = "x"
	c.Bullpen.Setup[0] = "x"
	c.Park.Dimensions.Points[0].DistanceFt = 1
	c.Lineups.VsRHP[0].PlayerID = "x"

	if !reflect.DeepEqual(orig, sampleTeam()) {
		t.Fatal("mutating the clone changed the original")
	}
}

func TestPlayerValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(p *Player)
		wantErr string // "" means valid
	}{
		{"valid", func(p *Player) {}, ""},
		{"missing id", func(p *Player) { p.ID = "" }, "missing id"},
		{"switch thrower", func(p *Player) { p.Throws = HandS }, "throws"},
		{"no positions", func(p *Player) { p.Positions = nil }, "no positions"},
		{"bad proficiency", func(p *Player) { p.Positions[0].Proficiency = 0 }, "proficiency"},
		{"attr out of range", func(p *Player) { p.Attrs[Contact] = 101 }, "Contact"},
		{"pitcher without pitches", func(p *Player) { p.Pitches = nil }, "no pitches"},
		{"bad grade", func(p *Player) { p.Pitches[0].Grade = 0 }, "grade"},
		{"zero usage", func(p *Player) { p.Pitches[1].Usage = 0 }, "usage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := samplePlayer()
			tt.mutate(&p)
			checkErr(t, p.Validate(), tt.wantErr)
		})
	}
}

func TestTeamValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(t *Team)
		wantErr string
	}{
		{"valid", func(t *Team) {}, ""},
		{"short roster", func(t *Team) { t.Roster = t.Roster[:25] }, "25 players"},
		{"duplicate on roster", func(t *Team) { t.Roster[1] = t.Roster[0] }, "duplicate"},
		{"lineup player twice", func(t *Team) { t.Lineups.VsRHP[1].PlayerID = t.Lineups.VsRHP[0].PlayerID }, "listed twice"},
		{"lineup missing DH", func(t *Team) { t.Lineups.VsLHP[8].Position = PosC }, "no player at DH"},
		{"lineup player off roster", func(t *Team) { t.Lineups.VsRHP[0].PlayerID = "ghost" }, "not on roster"},
		{"short rotation", func(t *Team) { t.Rotation = t.Rotation[:4] }, "4 starters"},
		{"rotation off roster", func(t *Team) { t.Rotation[0] = "ghost" }, "rotation"},
		{"closer off roster", func(t *Team) { t.Bullpen.Closer = "ghost" }, "closer"},
		{"setup off roster", func(t *Team) { t.Bullpen.Setup[0] = "ghost" }, "setup"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tm := sampleTeam()
			tt.mutate(&tm)
			checkErr(t, tm.Validate(), tt.wantErr)
		})
	}
}

func checkErr(t *testing.T, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Fatalf("unexpected error: %v", err)
	case want != "" && err == nil:
		t.Fatalf("want error containing %q, got nil", want)
	case want != "" && !strings.Contains(err.Error(), want):
		t.Fatalf("error %q does not contain %q", err, want)
	}
}
```

- **Functions are values:** each table row carries a `mutate func(*Player)` closure. This is the cleanest way to express "valid fixture with one thing broken".
- `p.Attrs[Contact] = 101` writes the array directly, bypassing `Set`'s clamp, which is exactly what a validation test needs.
- **`switch { case cond: ... }`** with no subject is a tidy `if/elif` chain. Go's `switch` doesn't fall through, so no `break` is needed.

### Run them

```sh
mkdir -p internal/domain/testdata
go test ./internal/domain -update        # creates testdata/player.golden.json once
go test ./internal/domain -v             # verbose: every test and subtest
go test ./internal/domain -run TestSetClamps/platoon -v   # one subtest (regex)
go test ./... -count=1                   # whole repo, bypass the test cache
go vet ./...                             # static checks (like a strict linter)
```

Open `testdata/player.golden.json`: `attrs` should be an object with alphabetically sorted keys, and enums should be strings (`"bats": "R"`). Go caches passing test results, so add `-count=1` when you want a real rerun.

> **Key takeaways: testing**
> - `*_test.go`, `func TestX(t *testing.T)`, table-driven with `t.Run`. That covers 90% of Go testing.
> - Seed your randomness so property tests are reproducible.
> - Golden files plus an `-update` flag make format changes reviewable diffs.
> - `reflect.DeepEqual` is strict about nil vs empty and int vs float, which is what you want for a round-trip test.
> - Sub-slicing shares the backing array. Copy when you need independence.

---

## Step 8: break it on purpose (15 minutes, worth it)

Each of these reproduces a real Go pitfall. Make the change, run `go test ./internal/domain -count=1`, read the failure, then revert.

1. **Pointer-receiver marshaller.** Change `func (a Attributes) MarshalJSON` to `func (a *Attributes) MarshalJSON`. It still compiles, but the round-trip and golden tests fail, and `attrs` turns into a bare array: `"attrs":[77,62,79,80,24,-14,...]`.
2. **Missing registry entry.** Delete the `Leadership:` line from `registry`. `go build` still succeeds. `TestRegistryInvariants` fails with `registry[27] (0) has no entry`. This is why the invariant test exists.
3. **`omitempty` on a slice.** Add `,omitempty` to the `Positions` tag. The round-trip test fails on a player whose `Positions` is `[]PositionRating{}`, because it came back as `nil`.
4. **Integer params.** In `randomPlayer`, change `r.Float64() * 20` to `r.IntN(20)`. The round trip fails because the value comes back as `float64`.
5. **Shared sub-slice.** In `sampleTeam`, replace `slicesOf(t.Roster[21:26])` with `t.Roster[21:26]`. Then write a test that sets `t.Rotation[0] = "x"` and checks `t.Roster[21]`.

---

## Step 9: check against the story's acceptance criteria

| Acceptance criterion (E1.1) | Covered by |
|---|---|
| Every attribute exists once; count, unique keys/IDs, valid ranges | `TestRegistryInvariants` |
| Adding an attribute only needs a constant plus a registry entry; JSON has every key | `NumAttrs` sizing, `AllAttrs()` loops, `TestAttributesJSON` |
| Player/Team JSON round-trip over 1,000 random values; stable bytes | `TestPlayerJSONRoundTrip`, `TestTeamJSONRoundTrip`, `roundTrip` |
| Unknown key errors; missing key gets default | `TestAttributesJSON` subtests |
| `Set` clamps to the registry range (platoon ±15) | `TestSetClamps` |
| `Clone()` shares no slices or maps | `TestPlayerCloneIsDeep`, `TestTeamCloneIsDeep` |
| `Validate()` catches each rule | `TestPlayerValidate`, `TestTeamValidate` |

Then finish with `gofmt -l .` (should print nothing), `go vet ./...` and `make test`.

**Deliberate deviations from the story**, worth noting in your PR description:
- The registry is unexported (`registry`) with accessors, instead of `var Registry`, because Go has no read-only variables.
- `UnmarshalJSON` also rejects out-of-range values.
- `Traits` are documented as `float64` fractions in 0..1.

---

## Summary: the Go ideas this story taught you

1. **Visibility is capitalisation.** `Player` is exported and `registry` isn't. `internal/` is enforced by the compiler.
2. **Enums are typed constants plus `iota`.** Reserve the zero value for "unknown".
3. **Interfaces are implicit.** Add `String`, `MarshalText` or `MarshalJSON` and the standard library picks them up.
4. **Value vs pointer receivers:** value for reading and marshalling, pointer for mutating and unmarshalling. A wrong choice on `MarshalJSON` fails silently.
5. **Arrays copy; slices and maps share**, including sub-slices and slices nested inside structs. This drives `Clone`, fixtures and the choice of `[NumAttrs]int16`.
6. **Errors are values:** return them, wrap with `%w`, combine with `errors.Join`.
7. **Comma-ok** (`v, ok := m[k]`) for map lookups. Initialise maps with `make` before writing.
8. **Map iteration order is random.** In a deterministic simulator, never let it reach output.
9. **JSON quirks:** struct tags, `any` numbers become `float64`, and `omitempty` turns empty into nil.
10. **Testing is plain functions:** table-driven `t.Run`, seeded randomness, golden files with `-update`.

Next up is [E1.2](../../stories/E1-02-visible-rating-derivation.md) (visible ratings). It reads `config/ratings.yaml` and uses `AllAttrs()` and `AttrByKey`, so you'll see the registry pay off straight away.
